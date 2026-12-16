package main

// 엔진 기능 시험: 실제 PDF 를 만들어 합치기 · 순서 · 회전 · 나누기 · 압축 · 사진→PDF 를 확인해요.
// (맥 빌드 서버의 build-mac.sh 가 빌드 전에 돌려요)

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"golang.org/x/text/unicode/norm"
)

// noisyJPEG makes a photo-like JPEG (hard to compress, so the PDF is big).
func noisyJPEG(t *testing.T, w, h int, seed int64, q int) []byte {
	t.Helper()
	rnd := rand.New(rand.NewSource(seed))
	im := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := uint8((x*255)/w) ^ uint8(rnd.Intn(60))
			im.Set(x, y, color.RGBA{v, uint8((y * 255) / h), uint8(rnd.Intn(255)), 255})
		}
	}
	var b bytes.Buffer
	jpeg.Encode(&b, im, &jpeg.Options{Quality: q})
	return b.Bytes()
}

func testPNG(t *testing.T, w, h int) []byte {
	im := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			im.Set(x, y, color.NRGBA{uint8(x), uint8(y), 120, 255})
		}
	}
	var b bytes.Buffer
	png.Encode(&b, im)
	return b.Bytes()
}

// makePDF writes an n-page PDF, each page one photo, pages w×h mm.
func makePDF(t *testing.T, path string, n int, w, h float64, imgW, imgH int) {
	t.Helper()
	imgs := map[string][]byte{}
	spec := &PrintSpec{W: w, H: h}
	for i := 0; i < n; i++ {
		id := string(rune('a' + i))
		imgs[id] = noisyJPEG(t, imgW, imgH, int64(i), 95)
		spec.Pages = append(spec.Pages, PrintPage{Ops: []PrintOp{{Type: "image", ID: id, Box: []float64{10, 10, w - 20, h - 20}}}})
	}
	data, _, err := buildPDF(spec, func(id string, _ int) ([]byte, error) { return imgs[id], nil })
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

type testEnv struct {
	t       *testing.T
	dir     string
	handler http.Handler
}

func newTestEnv(t *testing.T) *testEnv {
	dir := t.TempDir()
	sup := filepath.Join(dir, "support")
	os.MkdirAll(sup, 0o755)
	t.Setenv("PAPERROAD_DOWNLOADS", filepath.Join(dir, "Downloads"))
	app = &App{support: sup, token: "tok"}
	app.loadSettings()
	app.files = NewFiles(sup)
	app.outs = NewOutputs(sup)
	app.upd = &Updater{support: sup, status: "idle"}
	app.comp = NewCompressor(sup)
	app.images = NewImageJobs()
	app.files.cleanWork()
	return &testEnv{t: t, dir: dir, handler: app.routes()}
}

func (e *testEnv) call(path string, in any) map[string]any {
	e.t.Helper()
	b, _ := json.Marshal(in)
	req := httptest.NewRequest("POST", path, bytes.NewReader(b))
	req.Host = "127.0.0.1"
	req.Header.Set("x-token", "tok")
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	if out == nil {
		out = map[string]any{}
	}
	out["_code"] = rec.Code
	return out
}

func (e *testEnv) open(paths ...string) []map[string]any {
	e.t.Helper()
	res := e.call("/api/open", map[string]any{"paths": paths})
	var items []map[string]any
	for _, x := range res["items"].([]any) {
		items = append(items, x.(map[string]any))
	}
	if errs := res["errors"].([]any); len(errs) > 0 {
		e.t.Fatalf("open errors: %v", errs)
	}
	return items
}

func pageCount(t *testing.T, p string) int {
	t.Helper()
	n, err := api.PageCountFile(p)
	if err != nil {
		t.Fatalf("%s: %v", p, err)
	}
	return n
}

func rotations(t *testing.T, p string) []int {
	t.Helper()
	ctx, err := api.ReadContextFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var out []int
	for i := 1; i <= ctx.PageCount; i++ {
		d, _, inh, err := ctx.XRefTable.PageDict(i, false)
		if err != nil {
			t.Fatal(err)
		}
		r := 0
		if inh != nil {
			r = inh.Rotate
		}
		if o, ok := d.Find("Rotate"); ok {
			if v, err := ctx.XRefTable.DereferenceInteger(o); err == nil && v != nil {
				r = v.Value()
			}
		}
		out = append(out, ((r%360)+360)%360)
	}
	return out
}

func TestApplyOrientation(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 3, 2)) // 왼쪽 위만 빨강
	src.Set(0, 0, color.RGBA{255, 0, 0, 255})
	red := func(im image.Image, x, y int) bool { r, _, _, _ := im.At(x, y).RGBA(); return r > 0x8000 }
	// 6 = 시계 방향 90도: 왼쪽 위 → 오른쪽 위, 크기 2×3
	d := applyOrientation(src, 6)
	if d.Bounds().Dx() != 2 || d.Bounds().Dy() != 3 || !red(d, 1, 0) {
		t.Fatal("방향 6")
	}
	if d = applyOrientation(src, 8); !red(d, 0, 2) { // 반시계 90도: 왼쪽 아래
		t.Fatal("방향 8")
	}
	if d = applyOrientation(src, 3); !red(d, 2, 1) {
		t.Fatal("방향 3")
	}
}

