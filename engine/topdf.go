package main

// PPT(pptx · ppt) → PDF
//
// PPT 를 '깨짐 없이' 그리려면 PPT 를 그리는 진짜 프로그램이 있어야 해요. 그래서 이 맥에 있는 프로그램에게 맡겨요:
//   1) Microsoft PowerPoint — PPT 를 만든 프로그램이라 글꼴(맑은 고딕 등) · 줄 바꿈이 원본과 가장 같아요 (먼저)
//   2) Keynote             — PowerPoint 가 없거나 안 될 때
//   3) LibreOffice         — 둘 다 없고 LibreOffice 가 있을 때 (리눅스 시험도 이걸로 해요)
// 슬라이드 크기는 프로그램이 그대로 PDF 쪽 크기로 옮겨 줘요.
//
// Windows 판: PowerPoint 는 COM(PowerShell, winps.go)으로, LibreOffice 는 soffice.exe 로. Keynote 는 없어요.
//
// 맥 규칙: osascript 는 엔진(앱의 자식)의 자식으로만 돌고, 처음 한 번 맥이 '제어 허락'을 물어봐요
// (Info.plist 의 NSAppleEventsUsageDescription). PowerPoint · Keynote 는 샌드박스 앱이라
// 원본을 작업 폴더에 복사하고, 결과 자리에 빈 파일을 먼저 만든 뒤(그래야 그 파일을 쓸 수 있어요) alias 로 넘겨요.
// 사용자가 PowerPoint 에서 같은 파일을 열어 두었어도, 우리는 복사본을 열고 닫으니 그 창은 건드리지 않아요.
//
//   /api/topdf/apps                         → {apps:[{id,name,ok}]}
//   /api/topdf/start {ids, app, dir}        → {job}  (뒤에서 한 파일씩)
//   /api/topdf/status?job=                  → 진행 상황 · 결과
//   /api/topdf/cancel {job}

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------- pptx 정보 (슬라이드 수 · 크기)

var (
	reSldSz = regexp.MustCompile(`<p:sldSz\b[^>]*\bcx="(\d+)"[^>]*\bcy="(\d+)"`)
	reSldId = regexp.MustCompile(`<p:sldId\b`)
)

func pptxInfo(path string) (n int, cx, cy int64, err error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return 0, 0, 0, errors.New("PPT 파일을 읽지 못했어요. 파일이 손상됐거나 암호가 걸려 있을 수 있어요")
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name != "ppt/presentation.xml" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			break
		}
		b, _ := io.ReadAll(io.LimitReader(rc, 20<<20))
		rc.Close()
		n = len(reSldId.FindAll(b, -1))
		if m := reSldSz.FindSubmatch(b); m != nil {
			cx, _ = strconv.ParseInt(string(m[1]), 10, 64)
			cy, _ = strconv.ParseInt(string(m[2]), 10, 64)
		}
		return n, cx, cy, nil
	}
	return 0, 0, 0, errors.New("PPT 파일을 읽지 못했어요. 파일이 손상됐을 수 있어요")
}

// ---------------------------------------------------------------- 쓸 수 있는 프로그램

type officeApp struct {
	ID   string `json:"id"`   // powerpoint | keynote | libreoffice
	Name string `json:"name"` // 화면에 보이는 이름
	OK   bool   `json:"ok"`   // 이 맥에 있어요
	path string
}

var appOrder = []string{"powerpoint", "keynote", "libreoffice"}

var appNames = map[string]string{"powerpoint": "PowerPoint", "keynote": "Keynote", "libreoffice": "LibreOffice"}

var bundleIDs = map[string]string{"powerpoint": "com.microsoft.Powerpoint", "keynote": "com.apple.iWork.Keynote", "libreoffice": "org.libreoffice.script"}

var procNames = map[string]string{"powerpoint": "Microsoft PowerPoint", "keynote": "Keynote"}

