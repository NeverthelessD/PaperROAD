package main

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

func solidPNG(t *testing.T, path string, w, h int, c color.RGBA) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	png.Encode(&b, img)
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSlideSize(t *testing.T) {
	cases := []struct{ w, h float64 }{{595.28, 841.89}, {841.89, 595.28}, {960, 540}, {14400, 200}, {20, 30}, {5000, 5000}}
	for _, c := range cases {
		cx, cy := slideSize(c.w, c.h)
		if cx < slideMinEM || cy < slideMinEM || cx > slideMaxEM || cy > slideMaxEM {
			t.Fatalf("%v: slide %d×%d out of PowerPoint range", c, cx, cy)
		}
		// 아주 길쭉한 쪽(14400×200)만 범위 때문에 비율이 달라질 수 있어요 — 그때도 그림은 fitRect 로 비율 그대로예요
		if c.w/c.h < 50 {
			if d := math.Abs(float64(cx)/float64(cy) - c.w/c.h); d > 1e-4 {
				t.Fatalf("%v: ratio changed by %g", c, d)
			}
		}
		x, y, w, h := fitRect(cx, cy, c.w, c.h)
		if x < 0 || y < 0 || x+w > cx || y+h > cy {
			t.Fatalf("%v: picture outside slide", c)
		}
		if d := math.Abs(float64(w)/float64(h) - c.w/c.h); d > 1e-3*c.w/c.h {
			t.Fatalf("%v: picture ratio changed by %g", c, d)
		}
	}
	if cx, cy := slideSize(595.28, 841.89); cx != 7560056 || cy != 10692003 {
		t.Fatalf("A4 = %d×%d, want 7560056×10692003 (1pt = 12700 EMU)", cx, cy)
	}
}

func TestWritePPTX(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "1.png")
	b := filepath.Join(dir, "2.png")
	solidPNG(t, a, 210, 297, color.RGBA{200, 30, 30, 255})
	solidPNG(t, b, 297, 210, color.RGBA{30, 30, 200, 255})
	pages := []*pptPage{
		{P: 1, W: 595.28, H: 841.89, File: a, Ext: "png", Note: "첫 쪽 <글자> & \"노트\"\n둘째 줄\x01"},
		{P: 2, W: 841.89, H: 595.28, File: b, Ext: "png"},
	}
	out := filepath.Join(dir, "회의자료.pptx")
	if k := os.Getenv("KEEP_PPTX"); k != "" {
		defer copyPlain(out, k)
	}
	if err := writePPTX(out, pages, "회의자료"); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	got := map[string]string{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		bb, _ := io.ReadAll(rc)
		rc.Close()
		got[f.Name] = string(bb)
	}
	for _, need := range []string{"[Content_Types].xml", "_rels/.rels", "ppt/presentation.xml", "ppt/slides/slide1.xml", "ppt/slides/slide2.xml",
		"ppt/media/image1.png", "ppt/media/image2.png", "ppt/notesSlides/notesSlide1.xml", "ppt/notesMasters/notesMaster1.xml", "ppt/theme/theme2.xml"} {
		if _, ok := got[need]; !ok {
			t.Fatalf("missing %s", need)
		}
	}
	if _, ok := got["ppt/notesSlides/notesSlide2.xml"]; ok {
		t.Fatal("slide 2 has no note but got a notes slide")
	}
	if !strings.Contains(got["ppt/presentation.xml"], `<p:sldSz cx="7560056" cy="10692003"/>`) {
		t.Fatalf("slide size: %s", got["ppt/presentation.xml"])
	}
	if !strings.Contains(got["ppt/notesSlides/notesSlide1.xml"], "첫 쪽 &lt;글자&gt; &amp; &quot;노트&quot;") {
		t.Fatal("note text not escaped")
	}
	// 2쪽(가로)은 세로 슬라이드 안에 비율 그대로 가운데
	if !strings.Contains(got["ppt/slides/slide2.xml"], `<a:off x="0" y="2673235"/><a:ext cx="7560056" cy="5345532"/>`) {
		t.Fatalf("landscape page fit: %s", got["ppt/slides/slide2.xml"])
	}
	// 모든 XML 이 잘 짜였는지
	for name, body := range got {
		if strings.HasSuffix(name, ".xml") || strings.HasSuffix(name, ".rels") {
			if err := xmlWellFormed(body); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		}
	}

	// LibreOffice 가 있으면 PDF 로 다시 바꿔서, 쪽 크기가 원본(A4)과 같은지 봐요
	soffice := sofficePath()
	if soffice == "" {
		t.Log("LibreOffice 없음 — 다시 바꿔 보기는 건너뜀")
		return
	}
	outDir := filepath.Join(dir, "lo")
	cmd := exec.Command(soffice, "-env:UserInstallation=file://"+filepath.Join(dir, "prof"), "--headless", "--convert-to", "pdf", "--outdir", outDir, out)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("soffice: %v %s", err, b)
	}
	pdf := filepath.Join(outDir, "회의자료.pdf")
	n, err := pdfPageCount(pdf)
	if err != nil || n != 2 {
		t.Fatalf("round trip pages = %d, %v", n, err)
	}
	dims := pdfDims(t, pdf)
	for i, d := range dims {
		if math.Abs(d[0]-595.28) > 1 || math.Abs(d[1]-841.89) > 1 {
			t.Fatalf("page %d size %.2f×%.2f, want A4 595×842", i+1, d[0], d[1])
		}
	}
}

func TestPptxInfo(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "1.png")
	solidPNG(t, a, 160, 90, color.RGBA{0, 0, 0, 255})
	out := filepath.Join(dir, "x.pptx")
	if err := writePPTX(out, []*pptPage{{P: 1, W: 960, H: 540, File: a, Ext: "png"}, {P: 2, W: 960, H: 540, File: a, Ext: "png"}}, "x"); err != nil {
		t.Fatal(err)
	}
	n, cx, cy, err := pptxInfo(out)
	if err != nil || n != 2 || cx != 12192000 || cy != 6858000 {
		t.Fatalf("info = %d %d×%d %v (16:9 = 12192000×6858000)", n, cx, cy, err)
	}
	if k, _ := kindOf("발표.PPTX"); k != "ppt" {
		t.Fatalf("kindOf pptx = %q", k)
	}
}

func xmlWellFormed(s string) error {
	d := xml.NewDecoder(strings.NewReader(s))
	for {
		_, err := d.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func pdfDims(t *testing.T, path string) [][2]float64 {
	t.Helper()
	fh, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer fh.Close()
	conf := model.NewDefaultConfiguration()
	conf.ValidationMode = model.ValidationRelaxed
	dims, err := api.PageDims(fh, conf)
	if err != nil {
		t.Fatal(err)
	}
	out := [][2]float64{}
	for _, d := range dims {
		out = append(out, [2]float64{d.Width, d.Height})
	}
	return out
}