func widths(t *testing.T, p string) []int {
	t.Helper()
	dims, err := api.PageDimsFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var out []int
	for _, d := range dims {
		out = append(out, int(d.Width+0.5))
	}
	return out
}

func TestMergeReorderRotate(t *testing.T) {
	e := newTestEnv(t)
	src := filepath.Join(e.dir, "자료")
	os.MkdirAll(src, 0o755)
	a := filepath.Join(src, "회의자료.pdf") // 3쪽, A4 세로
	b := filepath.Join(src, "견적서.pdf")   // 2쪽, 가로로 넓은 쪽 (구분용)
	makePDF(t, a, 3, 210, 297, 300, 400)
	makePDF(t, b, 2, 297, 210, 400, 300)
	items := e.open(a, b)
	if len(items) != 2 || items[0]["pages"].(float64) != 3 || items[1]["pages"].(float64) != 2 {
		t.Fatalf("open: %v", items)
	}
	ia, ib := items[0]["id"].(string), items[1]["id"].(string)
	// 견적서 2쪽 → 회의자료 3쪽(90도) → 회의자료 1쪽 → 견적서 1쪽(180도)  (회의자료 2쪽은 뺌)
	res := e.call("/api/build", map[string]any{"task": "merge", "pages": []map[string]any{
		{"id": ib, "p": 2}, {"id": ia, "p": 3, "r": 90}, {"id": ia, "p": 1}, {"id": ib, "p": 1, "r": 180}}})
	if res["ok"] != true {
		t.Fatalf("build: %v", res)
	}
	out := res["path"].(string)
	if composeHangul(filepath.Base(out)) != "견적서_합침.pdf" || filepath.Dir(out) != src { // 첫 페이지의 파일 이름
		t.Fatalf("이름/위치: %s", out)
	}
	if n := pageCount(t, out); n != 4 {
		t.Fatalf("pages %d", n)
	}
	// 폭(회전 반영): 견적서(가로) · 회의자료를 90도 돌림(→ 가로 폭) · 회의자료(세로) · 견적서(가로)
	if got := widths(t, out); got[0] != 842 || got[1] != 842 || got[2] != 595 || got[3] != 842 {
		t.Fatalf("순서(폭): %v", got)
	}
	if got := rotations(t, out); got[0] != 0 || got[1] != 90 || got[2] != 0 || got[3] != 180 {
		t.Fatalf("회전: %v", got)
	}
	// 같은 이름이 있으면 (2)
	res = e.call("/api/build", map[string]any{"task": "merge", "pages": []map[string]any{{"id": ib, "p": 1}, {"id": ia, "p": 1}}})
	if composeHangul(filepath.Base(res["path"].(string))) != "견적서_합침 (2).pdf" {
		t.Fatalf("중복 이름: %v", res["path"])
	}
	// 한 파일 정리(회전 · 삭제) → _정리됨
	res = e.call("/api/build", map[string]any{"task": "organize", "pages": []map[string]any{{"id": ia, "p": 2, "r": 270}, {"id": ia, "p": 1}}})
	if composeHangul(filepath.Base(res["path"].(string))) != "회의자료_정리됨.pdf" || pageCount(t, res["path"].(string)) != 2 {
		t.Fatalf("정리: %v", res)
	}
	if got := rotations(t, res["path"].(string)); got[0] != 270 {
		t.Fatalf("회전 270: %v", got)
	}
	// 원본은 그대로
	if pageCount(t, a) != 3 || pageCount(t, b) != 2 {
		t.Fatal("원본이 바뀜")
	}
	// 최근 작업
	rec := e.call("/api/recent", nil)
	if len(rec["items"].([]any)) != 3 {
		t.Fatalf("recent: %v", rec)
	}
}