func findApp(id string) string {
	// 시험용: PAPERROAD_TEST_OFFICE="none" | "libreoffice" | "powerpoint,keynote"
	if t := env("TEST_OFFICE"); t != "" {
		if !strings.Contains(","+t+",", ","+id+",") {
			return ""
		}
		if id == "libreoffice" {
			return sofficePath()
		}
		return "/test/" + id
	}
	if id == "libreoffice" {
		return sofficePath()
	}
	if isWindows {
		if id == "powerpoint" && winHasPowerPoint() {
			return "PowerPoint.Application"
		}
		return ""
	}
	if runtime.GOOS != "darwin" {
		return ""
	}
	home, _ := os.UserHomeDir()
	names := map[string][]string{
		"powerpoint": {"Microsoft PowerPoint.app"},
		"keynote":    {"Keynote.app", "Keynote Creator Studio.app"},
	}[id]
	for _, root := range []string{"/Applications", filepath.Join(home, "Applications"), "/Applications/Setapp"} {
		for _, n := range names {
			if p := filepath.Join(root, n); dirExists(p) {
				return p
			}
		}
	}
	// 다른 곳에 깔려 있으면 Spotlight 로 찾아요 (3초까지만)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/usr/bin/mdfind", "kMDItemCFBundleIdentifier == '"+bundleIDs[id]+"'").Output()
	if err == nil {
		for _, l := range strings.Split(string(out), "\n") {
			if l = strings.TrimSpace(l); strings.HasSuffix(l, ".app") && dirExists(l) {
				return l
			}
		}
	}
	return ""
}

func sofficePath() string {
	if isWindows {
		return winSoffice()
	}
	for _, p := range []string{"/Applications/LibreOffice.app/Contents/MacOS/soffice", "/usr/bin/soffice", "/usr/local/bin/soffice", "/opt/homebrew/bin/soffice"} {
		if fileExists(p) {
			return p
		}
	}
	return ""
}

var (
	appsMu    sync.Mutex
	appsCache []officeApp
	appsAt    time.Time
)

func officeApps(fresh bool) []officeApp {
	appsMu.Lock()
	defer appsMu.Unlock()
	if !fresh && appsCache != nil && time.Since(appsAt) < 30*time.Second {
		return appsCache
	}
	out := []officeApp{}
	for _, id := range appOrder {
		if id == "keynote" && uiOS() == "windows" {
			continue // Keynote 는 맥에만 있어요
		}
		p := findApp(id)
		if id == "libreoffice" && p == "" {
			continue // LibreOffice 는 있을 때만 보여 줘요
		}
		out = append(out, officeApp{ID: id, Name: appNames[id], OK: p != "", path: p})
	}
	appsCache, appsAt = out, time.Now()
	return out
}

func (a *App) handleOfficeApps(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{"apps": officeApps(r.URL.Query().Get("fresh") == "1")})
}

// ---------------------------------------------------------------- 작업

type pdfResult struct {
	ID     string `json:"id"`
	Name   string `json:"name"`             // 원본 이름
	OK     bool   `json:"ok"`               //
	Out    string `json:"out,omitempty"`    // 결과 파일 이름
	Path   string `json:"path,omitempty"`   // 결과 경로 (Finder 에서 보기)
	Dir    string `json:"dir,omitempty"`    // 결과 폴더 이름
	Pages  int    `json:"pages,omitempty"`  //
	App    string `json:"app,omitempty"`    // 바꾼 프로그램
	Error  string `json:"error,omitempty"`  //
	Hint   string `json:"hint,omitempty"`   // 사용자가 할 일 (권한 등)
	Status string `json:"status,omitempty"` // wait | working | done | error
}

type pdfJob struct {
	ID      string      `json:"job"`
	State   string      `json:"state"` // running | done | canceled
	Index   int         `json:"index"` // 지금 바꾸는 파일 (0부터)
	Total   int         `json:"total"`
	App     string      `json:"app"` // 지금 쓰는 프로그램 이름
	Results []pdfResult `json:"results"`
	cancel  context.CancelFunc
	ended   time.Time
}

