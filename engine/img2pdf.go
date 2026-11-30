package main

// 이미지 → PDF
//   용지: photo = 사진 크기 그대로 (사진 비율 그대로, 150dpi 기준 · 긴 변 100~600mm)
//         a4 · letter = 그 용지 한가운데에 사진을 맞춰 넣어요
//         custom = 사용자가 적은 가로 × 세로(mm, 한 변 20~1500mm) — 용지처럼 방향을 따라요 (v1.3)
//   방향: auto = 사진이 가로로 길면 가로 용지 · portrait · landscape
//   여백: none 0mm · narrow 8mm · normal 18mm
//   v1.4:
//   맞춤: contain = 사진 전체가 보이게(남는 곳은 흰 여백) · cover = 칸을 꽉 채우고 넘치는 가장자리는 잘라요
//   남길 부분(cover 일 때): start = 위(가로로 넘치면 왼쪽) · center · end = 아래(오른쪽)
//   한 쪽에: 1 · 2 · 4장 (2장 이상이면 '사진 크기' 용지 대신 A4)
//            2장: 자동이면 첫 사진이 가로 사진 → 세로 용지에 위아래로, 세로 사진 → 가로 용지에 나란히
//   사진 용량: original = 그대로 · normal = 긴 변 2400px · JPEG 85 · light = 긴 변 1600px · JPEG 72

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	xdraw "golang.org/x/image/draw"
)

type imgSpec struct {
	ID string `json:"id"`
	R  int    `json:"r"`
}

type imgLayoutIn struct {
	Items   []imgSpec `json:"items"`
	Paper   string    `json:"paper"`
	Orient  string    `json:"orient"`
	Margin  string    `json:"margin"`
	W       float64   `json:"w"` // custom 용지 (mm)
	H       float64   `json:"h"`
	Fit     string    `json:"fit"`     // contain | cover
	Anchor  string    `json:"anchor"`  // start | center | end
	PerPage int       `json:"perPage"` // 1 | 2 | 4
	Quality string    `json:"quality"` // original | normal | light
}

func marginMM(m string) float64 {
	switch m {
	case "narrow":
		return 8
	case "normal":
		return 18
	}
	return 0
}

// 한 쪽에 여러 장일 때 사진 사이 간격 (mm)
func gapMM(m string) float64 {
	switch m {
	case "narrow":
		return 6
	case "normal":
		return 8
	}
	return 3
}

// 사진 크기 (방향 정보 반영 전 픽셀, EXIF 방향) — 미리 보기가 자주 묻기 때문에 기억해 둬요
type imgDim struct{ w, h, orient int }

var (
	dimMu    sync.Mutex
	dimCache = map[string]imgDim{}
)

func (a *App) imageDims(it *Item) (imgDim, error) {
	dimMu.Lock()
	d, ok := dimCache[it.ID]
	dimMu.Unlock()
	if ok {
		return d, nil
	}
	b, err := a.files.itemBytes(it)
	if err != nil {
		return d, err
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return d, errors.New(it.Name + " 사진을 읽지 못했어요")
	}
	d = imgDim{cfg.Width, cfg.Height, 1}
	if len(b) > 3 && b[0] == 0xFF && b[1] == 0xD8 {
		d.orient = exifOrientation(b)
	}
	dimMu.Lock()
	dimCache[it.ID] = d
	dimMu.Unlock()
	return d, nil
}

// place puts a photo (iw × ih) into a cell. cover 면 칸을 꽉 채우고 칸 밖은 가려요(clip).
func place(iw, ih float64, cell [4]float64, fit, anchor string) (box, clip []float64) {
	cx, cy, cw, ch := cell[0], cell[1], cell[2], cell[3]
	sc := math.Min(cw/iw, ch/ih)
	if fit == "cover" {
		sc = math.Max(cw/iw, ch/ih)
	}
	bw, bh := iw*sc, ih*sc
	pos := func(start, size, b float64) float64 {
		if b <= size+0.01 || fit != "cover" {
			return start + (size-b)/2
		}
		switch anchor {
		case "start":
			return start
		case "end":
			return start + size - b
		}
		return start + (size-b)/2
	}
	box = []float64{pos(cx, cw, bw), pos(cy, ch, bh), bw, bh}
	if fit == "cover" && (bw > cw+0.01 || bh > ch+0.01) {
		clip = []float64{cx, cy, cw, ch}
	}
	return box, clip
}