func TestSplit(t *testing.T) {
	e := newTestEnv(t)
	p := filepath.Join(e.dir, "계약서.pdf")
	makePDF(t, p, 8, 210, 297, 200, 280)
	id := e.open(p)[0]["id"].(string)

	res := e.call("/api/split", map[string]any{"id": id, "mode": "pick", "pages": []int{6, 2, 3}})
	if res["ok"] != true || composeHangul(filepath.Base(res["path"].(string))) != "계약서_2-3,6쪽.pdf" || pageCount(t, res["path"].(string)) != 3 {
		t.Fatalf("pick: %v", res)
	}
	res = e.call("/api/split", map[string]any{"id": id, "mode": "every", "every": 3})
	if res["ok"] != true || res["folder"] != true || res["count"].(float64) != 3 {
		t.Fatalf("every: %v", res)
	}
	files, _ := filepath.Glob(filepath.Join(res["path"].(string), "*.pdf"))
	if len(files) != 3 || composeHangul(filepath.Base(res["path"].(string))) != "계약서 나눔" {
		t.Fatalf("every files: %v", files)
	}
	if pageCount(t, filepath.Join(res["path"].(string), fsName("계약서_7-8쪽.pdf"))) != 2 {
		t.Fatal("마지막 묶음 2쪽")
	}
	res = e.call("/api/split", map[string]any{"id": id, "mode": "range", "ranges": "1-3, 6, 8-"})
	if res["ok"] != true || res["count"].(float64) != 3 || composeHangul(filepath.Base(res["path"].(string))) != "계약서 나눔 (2)" {
		t.Fatalf("range: %v", res)
	}
	if pageCount(t, filepath.Join(res["path"].(string), fsName("계약서_8쪽.pdf"))) != 1 {
		t.Fatal("8- 은 8쪽만")
	}
	res = e.call("/api/split", map[string]any{"id": id, "mode": "range", "ranges": "3-12"})
	if res["ok"] != false || !strings.Contains(res["error"].(string), "1~8") {
		t.Fatalf("범위 밖: %v", res)
	}
	res = e.call("/api/split", map[string]any{"id": id, "mode": "pick", "pages": []int{}})
	if res["ok"] != false {
		t.Fatalf("빈 선택: %v", res)
	}
}

func TestCompress(t *testing.T) {
	e := newTestEnv(t)
	p := filepath.Join(e.dir, "사진많은자료.pdf")
	makePDF(t, p, 3, 210, 297, 2600, 3400)
	st, _ := os.Stat(p)
	id := e.open(p)[0]["id"].(string)
	res := e.call("/api/compress/estimate", map[string]any{"id": id})
	if res["ok"] != true {
		t.Fatalf("estimate: %v", res)
	}
	sz := res["sizes"].(map[string]any)
	low, mid, high := int64(sz["low"].(float64)), int64(sz["mid"].(float64)), int64(sz["high"].(float64))
	t.Logf("원본 %d · 가볍게 %d · 보통 %d · 강하게 %d", st.Size(), low, mid, high)
	if !(high < mid && mid < low && low < st.Size()) {
		t.Fatalf("크기 순서가 이상해요: %d %d %d (원본 %d)", low, mid, high, st.Size())
	}
	res = e.call("/api/compress/save", map[string]any{"id": id, "level": "mid"})
	if res["ok"] != true || composeHangul(filepath.Base(res["path"].(string))) != "사진많은자료_압축.pdf" || pageCount(t, res["path"].(string)) != 3 {
		t.Fatalf("save: %v", res)
	}
}