type ToPDF struct {
	mu   sync.Mutex
	jobs map[string]*pdfJob
}

func NewToPDF() *ToPDF { return &ToPDF{jobs: map[string]*pdfJob{}} }

func (t *ToPDF) snapshot(id string) (pdfJob, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	j, ok := t.jobs[id]
	if !ok {
		return pdfJob{}, false
	}
	c := *j
	c.Results = append([]pdfResult(nil), j.Results...)
	return c, true
}

func (t *ToPDF) update(id string, f func(j *pdfJob)) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if j, ok := t.jobs[id]; ok {
		f(j)
	}
}

func (a *App) handleToPDFStart(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDs []string `json:"ids"`
		App string   `json:"app"`
		Dir string   `json:"dir"`
	}
	if err := readJSON(r, &in); err != nil || len(in.IDs) == 0 {
		jsonError(w, 400, "PDF로 바꿀 PPT 파일을 넣어 주세요")
		return
	}
	items, err := a.files.itemsByIDs(in.IDs)
	if err != nil {
		jsonError(w, 400, err.Error())
		return
	}
	for _, it := range items {
		if it.Kind != "ppt" {
			jsonError(w, 400, it.Name+" 은(는) PPT 파일이 아니에요")
			return
		}
	}
	order := appTryOrder(in.App)
	if len(order) == 0 {
		jsonError(w, 400, "PPT를 PDF로 바꿀 프로그램이 이 맥에 없어요")
		return
	}
	// 저장할 곳은 시작할 때 정해요 (잘못되면 바로 알려 줘요)
	dirs := make([]string, len(items))
	for i, it := range items {
		d, err := a.destDir(it, in.Dir)
		if err != nil {
			jsonError(w, 400, err.Error())
			return
		}
		dirs[i] = d
	}
	a.topdf.mu.Lock()
	for k, j := range a.topdf.jobs {
		if j.State == "running" {
			a.topdf.mu.Unlock()
			jsonError(w, 409, "지금 다른 PPT를 바꾸는 중이에요. 끝난 뒤에 다시 해 주세요")
			return
		}
		if time.Since(j.ended) > time.Hour {
			delete(a.topdf.jobs, k)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	job := &pdfJob{ID: randID(8), State: "running", Total: len(items), cancel: cancel}
	for _, it := range items {
		job.Results = append(job.Results, pdfResult{ID: it.ID, Name: it.Name, Status: "wait"})
	}
	a.topdf.jobs[job.ID] = job
	a.topdf.mu.Unlock()
	go a.runToPDF(ctx, job.ID, items, dirs, order)
	writeJSON(w, map[string]any{"ok": true, "job": job.ID})
}

// appTryOrder: 고른 프로그램을 먼저, 안 되면 이 맥에 있는 다른 프로그램을 차례로 써요.
func appTryOrder(pref string) []officeApp {
	apps := officeApps(false)
	out := []officeApp{}
	for _, ap := range apps {
		if ap.ID == pref && ap.OK {
			out = append(out, ap)
		}
	}
	for _, ap := range apps {
		if ap.ID != pref && ap.OK {
			out = append(out, ap)
		}
	}
	return out
}

func (a *App) runToPDF(ctx context.Context, jobID string, items []*Item, dirs []string, order []officeApp) {
	defer recoverLog("topdf")
	wasRunning := map[string]bool{}
	for _, ap := range order {
		wasRunning[ap.ID] = appRunning(ap.ID)
	}
	used := map[string]bool{}
	for i, it := range items {
		if ctx.Err() != nil {
			break
		}
		a.topdf.update(jobID, func(j *pdfJob) { j.Index = i; j.Results[i].Status = "working" })
		res := pdfResult{ID: it.ID, Name: it.Name}
		var lastErr error
		hint := ""
		for _, ap := range order {
			if ctx.Err() != nil {
				break
			}
			a.topdf.update(jobID, func(j *pdfJob) { j.App = ap.Name })
			used[ap.ID] = true
			start := time.Now()
			out, pages, err := convertOne(ctx, ap, it, dirs[i])
			if err == nil {
				log.Printf("topdf: %s → %s (%s, %d쪽, %s)", it.Name, filepath.Base(out), ap.Name, pages, time.Since(start).Round(time.Millisecond))
				name := composeHangul(filepath.Base(out))
				res = pdfResult{ID: it.ID, Name: it.Name, OK: true, Out: name, Path: out, Dir: composeHangul(filepath.Base(filepath.Dir(out))), Pages: pages, App: ap.Name, Status: "done"}
				a.outs.add(Recent{Path: out, Name: name, Task: "topdf", Count: 1})
				lastErr = nil
				break
			}
			log.Printf("topdf: %s with %s failed: %v", it.Name, ap.Name, err)
			lastErr = err
			if h := permissionHint(ap, err); h != "" && hint == "" {
				hint = h
			}
		}
		if lastErr != nil || !res.OK {
			msg := "PDF로 바꾸지 못했어요"
			if lastErr != nil {
				msg = friendlyConvertErr(lastErr)
			}
			if ctx.Err() != nil {
				msg = "멈췄어요"
			}
			res = pdfResult{ID: it.ID, Name: it.Name, Error: msg, Hint: hint, Status: "error"}
		}
		a.topdf.update(jobID, func(j *pdfJob) { j.Results[i] = res })
	}
	// 우리가 켠 프로그램은, 열린 문서가 없으면 다시 꺼 둬요
	for id := range used {
		if !wasRunning[id] {
			quitIfIdle(id)
		}
	}
	a.topdf.update(jobID, func(j *pdfJob) {
		if ctx.Err() != nil {
			j.State = "canceled"
			for k := range j.Results {
				if j.Results[k].Status == "wait" || j.Results[k].Status == "working" {
					j.Results[k].Status, j.Results[k].Error = "error", "멈췄어요"
				}
			}
		} else {
			j.State = "done"
		}
		j.ended = time.Now()
		j.cancel = nil
	})
}

func (a *App) handleToPDFStatus(w http.ResponseWriter, r *http.Request) {
	j, ok := a.topdf.snapshot(r.URL.Query().Get("job"))
	if !ok {
		jsonError(w, 404, "바꾸는 작업을 찾지 못했어요")
		return
	}
	writeJSON(w, j)
}

func (a *App) handleToPDFCancel(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Job string `json:"job"`
	}
	readJSON(r, &in)
	a.topdf.update(in.Job, func(j *pdfJob) {
		if j.cancel != nil {
			j.cancel()
		}
	})
	writeJSON(w, map[string]any{"ok": true})
}