// layoutImages turns the photos into page layouts (mm).
func (a *App) layoutImages(in imgLayoutIn) (*PrintSpec, error) {
	paper, n := in.Paper, in.PerPage
	if n != 2 && n != 4 {
		n = 1
	}
	if paper == "custom" {
		if !(in.W >= 20 && in.W <= 1500 && in.H >= 20 && in.H <= 1500) {
			return nil, errors.New("용지 크기는 한 변이 20mm(2cm)에서 1500mm(150cm) 사이여야 해요")
		}
	} else if paper != "a4" && paper != "letter" {
		paper = "photo"
	}
	if n > 1 && paper == "photo" {
		paper = "a4"
	}
	if len(in.Items) == 0 {
		return nil, errors.New("PDF로 만들 사진을 넣어 주세요")
	}
	if len(in.Items) > 1000 {
		return nil, errors.New("사진이 너무 많아요 (1000장까지)")
	}
	m := marginMM(in.Margin)

	type photo struct {
		id     string
		r      int
		iw, ih float64
	}
	photos := make([]photo, 0, len(in.Items))
	for _, s := range in.Items {
		it, ok := a.files.Get(s.ID)
		if !ok {
			return nil, errors.New("넣은 사진을 찾지 못했어요. 사진을 다시 넣어 주세요")
		}
		if it.Kind != "image" {
			return nil, errors.New(it.Name + " 은(는) 사진이 아니에요")
		}
		d, err := a.imageDims(it)
		if err != nil {
			return nil, err
		}
		iw, ih := float64(d.w), float64(d.h)
		if d.orient >= 5 && d.orient <= 8 {
			iw, ih = ih, iw
		}
		r := ((s.R % 360) + 360) % 360
		if r == 90 || r == 270 {
			iw, ih = ih, iw
		}
		photos = append(photos, photo{it.ID, r, iw, ih})
	}

	ps := &PrintSpec{}
	maxW, maxH := 0.0, 0.0
	for start := 0; start < len(photos); start += n {
		group := photos[start:min(start+n, len(photos))]
		first := group[0]
		firstLand := first.iw > first.ih
		var pw, ph float64
		switch paper {
		case "a4":
			pw, ph = 210, 297
		case "letter":
			pw, ph = 215.9, 279.4
		case "custom":
			pw, ph = math.Min(in.W, in.H), math.Max(in.W, in.H)
		default: // 사진 크기 그대로 (한 쪽에 1장일 때만)
			const dpi = 150.0
			w, h := first.iw/dpi*25.4, first.ih/dpi*25.4
			long := math.Max(w, h)
			scale := 1.0
			if long > 600 {
				scale = 600 / long
			} else if long < 100 {
				scale = 100 / long
			}
			pw, ph = w*scale+2*m, h*scale+2*m
		}
		if paper != "photo" {
			land := firstLand
			if n == 2 {
				land = !firstLand // 가로 사진 2장은 세로 용지에 위아래로가 가장 크게 들어가요
			}
			switch in.Orient {
			case "portrait":
				land = false
			case "landscape":
				land = true
			}
			if land && pw != ph {
				pw, ph = ph, pw
			}
		}
		cw, ch := pw-2*m, ph-2*m
		var cells [][4]float64
		g := gapMM(in.Margin)
		switch n {
		case 1:
			cells = [][4]float64{{m, m, cw, ch}}
		case 2:
			if pw > ph { // 가로 용지: 나란히
				w := (cw - g) / 2
				cells = [][4]float64{{m, m, w, ch}, {m + w + g, m, w, ch}}
			} else { // 세로 용지: 위아래
				h := (ch - g) / 2
				cells = [][4]float64{{m, m, cw, h}, {m, m + h + g, cw, h}}
			}
		case 4:
			w, h := (cw-g)/2, (ch-g)/2
			cells = [][4]float64{{m, m, w, h}, {m + w + g, m, w, h}, {m, m + h + g, w, h}, {m + w + g, m + h + g, w, h}}
		}
		if cells[0][2] < 10 || cells[0][3] < 10 {
			return nil, errors.New("여백이 너무 커요. 여백을 줄이거나 용지를 키워 주세요")
		}
		var ops []PrintOp
		for i, p := range group {
			box, clip := place(p.iw, p.ih, cells[i], in.Fit, in.Anchor)
			ops = append(ops, PrintOp{Type: "image", ID: p.id, Box: box, Clip: clip, Rot: p.r})
		}
		ps.Pages = append(ps.Pages, PrintPage{Ops: ops})
		ps.geo = append(ps.geo, [2]float64{pw, ph})
		maxW, maxH = math.Max(maxW, pw), math.Max(maxH, ph)
	}
	ps.W, ps.H = maxW, maxH
	return ps, nil
}