func TestImagesToPDFAndRender(t *testing.T) {
	e := newTestEnv(t)
	dir := filepath.Join(e.dir, "사진")
	os.MkdirAll(dir, 0o755)
	j := filepath.Join(dir, "영수증_01.jpg")
	os.WriteFile(j, noisyJPEG(t, 400, 300, 1, 80), 0o644) // 가로 사진
	pn := filepath.Join(dir, "스캔.png")
	os.WriteFile(pn, testPNG(t, 300, 500), 0o644) // 세로 사진
	items := e.open(j, pn)
	res := e.call("/api/img2pdf", map[string]any{"items": []map[string]any{{"id": items[0]["id"]}, {"id": items[1]["id"], "r": 90}},
		"paper": "a4", "orient": "auto", "margin": "narrow", "name": "사진모음"})
	if res["ok"] != true || composeHangul(filepath.Base(res["path"].(string))) != "사진모음.pdf" {
		t.Fatalf("img2pdf: %v", res)
	}
	// 가로 사진 → 가로 A4, 세로 사진을 90도 돌림 → 가로 A4
	if got := widths(t, res["path"].(string)); got[0] != 842 || got[1] != 842 {
		t.Fatalf("용지 방향: %v", got)
	}
	res = e.call("/api/img2pdf", map[string]any{"items": []map[string]any{{"id": items[1]["id"]}}, "paper": "photo", "margin": "none"})
	if res["ok"] != true || composeHangul(filepath.Base(res["path"].(string))) != "사진모음 (2).pdf" {
		t.Fatalf("photo: %v", res)
	}

	// 직접 입력 용지 (v1.3): 148 × 210 mm, 방향 자동 → 가로 사진은 가로(210mm = 595pt), 세로로 고정하면 148mm = 420pt
	res = e.call("/api/img2pdf", map[string]any{"items": []map[string]any{{"id": items[0]["id"]}, {"id": items[1]["id"]}},
		"paper": "custom", "w": 148, "h": 210, "orient": "auto", "margin": "none", "name": "직접"})
	if res["ok"] != true {
		t.Fatalf("custom: %v", res)
	}
	if got := widths(t, res["path"].(string)); got[0] != 595 || got[1] != 420 {
		t.Fatalf("직접 입력 용지: %v", got)
	}
	res = e.call("/api/img2pdf", map[string]any{"items": []map[string]any{{"id": items[0]["id"]}},
		"paper": "custom", "w": 200, "h": 200, "orient": "portrait", "margin": "narrow", "name": "정사각"})
	if got := widths(t, res["path"].(string)); res["ok"] != true || got[0] != 567 {
		t.Fatalf("정사각 용지: %v %v", res, got)
	}
	res = e.call("/api/img2pdf", map[string]any{"items": []map[string]any{{"id": items[0]["id"]}}, "paper": "custom", "w": 5, "h": 210})
	if res["ok"] == true || !strings.Contains(res["error"].(string), "20mm") {
		t.Fatalf("너무 작은 용지를 막아야 해요: %v", res)
	}

	// v1.4: 한 쪽에 2장 · 4장, 꽉 채우기 · 남길 부분, 사진 용량
	four := []map[string]any{{"id": items[0]["id"]}, {"id": items[1]["id"]}, {"id": items[0]["id"]}, {"id": items[1]["id"]}, {"id": items[0]["id"]}}
	res = e.call("/api/img2pdf", map[string]any{"items": four, "paper": "photo", "perPage": 4, "margin": "narrow", "name": "넷"})
	if got := widths(t, res["path"].(string)); res["ok"] != true || len(got) != 2 || got[0] != 842 { // 사진 크기 → A4, 첫 사진 가로 → 가로 A4, 5장 → 2쪽
		t.Fatalf("한 쪽에 4장: %v %v", res, got)
	}
	res = e.call("/api/img2pdf", map[string]any{"items": four[:2], "paper": "a4", "perPage": 2, "name": "둘"})
	if got := widths(t, res["path"].(string)); res["ok"] != true || len(got) != 1 || got[0] != 595 { // 가로 사진 2장 → 세로 A4 위아래
		t.Fatalf("한 쪽에 2장: %v %v", res, got)
	}
	pv := e.call("/api/img2pdf/preview", map[string]any{"items": four[:2], "paper": "a4", "perPage": 2, "margin": "none", "fit": "cover", "anchor": "start"})
	pages := pv["pages"].([]any)
	pg0 := pages[0].(map[string]any)
	ops := pg0["ops"].([]any)
	o0, o1 := ops[0].(map[string]any), ops[1].(map[string]any)
	b0, c0 := o0["box"].([]any), o0["clip"].([]any)
	// 칸: 210 × 147mm (위). 400×300 사진을 꽉 채우면 210 × 157.5 → 위를 남기므로 y = 0, 칸으로 가림
	if len(pages) != 1 || b0[1].(float64) != 0 || int(b0[3].(float64)*10) != 1575 || int(c0[3].(float64)) != 147 {
		t.Fatalf("꽉 채우기 · 위쪽: %v", pg0)
	}
	b1 := o1["box"].([]any) // 300×500 세로 사진(아래 칸): 가로 210 에 맞춰 350 높이, 위를 남김 → y = 150 (칸 시작)
	if int(b1[1].(float64)) != 150 || o1["clip"] == nil {
		t.Fatalf("꽉 채우기 아래 칸: %v", o1)
	}
	pv = e.call("/api/img2pdf/preview", map[string]any{"items": four[:1], "paper": "a4", "fit": "contain"})
	if pv["pages"].([]any)[0].(map[string]any)["ops"].([]any)[0].(map[string]any)["clip"] != nil {
		t.Fatalf("여백 두기에는 가림이 없어야 해요: %v", pv)
	}
	big := filepath.Join(dir, "큰사진.jpg")
	os.WriteFile(big, noisyJPEG(t, 3200, 2400, 3, 95), 0o644)
	bi := e.open(big)
	sizes := map[string]int64{}
	for _, q := range []string{"original", "normal", "light"} {
		res = e.call("/api/img2pdf", map[string]any{"items": []map[string]any{{"id": bi[0]["id"]}}, "paper": "a4", "quality": q, "name": "용량_" + q})
		st, err := os.Stat(res["path"].(string))
		if res["ok"] != true || err != nil {
			t.Fatalf("용량 %s: %v", q, res)
		}
		sizes[q] = st.Size()
	}
	if !(sizes["normal"] < sizes["original"] && sizes["light"] < sizes["normal"]) {
		t.Fatalf("사진 용량 줄이기: %v", sizes)
	}

	// PDF → 그림 (화면이 그린 그림을 저장)
	p := filepath.Join(e.dir, "계약서.pdf")
	makePDF(t, p, 3, 210, 297, 100, 140)
	id := e.open(p)[0]["id"].(string)
	b := e.call("/api/images/begin", map[string]any{"id": id, "ext": "jpg", "count": 2, "task": "jpg"})
	job := b["job"].(string)
	for _, pg := range []string{"1", "3"} {
		req := httptest.NewRequest("POST", "/api/images/put?job="+job+"&p="+pg, bytes.NewReader(noisyJPEG(t, 50, 70, 2, 80)))
		req.Host = "127.0.0.1"
		req.Header.Set("x-token", "tok")
		rec := httptest.NewRecorder()
		e.handler.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("put: %s", rec.Body.String())
		}
	}
	end := e.call("/api/images/end", map[string]any{"job": job})
	if end["ok"] != true || composeHangul(filepath.Base(end["path"].(string))) != "계약서 JPG" || end["count"].(float64) != 2 {
		t.Fatalf("end: %v", end)
	}
	if !fileExists(filepath.Join(end["path"].(string), fsName("계약서_3쪽.jpg"))) {
		t.Fatal("계약서_3쪽.jpg 없음")
	}
}