// ---------------------------------------------------------------- 한 파일 바꾸기

var errNotPDF = errors.New("만들어진 파일이 PDF가 아니에요")

func convertOne(ctx context.Context, ap officeApp, it *Item, dir string) (string, int, error) {
	if !fileExists(it.path) {
		return "", 0, fmt.Errorf("%s 파일이 없어졌어요. 옮기거나 지웠는지 확인해 주세요", it.Name)
	}
	// PowerPoint 는 샌드박스 앱이라 처음 한 번 '파일 접근 허용'을 물어볼 수 있어요. 늘 같은 폴더(Support/topdf)를 쓰면
	// 한 번 허용한 것이 계속 남아요. 그 폴더 안의 파일은 바꿀 때마다 지워요 (폴더는 남겨요).
	box := filepath.Join(app.support, "topdf")
	if err := os.MkdirAll(box, 0o755); err != nil {
		return "", 0, errors.New("작업 폴더를 만들지 못했어요")
	}
	work := filepath.Join(app.files.workDir(), "topdf-"+randID(6)) // LibreOffice 설정 등
	os.MkdirAll(work, 0o755)
	defer os.RemoveAll(work)
	// 원본 이름에 표시(~pr…)를 붙인 복사본을 열어요 — 사용자가 PowerPoint 에서 같은 이름의 파일을 열어 두었어도 헷갈리지 않게
	tag := "~pr" + randID(3)
	stem := safeName(it.Base) + " " + tag
	src := filepath.Join(box, stem+"."+it.Ext)
	tmpOut := filepath.Join(box, stem+".pdf")
	defer os.Remove(src)
	defer os.Remove(tmpOut)
	if err := copyPlain(it.path, src); err != nil {
		return "", 0, errors.New("PPT 파일을 읽지 못했어요")
	}

	cctx, cancel := context.WithTimeout(ctx, 20*time.Minute)
	defer cancel()
	var err error
	switch ap.ID {
	case "powerpoint":
		if isWindows {
			err = winPowerPoint(cctx, src, tmpOut)
		} else {
			err = runScript(cctx, scriptPowerPoint, src, tmpOut, tag)
		}
	case "keynote":
		err = runScript(cctx, scriptKeynote, src, tmpOut, tag)
	case "libreoffice":
		err = runSoffice(cctx, ap.path, src, box, work) // '복사본 이름.pdf' = tmpOut
	default:
		err = errors.New("알 수 없는 프로그램이에요")
	}
	if ctx.Err() != nil {
		return "", 0, ctx.Err()
	}
	if err != nil {
		return "", 0, err
	}
	b := make([]byte, 5)
	fh, err := os.Open(tmpOut)
	if err != nil {
		return "", 0, errors.New("PDF가 만들어지지 않았어요")
	}
	_, rerr := io.ReadFull(fh, b)
	fh.Close()
	if rerr != nil || !bytes.HasPrefix(b, []byte("%PDF")) {
		return "", 0, errNotPDF
	}
	pages, err := pdfPageCount(tmpOut)
	if err != nil {
		return "", 0, errNotPDF
	}
	final := uniquePath(dir, it.Base+".pdf")
	if err := moveInto(tmpOut, final); err != nil {
		return "", 0, err
	}
	return final, pages, nil
}

