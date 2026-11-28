package main

// PDF → PPT(pptx)
//
// '원본 비율 그대로, 깨짐 없이'가 목표예요 (사용자 요청 2026-11-28).
//   - 화면(pdf.js)이 PDF 한 쪽을 선명한 그림으로 그려서 보내요. 엔진은 그 그림을 슬라이드 한 장에 꽉 차게 넣어요.
//   - 슬라이드 크기 = 첫 쪽의 크기 (1pt = 12700 EMU). 그래서 늘어나거나 잘리지 않아요.
//     쪽마다 크기가 다르면 그 쪽은 비율 그대로 줄여 가운데에 놓아요 (흰 바탕).
//   - PowerPoint 가 받아들이는 슬라이드 크기는 한 변 1~56인치라서, 넘으면 비율은 그대로 두고 전체를 줄이거나 키워요.
//   - '쪽 안의 글자를 발표자 노트에 넣기'를 고르면 pdf.js 가 읽은 글자를 노트에 넣어요.
//
//   1) /api/toppt/begin {id, count, notes, dir}       → 작업 번호
//   2) /api/toppt/put?job=..&p=3&w=595.3&h=841.9   (본문 = PNG/JPEG 그림)
//      /api/toppt/note {job, p, text}               (노트를 넣을 때만)
//   3) /api/toppt/end {job, cancel}                 → <이름>.pptx 를 만들고 최근 작업에 남겨요