func TestSaveToSettings(t *testing.T) {
	e := newTestEnv(t)
	p := filepath.Join(e.dir, "a.pdf")
	makePDF(t, p, 1, 100, 100, 50, 50)
	id := e.open(p)[0]["id"].(string)
	e.call("/api/settings", map[string]any{"saveTo": "downloads"})
	res := e.call("/api/build", map[string]any{"pages": []map[string]any{{"id": id, "p": 1}}})
	if filepath.Dir(res["path"].(string)) != filepath.Join(e.dir, "Downloads") {
		t.Fatalf("downloads: %v", res["path"])
	}
	e.call("/api/settings", map[string]any{"saveTo": "ask"})
	res = e.call("/api/build", map[string]any{"pages": []map[string]any{{"id": id, "p": 1}}})
	if res["ok"] != false {
		t.Fatalf("ask 인데 폴더 없음: %v", res)
	}
	other := filepath.Join(e.dir, "고른폴더")
	os.MkdirAll(other, 0o755)
	res = e.call("/api/build", map[string]any{"pages": []map[string]any{{"id": id, "p": 1}}, "dir": other})
	if filepath.Dir(res["path"].(string)) != other {
		t.Fatalf("ask: %v", res)
	}
	// 다룰 수 없는 파일 · 손상된 PDF
	bad := filepath.Join(e.dir, "메모.txt")
	os.WriteFile(bad, []byte("x"), 0o644)
	broken := filepath.Join(e.dir, "깨짐.pdf")
	os.WriteFile(broken, []byte("%PDF-1.4 broken"), 0o644)
	r := e.call("/api/open", map[string]any{"paths": []string{bad, broken}})
	if len(r["errors"].([]any)) != 2 {
		t.Fatalf("errors: %v", r)
	}
}

func TestParseRanges(t *testing.T) {
	s, err := parseRanges("1-3, 6，8-", 10)
	if err != nil || len(s) != 3 || s[2].from != 8 || s[2].to != 10 {
		t.Fatalf("%v %v", s, err)
	}
	if _, err := parseRanges("가나다", 10); err == nil {
		t.Fatal("잘못된 글자")
	}
	if compactPages([]int{6, 2, 3, 9, 10, 11}) != "2-3,6,9-11" {
		t.Fatal(compactPages([]int{6, 2, 3, 9, 10, 11}))
	}
}