func runScript(ctx context.Context, script, src, dst, tag string) error {
	if runtime.GOOS != "darwin" {
		return errors.New("이 컴퓨터에서는 쓸 수 없어요")
	}
	cmd := exec.CommandContext(ctx, "/usr/bin/osascript", "-e", script, src, dst, tag)
	cmd.WaitDelay = 3 * time.Second
	var se bytes.Buffer
	cmd.Stderr = &se
	out, err := cmd.Output()
	if err != nil {
		s := strings.TrimSpace(se.String())
		if s == "" {
			s = err.Error()
		}
		return &scriptErr{msg: s, out: strings.TrimSpace(string(out))}
	}
	return nil
}

type scriptErr struct{ msg, out string }

func (e *scriptErr) Error() string { return e.msg }

func (e *scriptErr) code() int {
	m := regexp.MustCompile(`\((-?\d+)\)\s*$`).FindStringSubmatch(e.msg)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

func friendlyConvertErr(err error) string {
	var se *scriptErr
	if errors.As(err, &se) {
		switch se.code() {
		case -1743:
			return "맥이 PaperROAD의 프로그램 제어를 막았어요"
		case -1712:
			return "시간이 너무 오래 걸려서 멈췄어요"
		case -600, -609, -10810, -10814:
			return "프로그램을 열지 못했어요"
		case -128:
			return "프로그램에서 취소했어요"
		}
		return "PDF로 바꾸지 못했어요. 파일을 프로그램에서 직접 열어 확인해 주세요"
	}
	var pe *psErr
	if errors.As(err, &pe) {
		return "PDF로 바꾸지 못했어요. 파일을 프로그램에서 직접 열어 확인해 주세요"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "시간이 너무 오래 걸려서 멈췄어요"
	}
	if errors.Is(err, errNotPDF) {
		return "PDF가 제대로 만들어지지 않았어요"
	}
	return err.Error()
}

func permissionHint(ap officeApp, err error) string {
	var se *scriptErr
	if errors.As(err, &se) && se.code() == -1743 {
		return "시스템 설정 › 개인정보 보호 및 보안 › 자동화에서 PaperROAD 아래 " + ap.Name + "을(를) 켜 주세요"
	}
	return ""
}

func appRunning(id string) bool {
	n := procNames[id]
	if n == "" || runtime.GOOS != "darwin" {
		return false
	}
	return exec.Command("/usr/bin/pgrep", "-x", n).Run() == nil
}

func quitIfIdle(id string) {
	if runtime.GOOS != "darwin" || env("TEST_OFFICE") != "" {
		return
	}
	var s string
	switch id {
	case "powerpoint":
		s = `tell application id "com.microsoft.Powerpoint" to if (count of presentations) is 0 then quit`
	case "keynote":
		s = `tell application id "com.apple.iWork.Keynote" to if (count of documents) is 0 then quit`
	default:
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "/usr/bin/osascript", "-e", s).CombinedOutput(); err != nil {
		log.Printf("quit %s: %v %s", id, err, out)
	}
}

// PowerPoint: 복사본을 열고 → PDF 로 저장 → 닫기. 결과 자리에 빈 파일을 먼저 만들어 alias 로 넘겨요(샌드박스).
const scriptPowerPoint = `on run argv
	set srcPath to item 1 of argv
	set dstPath to item 2 of argv
	set tag to item 3 of argv
	do shell script "touch " & quoted form of dstPath
	set srcRef to (POSIX file srcPath) as alias
	set dstRef to (POSIX file dstPath) as alias
	tell application id "com.microsoft.Powerpoint"
		with timeout of 1200 seconds
			launch
			open srcRef
			set thePres to missing value
			repeat 80 times
				try
					repeat with p in presentations
						if (name of p) contains tag then
							set thePres to contents of p
							exit repeat
						end if
					end repeat
				end try
				if thePres is not missing value then exit repeat
				delay 0.25
			end repeat
			if thePres is missing value then error "PowerPoint에서 연 파일을 찾지 못했어요" number -2700
			try
				save thePres in dstRef as save as PDF
			on error
				save thePres in dstPath as save as PDF
			end try
			close thePres saving no
		end timeout
	end tell
	return "ok"
end run`

// Keynote: 복사본을 열고(.pptx 를 가져옴) → PDF 로 내보내기 → 닫기.
const scriptKeynote = `on run argv
	set srcPath to item 1 of argv
	set dstPath to item 2 of argv
	set tag to item 3 of argv
	do shell script "touch " & quoted form of dstPath
	set srcRef to (POSIX file srcPath) as alias
	set dstRef to (POSIX file dstPath) as alias
	tell application id "com.apple.iWork.Keynote"
		with timeout of 1200 seconds
			launch
			set theDoc to open srcRef
			export theDoc to dstRef as PDF with properties {PDF image quality:Best, skipped slides:false, all stages:false}
			close theDoc saving no
		end timeout
	end tell
	return "ok"
end run`

func runSoffice(ctx context.Context, bin, src, outDir, work string) error {
	profile := "file://" + filepath.ToSlash(filepath.Join(work, "lo-profile"))
	if isWindows { // file:///C:/Users/…
		profile = "file:///" + filepath.ToSlash(filepath.Join(work, "lo-profile"))
	}
	cmd := exec.CommandContext(ctx, bin, "-env:UserInstallation="+profile, "--headless", "--norestore", "--convert-to", "pdf", "--outdir", outDir, src)
	cmd.WaitDelay = 3 * time.Second
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("LibreOffice: %v %s", err, lastLine(string(out)))
	}
	// LibreOffice 는 '원본 이름.pdf' 로 만들어요
	want := filepath.Join(outDir, strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))+".pdf")
	if !fileExists(want) {
		return errors.New("PDF가 만들어지지 않았어요")
	}
	return nil
}