import (
	"archive/zip"
	"bytes"
	"embed"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed pptxtpl/*.xml
var pptxTpl embed.FS

const (
	emuPerPt   = 12700
	slideMinEM = 914400   // 1 inch
	slideMaxEM = 51206400 // 56 inch
)

type pptPage struct {
	P    int
	W, H float64 // 쪽 크기 (pt, 회전 반영)
	File string  // 그림 파일 (work 폴더)
	Ext  string  // png | jpeg
	Note string
}

type pptJob struct {
	item    *Item
	dir     string // 저장할 폴더
	tmp     string // 그림을 모아 두는 곳
	notes   bool
	count   int
	pages   map[int]*pptPage
	created time.Time
}

type PptJobs struct {
	mu   sync.Mutex
	jobs map[string]*pptJob
}

func NewPptJobs() *PptJobs { return &PptJobs{jobs: map[string]*pptJob{}} }

func (j *PptJobs) get(id string) (*pptJob, bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	job, ok := j.jobs[id]
	return job, ok
}

func (a *App) handlePptBegin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID    string `json:"id"`
		Count int    `json:"count"`
		Notes bool   `json:"notes"`
		Dir   string `json:"dir"`
	}
	if err := readJSON(r, &in); err != nil {
		jsonError(w, 400, "bad request")
		return
	}
	it, ok := a.files.Get(in.ID)
	if !ok || it.Kind != "pdf" {
		jsonError(w, 400, "넣은 PDF를 찾지 못했어요. 파일을 다시 넣어 주세요")
		return
	}
	if in.Count < 1 {
		jsonError(w, 400, "바꿀 페이지를 골라 주세요")
		return
	}
	dir, err := a.destDir(it, in.Dir)
	if err != nil {
		jsonError(w, 400, err.Error())
		return
	}
	id := randID(8)
	tmp := filepath.Join(a.files.workDir(), "toppt-"+id)
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		jsonError(w, 500, "작업 폴더를 만들지 못했어요")
		return
	}
	job := &pptJob{item: it, dir: dir, tmp: tmp, notes: in.Notes, count: in.Count, pages: map[int]*pptPage{}, created: time.Now()}
	a.ppt.mu.Lock()
	for k, old := range a.ppt.jobs { // 오래된 작업 정리
		if time.Since(old.created) > 6*time.Hour {
			os.RemoveAll(old.tmp)
			delete(a.ppt.jobs, k)
		}
	}
	a.ppt.jobs[id] = job
	a.ppt.mu.Unlock()
	writeJSON(w, map[string]any{"ok": true, "job": id})
}

func (a *App) handlePptPut(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	job, ok := a.ppt.get(q.Get("job"))
	if !ok {
		jsonError(w, 400, "저장 작업을 찾지 못했어요. 다시 시도해 주세요")
		return
	}
	p, err := strconv.Atoi(q.Get("p"))
	if err != nil || p < 1 || p > job.item.Pages {
		jsonError(w, 400, "페이지 번호가 잘못됐어요")
		return
	}
	pw, err1 := strconv.ParseFloat(q.Get("w"), 64)
	ph, err2 := strconv.ParseFloat(q.Get("h"), 64)
	if err1 != nil || err2 != nil || !(pw > 0) || !(ph > 0) || pw > 1e6 || ph > 1e6 {
		jsonError(w, 400, "페이지 크기가 잘못됐어요")
		return
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 300<<20))
	r.Body.Close()
	if err != nil || len(b) < 8 {
		jsonError(w, 400, "그림을 받지 못했어요")
		return
	}
	ext := ""
	switch {
	case bytes.HasPrefix(b, []byte("\x89PNG")):
		ext = "png"
	case b[0] == 0xFF && b[1] == 0xD8:
		ext = "jpeg"
	default:
		jsonError(w, 400, "그림 형식이 맞지 않아요")
		return
	}
	file := filepath.Join(job.tmp, fmt.Sprintf("%d.%s", p, ext))
	if err := os.WriteFile(file, b, 0o644); err != nil {
		jsonError(w, 500, "그림을 저장하지 못했어요. 디스크 공간을 확인해 주세요")
		return
	}
	a.ppt.mu.Lock()
	pg := job.pages[p]
	if pg == nil {
		pg = &pptPage{P: p}
		job.pages[p] = pg
	}
	if pg.File != "" && pg.File != file {
		os.Remove(pg.File)
	}
	pg.W, pg.H, pg.File, pg.Ext = pw, ph, file, ext
	a.ppt.mu.Unlock()
	writeJSON(w, map[string]any{"ok": true})
}

func (a *App) handlePptNote(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Job  string `json:"job"`
		P    int    `json:"p"`
		Text string `json:"text"`
	}
	if err := readJSON(r, &in); err != nil {
		jsonError(w, 400, "bad request")
		return
	}
	job, ok := a.ppt.get(in.Job)
	if !ok {
		jsonError(w, 400, "저장 작업을 찾지 못했어요")
		return
	}
	if len(in.Text) > 200000 {
		in.Text = in.Text[:200000]
	}
	a.ppt.mu.Lock()
	pg := job.pages[in.P]
	if pg == nil {
		pg = &pptPage{P: in.P}
		job.pages[in.P] = pg
	}
	pg.Note = in.Text
	a.ppt.mu.Unlock()
	writeJSON(w, map[string]any{"ok": true})
}

func (a *App) handlePptEnd(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Job    string `json:"job"`
		Cancel bool   `json:"cancel"`
	}
	readJSON(r, &in)
	job, ok := a.ppt.get(in.Job)
	if !ok {
		jsonError(w, 400, "저장 작업을 찾지 못했어요")
		return
	}
	a.ppt.mu.Lock()
	delete(a.ppt.jobs, in.Job)
	pages := []*pptPage{}
	for _, pg := range job.pages {
		if pg.File != "" {
			pages = append(pages, pg)
		}
	}
	a.ppt.mu.Unlock()
	defer os.RemoveAll(job.tmp)
	if in.Cancel {
		writeJSON(w, map[string]any{"ok": true, "canceled": true})
		return
	}
	if len(pages) == 0 {
		jsonError(w, 400, "슬라이드로 만들 쪽이 없어요")
		return
	}
	sort.Slice(pages, func(i, j int) bool { return pages[i].P < pages[j].P })
	if !job.notes {
		for _, pg := range pages {
			pg.Note = ""
		}
	}
	final := uniquePath(job.dir, job.item.Base+".pptx")
	tmpOut := filepath.Join(job.tmp, "out.pptx")
	if err := writePPTX(tmpOut, pages, job.item.Base); err != nil {
		jsonError(w, 500, err.Error())
		return
	}
	if err := moveInto(tmpOut, final); err != nil {
		jsonError(w, 500, err.Error())
		return
	}
	cx, cy := slideSize(pages[0].W, pages[0].H)
	a.finish(w, "toppt", final, len(pages), false, map[string]any{"slides": len(pages), "slideW": cx, "slideH": cy})
}

// slideSize: 쪽 크기(pt) → 슬라이드 크기(EMU). 비율은 그대로, PowerPoint 가 받는 범위(1~56인치) 안으로.
func slideSize(wPt, hPt float64) (int64, int64) {
	cx, cy := wPt*emuPerPt, hPt*emuPerPt
	if m := math.Max(cx, cy); m > slideMaxEM {
		s := slideMaxEM / m
		cx, cy = cx*s, cy*s
	}
	if m := math.Min(cx, cy); m < slideMinEM {
		s := slideMinEM / m
		if math.Max(cx, cy)*s > slideMaxEM { // 아주 길쭉한 쪽: 긴 변을 56인치에 맞추고 짧은 변은 1인치 (그림은 비율 그대로 가운데)
			s = slideMaxEM / math.Max(cx, cy)
		}
		cx, cy = cx*s, cy*s
	}
	return int64(math.Round(math.Max(cx, slideMinEM))), int64(math.Round(math.Max(cy, slideMinEM)))
}

// fitRect: 쪽 비율 그대로 슬라이드 안에 가장 크게, 가운데에.
func fitRect(cx, cy int64, wPt, hPt float64) (x, y, w, h int64) {
	s := math.Min(float64(cx)/wPt, float64(cy)/hPt)
	fw, fh := wPt*s, hPt*s
	// 슬라이드와 비율이 같으면(0.05% 안) 꽉 채워요 — 반올림 때문에 생기는 가는 흰 줄을 없애요
	if math.Abs(fw-float64(cx)) < float64(cx)*0.0005 && math.Abs(fh-float64(cy)) < float64(cy)*0.0005 {
		return 0, 0, cx, cy
	}
	w, h = int64(math.Round(fw)), int64(math.Round(fh))
	return (cx - w) / 2, (cy - h) / 2, w, h
}

func xmlText(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '&':
			b.WriteString("&amp;")
		case r == '<':
			b.WriteString("&lt;")
		case r == '>':
			b.WriteString("&gt;")
		case r == '"':
			b.WriteString("&quot;")
		case r == '\t' || r == '\n' || r == '\r':
			b.WriteRune(' ')
		case r < 0x20 || r == 0xFFFE || r == 0xFFFF || (r >= 0xD800 && r <= 0xDFFF):
			// XML 에 넣을 수 없는 글자는 버려요
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

const (
	nsA   = `xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"`
	nsR   = `xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	nsP   = `xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"`
	xmlHd = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"
	relNS = `http://schemas.openxmlformats.org/officeDocument/2006/relationships/`
	ctPML = `application/vnd.openxmlformats-officedocument.presentationml.`
)

type rel struct{ id, typ, target string }

func relsXML(rs ...rel) string {
	var b strings.Builder
	b.WriteString(xmlHd + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for _, r := range rs {
		typ := r.typ
		if !strings.HasPrefix(typ, "http") {
			typ = relNS + typ
		}
		fmt.Fprintf(&b, `<Relationship Id="%s" Type="%s" Target="%s"/>`, r.id, typ, r.target)
	}
	b.WriteString(`</Relationships>`)
	return b.String()
}

func tpl(name string) []byte {
	b, err := pptxTpl.ReadFile("pptxtpl/" + name)
	if err != nil {
		panic("pptx template missing: " + name)
	}
	return b
}

// writePPTX writes a presentation: one slide per page, each a full picture of the page.
func writePPTX(out string, pages []*pptPage, title string) (err error) {
	fh, err := os.Create(out)
	if err != nil {
		return errors.New("PPT 파일을 만들지 못했어요")
	}
	defer func() {
		if cerr := fh.Close(); err == nil && cerr != nil {
			err = errors.New("PPT 파일을 저장하지 못했어요")
		}
		if err != nil {
			os.Remove(out)
		}
	}()
	zw := zip.NewWriter(fh)
	put := func(name string, data []byte) error {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Now()})
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}
	// 그림은 이미 압축돼 있어서 그대로(Store) 넣어요. Store 는 크기 · CRC 를 머리에 먼저 적어야
	// PowerPoint · Keynote · LibreOffice 가 모두 읽을 수 있어서(데이터 설명자 없이), 미리 계산해요.
	putFile := func(name, src string) error {
		f, err := os.Open(src)
		if err != nil {
			return err
		}
		defer f.Close()
		h := crc32.NewIEEE()
		n, err := io.Copy(h, f)
		if err != nil {
			return err
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return err
		}
		fhd := &zip.FileHeader{Name: name, Method: zip.Store, Modified: time.Now(), CRC32: h.Sum32(),
			CompressedSize64: uint64(n), UncompressedSize64: uint64(n)}
		w, err := zw.CreateRaw(fhd)
		if err != nil {
			return err
		}
		_, err = io.Copy(w, f)
		return err
	}

	cx, cy := slideSize(pages[0].W, pages[0].H)
	hasNotes := false
	for _, pg := range pages {
		if strings.TrimSpace(pg.Note) != "" {
			hasNotes = true
			break
		}
	}

	// [Content_Types].xml
	var ct strings.Builder
	ct.WriteString(xmlHd + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
		`<Default Extension="xml" ContentType="application/xml"/>` +
		`<Default Extension="png" ContentType="image/png"/>` +
		`<Default Extension="jpeg" ContentType="image/jpeg"/>` +
		`<Override PartName="/ppt/presentation.xml" ContentType="` + ctPML + `presentation.main+xml"/>` +
		`<Override PartName="/ppt/slideMasters/slideMaster1.xml" ContentType="` + ctPML + `slideMaster+xml"/>` +
		`<Override PartName="/ppt/slideLayouts/slideLayout1.xml" ContentType="` + ctPML + `slideLayout+xml"/>` +
		`<Override PartName="/ppt/theme/theme1.xml" ContentType="application/vnd.openxmlformats-officedocument.theme+xml"/>` +
		`<Override PartName="/ppt/presProps.xml" ContentType="` + ctPML + `presProps+xml"/>` +
		`<Override PartName="/ppt/viewProps.xml" ContentType="` + ctPML + `viewProps+xml"/>` +
		`<Override PartName="/ppt/tableStyles.xml" ContentType="` + ctPML + `tableStyles+xml"/>` +
		`<Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/>` +
		`<Override PartName="/docProps/app.xml" ContentType="application/vnd.openxmlformats-officedocument.extended-properties+xml"/>`)
	if hasNotes {
		ct.WriteString(`<Override PartName="/ppt/notesMasters/notesMaster1.xml" ContentType="` + ctPML + `notesMaster+xml"/>` +
			`<Override PartName="/ppt/theme/theme2.xml" ContentType="application/vnd.openxmlformats-officedocument.theme+xml"/>`)
	}
	for i, pg := range pages {
		fmt.Fprintf(&ct, `<Override PartName="/ppt/slides/slide%d.xml" ContentType="`+ctPML+`slide+xml"/>`, i+1)
		if hasNotes && strings.TrimSpace(pg.Note) != "" {
			fmt.Fprintf(&ct, `<Override PartName="/ppt/notesSlides/notesSlide%d.xml" ContentType="`+ctPML+`notesSlide+xml"/>`, i+1)
		}
	}
	ct.WriteString(`</Types>`)

	now := time.Now().UTC().Format("2006-01-02T15:04:05Z")
	files := []struct {
		name string
		data []byte
	}{
		{"[Content_Types].xml", []byte(ct.String())},
		{"_rels/.rels", []byte(relsXML(
			rel{"rId1", "officeDocument", "ppt/presentation.xml"},
			rel{"rId2", "http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties", "docProps/core.xml"},
			rel{"rId3", "extended-properties", "docProps/app.xml"}))},
		{"docProps/core.xml", []byte(xmlHd + `<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" xmlns:dcmitype="http://purl.org/dc/dcmitype/" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">` +
			`<dc:title>` + xmlText(title) + `</dc:title><dc:creator>PaperROAD</dc:creator><cp:lastModifiedBy>PaperROAD</cp:lastModifiedBy>` +
			`<dcterms:created xsi:type="dcterms:W3CDTF">` + now + `</dcterms:created><dcterms:modified xsi:type="dcterms:W3CDTF">` + now + `</dcterms:modified></cp:coreProperties>`)},
		{"docProps/app.xml", []byte(xmlHd + `<Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties" xmlns:vt="http://schemas.openxmlformats.org/officeDocument/2006/docPropsVTypes">` +
			`<Application>PaperROAD</Application><PresentationFormat>Custom</PresentationFormat>` + fmt.Sprintf(`<Slides>%d</Slides>`, len(pages)) + `<AppVersion>16.0000</AppVersion></Properties>`)},
		{"ppt/slideMasters/slideMaster1.xml", tpl("slideMaster1.xml")},
		{"ppt/slideMasters/_rels/slideMaster1.xml.rels", []byte(relsXML(
			rel{"rId1", "slideLayout", "../slideLayouts/slideLayout1.xml"},
			rel{"rId2", "theme", "../theme/theme1.xml"}))},
		{"ppt/slideLayouts/slideLayout1.xml", tpl("slideLayout1.xml")},
		{"ppt/slideLayouts/_rels/slideLayout1.xml.rels", []byte(relsXML(rel{"rId1", "slideMaster", "../slideMasters/slideMaster1.xml"}))},
		{"ppt/theme/theme1.xml", tpl("theme1.xml")},
		{"ppt/presProps.xml", tpl("presProps.xml")},
		{"ppt/viewProps.xml", tpl("viewProps.xml")},
		{"ppt/tableStyles.xml", tpl("tableStyles.xml")},
	}
	if hasNotes {
		files = append(files,
			struct {
				name string
				data []byte
			}{"ppt/notesMasters/notesMaster1.xml", tpl("notesMaster1.xml")},
			struct {
				name string
				data []byte
			}{"ppt/notesMasters/_rels/notesMaster1.xml.rels", []byte(relsXML(rel{"rId1", "theme", "../theme/theme2.xml"}))},
			struct {
				name string
				data []byte
			}{"ppt/theme/theme2.xml", tpl("theme2.xml")})
	}

	// presentation.xml
	presRels := []rel{
		{"rId1", "slideMaster", "slideMasters/slideMaster1.xml"},
		{"rId2", "presProps", "presProps.xml"},
		{"rId3", "viewProps", "viewProps.xml"},
		{"rId4", "theme", "theme/theme1.xml"},
		{"rId5", "tableStyles", "tableStyles.xml"},
	}
	var pres strings.Builder
	pres.WriteString(xmlHd + `<p:presentation ` + nsA + ` ` + nsR + ` ` + nsP + ` saveSubsetFonts="1">`)
	pres.WriteString(`<p:sldMasterIdLst><p:sldMasterId id="2147483648" r:id="rId1"/></p:sldMasterIdLst>`)
	if hasNotes {
		presRels = append(presRels, rel{"rId6", "notesMaster", "notesMasters/notesMaster1.xml"})
		pres.WriteString(`<p:notesMasterIdLst><p:notesMasterId r:id="rId6"/></p:notesMasterIdLst>`)
	}
	pres.WriteString(`<p:sldIdLst>`)
	for i := range pages {
		rid := fmt.Sprintf("rId%d", 100+i)
		presRels = append(presRels, rel{rid, "slide", fmt.Sprintf("slides/slide%d.xml", i+1)})
		fmt.Fprintf(&pres, `<p:sldId id="%d" r:id="%s"/>`, 256+i, rid)
	}
	pres.WriteString(`</p:sldIdLst>`)
	fmt.Fprintf(&pres, `<p:sldSz cx="%d" cy="%d"/><p:notesSz cx="6858000" cy="9144000"/>`, cx, cy)
	pres.Write(tpl("defaultTextStyle.xml"))
	pres.WriteString(`</p:presentation>`)
	files = append(files,
		struct {
			name string
			data []byte
		}{"ppt/presentation.xml", []byte(pres.String())},
		struct {
			name string
			data []byte
		}{"ppt/_rels/presentation.xml.rels", []byte(relsXML(presRels...))})

	for _, f := range files {
		if err := put(f.name, f.data); err != nil {
			return errors.New("PPT 파일을 쓰지 못했어요")
		}
	}

	for i, pg := range pages {
		n := i + 1
		media := fmt.Sprintf("image%d.%s", n, pg.Ext)
		x, y, w, h := fitRect(cx, cy, pg.W, pg.H)
		slide := xmlHd + `<p:sld ` + nsA + ` ` + nsR + ` ` + nsP + `><p:cSld><p:spTree>` +
			`<p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr>` +
			`<p:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="0" cy="0"/><a:chOff x="0" y="0"/><a:chExt cx="0" cy="0"/></a:xfrm></p:grpSpPr>` +
			fmt.Sprintf(`<p:pic><p:nvPicPr><p:cNvPr id="2" name="%s" descr="%s"/><p:cNvPicPr><a:picLocks noChangeAspect="1"/></p:cNvPicPr><p:nvPr/></p:nvPicPr>`,
				xmlText(fmt.Sprintf("%d쪽", pg.P)), xmlText(fmt.Sprintf("%s %d쪽", title, pg.P))) +
			`<p:blipFill><a:blip r:embed="rId2"/><a:stretch><a:fillRect/></a:stretch></p:blipFill>` +
			fmt.Sprintf(`<p:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr></p:pic>`, x, y, w, h) +
			`</p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sld>`
		srels := []rel{{"rId1", "slideLayout", "../slideLayouts/slideLayout1.xml"}, {"rId2", "image", "../media/" + media}}
		note := strings.TrimSpace(pg.Note)
		if hasNotes && note != "" {
			srels = append(srels, rel{"rId3", "notesSlide", fmt.Sprintf("../notesSlides/notesSlide%d.xml", n)})
		}
		if err := put(fmt.Sprintf("ppt/slides/slide%d.xml", n), []byte(slide)); err != nil {
			return errors.New("PPT 파일을 쓰지 못했어요")
		}
		if err := put(fmt.Sprintf("ppt/slides/_rels/slide%d.xml.rels", n), []byte(relsXML(srels...))); err != nil {
			return errors.New("PPT 파일을 쓰지 못했어요")
		}
		if err := putFile("ppt/media/"+media, pg.File); err != nil {
			return errors.New("슬라이드 그림을 넣지 못했어요")
		}
		if hasNotes && note != "" {
			var paras strings.Builder
			for _, line := range strings.Split(strings.ReplaceAll(note, "\r", ""), "\n") {
				line = strings.TrimRight(line, " ")
				if line == "" {
					paras.WriteString(`<a:p><a:endParaRPr lang="ko-KR"/></a:p>`)
					continue
				}
				paras.WriteString(`<a:p><a:r><a:rPr lang="ko-KR"/><a:t>` + xmlText(line) + `</a:t></a:r></a:p>`)
			}
			ns := xmlHd + `<p:notes ` + nsA + ` ` + nsR + ` ` + nsP + `><p:cSld><p:spTree>` +
				`<p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr>` +
				`<p:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="0" cy="0"/><a:chOff x="0" y="0"/><a:chExt cx="0" cy="0"/></a:xfrm></p:grpSpPr>` +
				`<p:sp><p:nvSpPr><p:cNvPr id="2" name="Slide Image Placeholder 1"/><p:cNvSpPr><a:spLocks noGrp="1" noRot="1" noChangeAspect="1"/></p:cNvSpPr><p:nvPr><p:ph type="sldImg" idx="2"/></p:nvPr></p:nvSpPr><p:spPr/></p:sp>` +
				`<p:sp><p:nvSpPr><p:cNvPr id="3" name="Notes Placeholder 2"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="body" idx="3" sz="quarter"/></p:nvPr></p:nvSpPr><p:spPr/>` +
				`<p:txBody><a:bodyPr/><a:lstStyle/>` + paras.String() + `</p:txBody></p:sp>` +
				`</p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:notes>`
			if err := put(fmt.Sprintf("ppt/notesSlides/notesSlide%d.xml", n), []byte(ns)); err != nil {
				return errors.New("PPT 파일을 쓰지 못했어요")
			}
			if err := put(fmt.Sprintf("ppt/notesSlides/_rels/notesSlide%d.xml.rels", n), []byte(relsXML(
				rel{"rId1", "notesMaster", "../notesMasters/notesMaster1.xml"},
				rel{"rId2", "slide", fmt.Sprintf("../slides/slide%d.xml", n)}))); err != nil {
				return errors.New("PPT 파일을 쓰지 못했어요")
			}
		}
	}
	if err := zw.Close(); err != nil {
		return errors.New("PPT 파일을 마무리하지 못했어요")
	}
	return nil
}