// 원본 이름이 길거나 원본 폴더에 쓸 수 없어도 그림 저장이 되는지 (2026-12-09 '그림을 저장하지 못했어요')
func TestImagesLongNameAndFallback(t *testing.T) {
	e := newTestEnv(t)
	put := func(job, pg string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/api/images/put?job="+job+"&p="+pg, bytes.NewReader(noisyJPEG(t, 50, 70, 2, 80)))
		req.Host = "127.0.0.1"
		req.Header.Set("x-token", "tok")
		rec := httptest.NewRecorder()
		e.handler.ServeHTTP(rec, req)
		return rec
	}
	// 1) 긴 한글 이름 (파일은 만들 수 있지만 "_12쪽.jpg" 를 붙이면 255바이트를 넘는 길이)
	long := strings.Repeat("가나다라마바사아자차", 8) + "에관한연구" // 85자 = 255바이트 넘지 않게 원본만 겨우
	long = long[:246]                                                // 82자 = 246바이트 + ".pdf" = 250
	p := filepath.Join(e.dir, long+".pdf")
	makePDF(t, p, 12, 210, 297, 100, 140)
	id := e.open(p)[0]["id"].(string)
	b := e.call("/api/images/begin", map[string]any{"id": id, "ext": "jpg", "count": 2, "task": "toimg"})
	job := b["job"].(string)
	for _, pg := range []string{"1", "12"} {
		if rec := put(job, pg); rec.Code != 200 {
			t.Fatalf("긴 이름 put: %s", rec.Body.String())
		}
	}
	end := e.call("/api/images/end", map[string]any{"job": job})
	if end["ok"] != true || end["count"].(float64) != 2 {
		t.Fatalf("긴 이름 end: %v", end)
	}
	ents, _ := os.ReadDir(end["path"].(string))
	for _, en := range ents {
		if len(en.Name()) > maxNameBytes || !strings.HasSuffix(composeHangul(en.Name()), "쪽.jpg") {
			t.Fatalf("이름이 길거나 꼬리가 없음: %q (%d)", en.Name(), len(en.Name()))
		}
	}

	// 2) 저장 도중 원본 폴더에 쓸 수 없게 되면 다운로드 폴더로 옮겨서 저장
	src := filepath.Join(e.dir, "원본")
	os.MkdirAll(src, 0o755)
	p2 := filepath.Join(src, "보고서.pdf")
	makePDF(t, p2, 3, 210, 297, 100, 140)
	id2 := e.open(p2)[0]["id"].(string)
	b = e.call("/api/images/begin", map[string]any{"id": id2, "ext": "jpg", "count": 2, "task": "toimg"})
	job = b["job"].(string)
	if rec := put(job, "1"); rec.Code != 200 {
		t.Fatalf("put 1: %s", rec.Body.String())
	}
	jdir := filepath.Join(src, fsName("보고서 JPG"))
	os.Chmod(jdir, 0o555) // 쓰기 막기 (root 면 무시돼서 아래에서 폴더를 파일로 바꿔치기)
	if os.Geteuid() == 0 {
		os.Rename(filepath.Join(jdir, fsName("보고서_1쪽.jpg")), filepath.Join(src, "keep.jpg"))
		os.Remove(jdir)
		os.WriteFile(jdir, []byte("x"), 0o644)
	}
	if rec := put(job, "2"); rec.Code != 200 {
		t.Fatalf("막힌 폴더 → 다운로드 폴더 put: %s", rec.Body.String())
	}
	end = e.call("/api/images/end", map[string]any{"job": job})
	if end["ok"] != true || end["moved"] != true || filepath.Dir(end["path"].(string)) != downloadsDir() ||
		!fileExists(filepath.Join(end["path"].(string), fsName("보고서_2쪽.jpg"))) {
		t.Fatalf("옮겨 저장 end: %v", end)
	}
	if os.Geteuid() != 0 && !fileExists(filepath.Join(end["path"].(string), fsName("보고서_1쪽.jpg"))) {
		t.Fatal("먼저 저장한 1쪽도 함께 옮겨야 해요")
	}
	os.Chmod(jdir, 0o755)

	// 3) 한 장짜리: 원본 폴더가 사라지면 다운로드 폴더에 저장
	src3 := filepath.Join(e.dir, "원본3")
	os.MkdirAll(src3, 0o755)
	p3 := filepath.Join(src3, "메모.pdf")
	makePDF(t, p3, 2, 210, 297, 100, 140)
	id3 := e.open(p3)[0]["id"].(string)
	b = e.call("/api/images/begin", map[string]any{"id": id3, "ext": "png", "count": 1, "task": "toimg"})
	job = b["job"].(string)
	os.RemoveAll(src3)
	png := testPNG(t, 40, 40)
	req := httptest.NewRequest("POST", "/api/images/put?job="+job+"&p=2", bytes.NewReader(png))
	req.Host = "127.0.0.1"
	req.Header.Set("x-token", "tok")
	rr := httptest.NewRecorder()
	e.handler.ServeHTTP(rr, req)
	if rr.Code != 200 {
		t.Fatalf("다운로드 폴더로 옮겨 저장 실패: %s", rr.Body.String())
	}
	end = e.call("/api/images/end", map[string]any{"job": job})
	if end["ok"] != true || end["moved"] != true || filepath.Dir(end["path"].(string)) != downloadsDir() {
		t.Fatalf("옮겨 저장 end: %v", end)
	}
}