// shrinkPhoto makes a phone photo lighter for the PDF: 긴 변을 줄이고 JPEG 로 다시 저장해요.
// EXIF 방향은 픽셀에 그대로 적용해요(새 JPEG 에는 EXIF 가 없어서). 작아지지 않으면 원본 그대로.
func shrinkPhoto(b []byte, quality string) []byte {
	maxSide, q := 0, 0
	switch quality {
	case "normal":
		maxSide, q = 2400, 85
	case "light":
		maxSide, q = 1600, 72
	default:
		return b
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return b
	}
	isJPEG := len(b) > 3 && b[0] == 0xFF && b[1] == 0xD8
	long := max(cfg.Width, cfg.Height)
	if long <= maxSide && (isJPEG || len(b) < 1<<20) {
		return b
	}
	src, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return b
	}
	if isJPEG {
		src = applyOrientation(src, exifOrientation(b))
	}
	sb := src.Bounds()
	w, h := sb.Dx(), sb.Dy()
	if long > maxSide {
		k := float64(maxSide) / float64(long)
		w, h = max(1, int(math.Round(float64(w)*k))), max(1, int(math.Round(float64(h)*k)))
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), &image.Uniform{color.White}, image.Point{}, draw.Src) // 투명한 곳은 흰색
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, sb, xdraw.Over, nil)
	var out bytes.Buffer
	if err := jpeg.Encode(&out, dst, &jpeg.Options{Quality: q}); err != nil || out.Len() >= len(b) {
		return b
	}
	return out.Bytes()
}

// applyOrientation turns EXIF orientation 2~8 into real pixels.
func applyOrientation(src image.Image, o int) image.Image {
	if o < 2 || o > 8 {
		return src
	}
	sb := src.Bounds()
	W, H := sb.Dx(), sb.Dy()
	dw, dh := W, H
	if o >= 5 {
		dw, dh = H, W
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			var sx, sy int
			switch o {
			case 2:
				sx, sy = W-1-x, y
			case 3:
				sx, sy = W-1-x, H-1-y
			case 4:
				sx, sy = x, H-1-y
			case 5:
				sx, sy = y, x
			case 6:
				sx, sy = y, H-1-x
			case 7:
				sx, sy = W-1-y, H-1-x
			case 8:
				sx, sy = W-1-y, x
			}
			dst.Set(x, y, src.At(sb.Min.X+sx, sb.Min.Y+sy))
		}
	}
	return dst
}

// POST {items, paper, orient, margin, w, h, fit, anchor, perPage} → 쪽마다 용지 크기와 사진 자리 (화면의 '쪽 미리 보기')
func (a *App) handleImg2PDFPreview(w http.ResponseWriter, r *http.Request) {
	var in imgLayoutIn
	if err := readJSON(r, &in); err != nil {
		jsonError(w, 400, "bad request")
		return
	}
	spec, err := a.layoutImages(in)
	if err != nil {
		jsonError(w, 400, err.Error())
		return
	}
	type op struct {
		ID   string    `json:"id"`
		R    int       `json:"r"`
		Box  []float64 `json:"box"`
		Clip []float64 `json:"clip,omitempty"`
	}
	type page struct {
		W   float64 `json:"w"`
		H   float64 `json:"h"`
		Ops []op    `json:"ops"`
	}
	pages := make([]page, 0, len(spec.Pages))
	for i, p := range spec.Pages {
		pg := page{W: spec.geo[i][0], H: spec.geo[i][1]}
		for _, o := range p.Ops {
			pg.Ops = append(pg.Ops, op{o.ID, o.Rot, o.Box, o.Clip})
		}
		pages = append(pages, pg)
	}
	writeJSON(w, map[string]any{"pages": pages})
}

// POST {items:[{id,r}], paper, orient, margin, w, h, fit, anchor, perPage, quality, name, dir}
func (a *App) handleImg2PDF(w http.ResponseWriter, r *http.Request) {
	var in struct {
		imgLayoutIn
		Name string `json:"name"`
		Dir  string `json:"dir"`
	}
	if err := readJSON(r, &in); err != nil {
		jsonError(w, 400, "bad request")
		return
	}
	spec, err := a.layoutImages(in.imgLayoutIn)
	if err != nil {
		jsonError(w, 400, err.Error())
		return
	}
	first, _ := a.files.Get(in.Items[0].ID)
	dir, err := a.destDir(first, in.Dir)
	if err != nil {
		jsonError(w, 400, err.Error())
		return
	}
	data, n, err := buildPDF(spec, func(id string, _ int) ([]byte, error) {
		it, ok := a.files.Get(id)
		if !ok {
			return nil, errors.New("넣은 사진을 찾지 못했어요")
		}
		b, err := a.files.itemBytes(it)
		if err != nil {
			return nil, err
		}
		return shrinkPhoto(b, in.Quality), nil
	})
	if err != nil {
		jsonError(w, 400, err.Error())
		return
	}
	name := pdfName(in.Name)
	if name == "" {
		name = "사진모음.pdf"
	}
	out := uniquePath(dir, name)
	tmp := filepath.Join(dir, "."+filepath.Base(out)+".part")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		jsonError(w, 500, "PDF를 저장하지 못했어요")
		return
	}
	if err := moveInto(tmp, out); err != nil {
		jsonError(w, 500, err.Error())
		return
	}
	a.finish(w, "img2pdf", out, 1, false, map[string]any{"pages": n})
}