// v1.4.2: 고른 폴더에 쓰다가 막혀도 그림이 두 곳으로 나뉘지 않아야 해요 (사용자 신고 2026-12-16)
func TestImagesSaveFallback(t *testing.T) {
	putPage := func(e *testEnv, job, pg string) int {
		req := httptest.NewRequest("POST", "/api/images/put?job="+job+"&p="+pg, bytes.NewReader(noisyJPEG(t, 40, 60, 2, 80)))
		req.Host = "127.0.0.1"
		req.Header.Set("x-token", "tok")
		rec := httptest.NewRecorder()
		e.handler.ServeHTTP(rec, req)
		return rec.Code
	}
	origW, origR, origRn, origWait := imgWriteFile, imgRemove, imgRename, imgRetryWait
	t.Cleanup(func() { imgWriteFile, imgRemove, imgRename, imgRetryWait = origW, origR, origRn, origWait })
	imgRetryWait = []time.Duration{time.Millisecond, time.Millisecond}

	run := func(name string, failFrom int, transient bool, lockOld bool) (map[string]any, string, string) {
		e := newTestEnv(t)
		p := filepath.Join(e.dir, name+".pdf")
		makePDF(t, p, 4, 100, 140, 40, 60)
		id := e.open(p)[0]["id"].(string)
		chosen := filepath.Join(e.dir, "고른폴더")
		os.MkdirAll(chosen, 0o755)
		e.call("/api/settings", map[string]any{"saveTo": "ask"})
		b := e.call("/api/images/begin", map[string]any{"id": id, "ext": "jpg", "count": 4, "task": "toimg", "dir": chosen})
		job := b["job"].(string)
		n, fails := 0, 0
		imgWriteFile = func(path string, data []byte, perm os.FileMode) error {
			if strings.HasPrefix(path, chosen) {
				n++
				if n > failFrom && (!transient || fails < 1) {
					fails++
					return os.ErrPermission
				}
			}
			return os.WriteFile(path, data, perm)
		}
		imgRemove = func(path string) error {
			if lockOld && strings.HasPrefix(path, chosen) {
				return os.ErrPermission
			}
			return os.Remove(path)
		}
		imgRename = func(a, b string) error {
			if lockOld {
				return syscall.EXDEV // 다른 디스크 · 동기화 폴더처럼: 복사로 옮겨요
			}
			return os.Rename(a, b)
		}
		for _, pg := range []string{"1", "2", "3", "4"} {
			if c := putPage(e, job, pg); c != 200 {
				t.Fatalf("%s put %s: %d", name, pg, c)
			}
		}
		end := e.call("/api/images/end", map[string]any{"job": job})
		return end, chosen, filepath.Join(e.dir, "Downloads")
	}
	count := func(dir string) int {
		n := 0
		filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() && strings.HasSuffix(p, ".jpg") {
				n++
			}
			return nil
		})
		return n
	}

	// 1) 잠깐 막혔다 풀림 → 다시 써서 모두 고른 폴더에
	end, chosen, dl := run("잠깐", 1, true, false)
	if end["moved"] == true || count(chosen) != 4 || count(dl) != 0 {
		t.Fatalf("잠깐 막힘: %v chosen=%d dl=%d", end, count(chosen), count(dl))
	}
	// 2) 계속 막힘 → 이미 쓴 1장까지 모두 다운로드 폴더로, 고른 폴더에는 남지 않음
	end, chosen, dl = run("계속", 1, false, false)
	if end["moved"] != true || count(dl) != 4 || count(chosen) != 0 || end["count"].(float64) != 4 {
		t.Fatalf("계속 막힘: %v chosen=%d dl=%d", end, count(chosen), count(dl))
	}
	if fileExists(filepath.Join(chosen, "계속 JPG")) {
		t.Fatal("빈 폴더가 남음")
	}
	// 3) 계속 막힘 + 원래 것을 못 지움 → 다운로드 폴더에 4장 모두 + 남은 1장을 알려 줌
	end, chosen, dl = run("잠김", 1, false, true)
	if end["moved"] != true || count(dl) != 4 || end["left"].(float64) != 1 {
		t.Fatalf("잠김: %v chosen=%d dl=%d", end, count(chosen), count(dl))
	}
}

// v1.4.3: 맥에서 만드는 이름은 Finder 와 같은 풀어 쓴 한글(NFD) — 공유 폴더(NAS)에서 Finder 가 못 찾던 문제 (오류 -43)
func TestFsNameNFD(t *testing.T) {
	t.Setenv("PAPERROAD_FAKE_FSNAME", "darwin")
	dir := t.TempDir()
	p := uniquePath(dir, "3기 수료자 명단 (사진)_1쪽.jpg")
	if filepath.Base(p) != norm.NFD.String("3기 수료자 명단 (사진)_1쪽.jpg") {
		t.Fatalf("NFD 가 아님: %q", filepath.Base(p))
	}
	if appleNFD("★새가족★ 豈") != norm.NFD.String("★새가족★ ")+"豈" { // 한자 호환 글자(U+F900)는 그대로
		t.Fatal("애플식 NFD")
	}
	d, err := uniqueDir(dir, "보고서 JPG")
	if err != nil || filepath.Base(d) != norm.NFD.String("보고서 JPG") { // (비교는 글자 그대로)
		t.Fatalf("폴더: %q %v", d, err)
	}
	t.Setenv("PAPERROAD_FAKE_FSNAME", "")
	if runtime.GOOS != "darwin" && filepath.Base(uniquePath(dir, "가나.pdf")) != "가나.pdf" {
		t.Fatal("맥이 아니면 그대로")
	}
}

// 예전 버전이 공유 폴더에 남긴 모아 쓴 이름의 폴더 · 그림을 Finder 가 찾을 수 있는 이름으로 (한 번만)
func TestRepairAbandonedImageFolders(t *testing.T) {
	e := newTestEnv(t)
	t.Setenv("PAPERROAD_FAKE_FSNAME", "darwin")
	nas := filepath.Join(e.dir, "행정공유")
	old := filepath.Join(nas, "3기 수료자 명단 (사진) JPG")
	empty := filepath.Join(nas, "3기 수료자 명단 (사진) JPG (2)")
	os.MkdirAll(old, 0o755)
	os.MkdirAll(empty, 0o755)
	os.WriteFile(filepath.Join(old, "3기 수료자 명단 (사진)_1쪽.jpg"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(nas, "다른 파일.pdf"), []byte("x"), 0o644)
	log := "12-16 15:21:40 [47917] 그림 저장 위치를 다운로드 폴더로 바꿈 · " + old + " → /Users/x/Downloads/a JPG\n" +
		"12-16 15:22:02 [47917] 그림 저장 위치를 다운로드 폴더로 바꿈 · " + empty + " → /Users/x/Downloads/a JPG (2)\n" +
		"12-16 15:22:02 [47917] 그림 저장 위치를 다운로드 폴더로 바꿈 · " + nas + " → /Users/x/Downloads\n"
	os.WriteFile(filepath.Join(app.support, "launcher.log"), []byte(log), 0o644)
	app.repairAbandonedImageFolders()
	// 디스크에 적힌 이름 그대로 확인해요 (맥 디스크는 두 모양을 같게 봐서 fileExists 로는 알 수 없어요)
	names := func(d string) []string {
		var out []string
		ents, _ := os.ReadDir(d)
		for _, e := range ents {
			out = append(out, e.Name())
		}
		return out
	}
	got := names(nas)
	want := norm.NFD.String("3기 수료자 명단 (사진) JPG")
	if len(got) != 2 || !slices.Contains(got, want) {
		t.Fatalf("폴더 이름을 고치지 않음: %q", got)
	}
	if g := names(filepath.Join(nas, want)); len(g) != 1 || g[0] != norm.NFD.String("3기 수료자 명단 (사진)_1쪽.jpg") {
		t.Fatalf("그림 이름을 고치지 않음: %q", g)
	}
	if slices.Contains(got, filepath.Base(empty)) || slices.Contains(got, norm.NFD.String(filepath.Base(empty))) || !fileExists(filepath.Join(nas, "다른 파일.pdf")) {
		t.Fatal("빈 폴더만 지워야 함")
	}
	if !fileExists(filepath.Join(app.support, "repaired-names-1")) {
		t.Fatal("한 번만 하도록 표시")
	}
}
