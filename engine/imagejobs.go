package main

// PDF → 그림(JPG · PNG) 저장
//
// PDF 페이지를 그림으로 그리는 일은 화면(pdf.js)이 해요. 엔진은 받은 그림을 저장만 해요.
//   1) /api/images/begin {id, ext, count, task, dir} → 저장할 곳을 정하고 작업 번호를 줘요
//      (여러 장이면 "<이름> JPG" 폴더를 새로 만들고, 한 장이면 그 폴더에 바로)
//   2) /api/images/put?job=..&p=3  (본문 = 그림 파일)  → "<이름>_3쪽.jpg"
//   3) /api/images/end {job} → 최근 작업에 남기고 결과를 알려 줘요

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type imageJob struct {
	item   *Item
	ext    string
	task   string
	dir    string // 그림을 넣을 폴더
	folder bool   // 새로 만든 폴더인지
	moved  bool   // 처음 고른 곳에 저장하지 못해 다운로드 폴더로 옮겼는지
	oldDir string // 옮기기 전 폴더
	// leftover: 다운로드 폴더로 복사했지만 원래 자리에서 지우지 못한 그림 (끝날 때 한 번 더 지워 봐요)
	leftover []string
	written  []string
	created  time.Time
	mu       sync.Mutex
}

type ImageJobs struct {
	mu   sync.Mutex
	jobs map[string]*imageJob
}

func NewImageJobs() *ImageJobs { return &ImageJobs{jobs: map[string]*imageJob{}} }

func (j *ImageJobs) get(id string) (*imageJob, bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	job, ok := j.jobs[id]
	return job, ok
}

func (a *App) handleImagesBegin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID    string `json:"id"`
		Ext   string `json:"ext"`
		Count int    `json:"count"`
		Task  string `json:"task"`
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
	ext := strings.ToLower(in.Ext)
	if ext != "jpg" && ext != "png" {
		ext = "jpg"
	}
	if in.Count < 1 {
		jsonError(w, 400, "바꿀 페이지를 골라 주세요")
		return
	}
	task := "toimg"
	if in.Task == "jpg" {
		task = "jpg"
	}
	dir, err := a.destDir(it, in.Dir)
	if err != nil {
		jsonError(w, 400, err.Error())
		return
	}
	job := &imageJob{item: it, ext: ext, task: task, dir: dir, created: time.Now()}
	if in.Count > 1 {
		folder, err := uniqueDir(dir, it.Base+" "+strings.ToUpper(ext))
		if err != nil {
			jsonError(w, 500, err.Error())
			return
		}
		job.dir, job.folder = folder, true
	}
	id := randID(8)
	a.images.mu.Lock()
	for k, old := range a.images.jobs { // 오래된 작업 정리
		if time.Since(old.created) > 6*time.Hour {
			delete(a.images.jobs, k)
		}
	}
	a.images.jobs[id] = job
	a.images.mu.Unlock()
	writeJSON(w, map[string]any{"ok": true, "job": id})
}

// 파일 쓰기 · 지우기 (시험에서 실패를 흉내 내려고 바꿔 끼울 수 있게)
var (
	imgWriteFile = os.WriteFile
	imgRemove    = os.Remove
	imgRename    = os.Rename
	imgRetryWait = []time.Duration{300 * time.Millisecond, time.Second, 2 * time.Second}
)

// writeRetry: 한 번 실패해도 바로 포기하지 않고 잠깐 기다렸다가 다시 써요.
// iCloud · Google Drive · NAS 처럼 동기화되는 폴더는 새 파일을 올리는 동안 잠깐 쓰기를 막을 때가 있어요.
func writeRetry(dir, name string, b []byte) (string, error) {
	var err error
	for i := 0; ; i++ {
		out := uniquePath(dir, name)
		if err = imgWriteFile(out, b, 0o644); err == nil {
			return out, nil
		}
		imgRemove(out)
		if i >= len(imgRetryWait) {
			return out, err
		}
		diag.line(fmt.Sprintf("그림 쓰기 다시 해 봄 (%d) · %s · %v", i+1, out, err))
		time.Sleep(imgRetryWait[i])
	}
}

func (a *App) handleImagesPut(w http.ResponseWriter, r *http.Request) {
	job, ok := a.images.get(r.URL.Query().Get("job"))
	if !ok {
		jsonError(w, 400, "저장 작업을 찾지 못했어요. 다시 시도해 주세요")
		return
	}
	p, err := strconv.Atoi(r.URL.Query().Get("p"))
	if err != nil || p < 1 || p > job.item.Pages {
		jsonError(w, 400, "페이지 번호가 잘못됐어요")
		return
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 200<<20))
	r.Body.Close()
	if err != nil || len(b) < 8 {
		jsonError(w, 400, "그림을 받지 못했어요")
		return
	}
	isJPEG := b[0] == 0xFF && b[1] == 0xD8
	isPNG := bytes.HasPrefix(b, []byte("\x89PNG"))
	if (job.ext == "jpg" && !isJPEG) || (job.ext == "png" && !isPNG) {
		jsonError(w, 400, "그림 형식이 맞지 않아요")
		return
	}
	job.mu.Lock() // 한 작업의 그림은 하나씩 (폴더를 옮기는 중에 끼어들지 않게)
	defer job.mu.Unlock()
	name := fmt.Sprintf("%s_%d쪽.%s", job.item.Base, p, job.ext)
	out, err := writeRetry(job.dir, name, b)
	if err != nil {
		msg := saveErr("그림", out, err)
		// 고른 곳(원본 옆 등)에 계속 쓸 수 없으면, 이미 저장한 그림까지 모두 다운로드 폴더로 옮기고 거기에 이어서 써요
		if !a.moveImageJob(job) {
			jsonError(w, 500, msg)
			return
		}
		if out, err = writeRetry(job.dir, name, b); err != nil {
			jsonError(w, 500, saveErr("그림(다운로드 폴더)", out, err))
			return
		}
	}
	a.images.mu.Lock()
	job.written = append(job.written, out)
	a.images.mu.Unlock()
	writeJSON(w, map[string]any{"ok": true})
}

// moveImageJob: 저장 중인 작업을 다운로드 폴더로 옮겨요(이미 저장한 그림도 함께). 옮겼으면 true.
// 그림은 늘 한 폴더에 모두 있게 해요: 먼저 새 곳에 모두 옮기거나 복사하고, 그다음 원래 것을 지워요.
// 원래 것을 못 지우면(동기화 폴더가 잠깐 막을 때) 기억해 두었다가 끝날 때 한 번 더 지워 봐요.
func (a *App) moveImageJob(job *imageJob) bool {
	d := filepath.Clean(downloadsDir())
	parent := filepath.Clean(job.dir)
	if job.folder {
		parent = filepath.Clean(filepath.Dir(job.dir))
	}
	if job.moved || parent == d { // 이미 다운로드 폴더예요
		return false
	}
	os.MkdirAll(d, 0o755)
	if !writable(d) {
		return false
	}
	newDir := d
	if job.folder {
		nd, err := uniqueDir(d, job.item.Base+" "+strings.ToUpper(job.ext))
		if err != nil {
			return false
		}
		newDir = nd
	}
	a.images.mu.Lock()
	written := append([]string(nil), job.written...)
	a.images.mu.Unlock()
	var moved, copied []string // copied: 새 곳에 복사만 하고 원래 것은 아직 남아 있는 것
	for _, old := range written {
		if !fileExists(old) { // 없어진 것은 건너뛰어요
			continue
		}
		nw := uniquePath(newDir, filepath.Base(old))
		if err := imgRename(old, nw); err == nil {
			moved = append(moved, nw)
			continue
		}
		if err := copyPlain(old, nw); err != nil {
			diag.line(fmt.Sprintf("저장 실패 · 옮기기 · %s · %v", old, err))
			os.Remove(nw)
			for _, m := range moved { // 되돌려 놓기 (복사한 것은 새 곳 것만 지우면 돼요)
				os.Rename(m, filepath.Join(job.dir, filepath.Base(m)))
			}
			for _, c := range copied {
				os.Remove(filepath.Join(newDir, filepath.Base(c)))
			}
			if job.folder {
				os.Remove(newDir)
			}
			return false
		}
		moved = append(moved, nw)
		copied = append(copied, old)
	}
	for _, old := range copied {
		if err := imgRemove(old); err != nil && fileExists(old) {
			job.leftover = append(job.leftover, old)
		}
	}
	oldDir := job.dir
	if job.folder {
		os.Remove(oldDir)
	}
	diag.line(fmt.Sprintf("그림 저장 위치를 다운로드 폴더로 바꿈 · %s → %s (원래 자리에 남은 것 %d)", oldDir, newDir, len(job.leftover)))
	a.images.mu.Lock()
	job.dir, job.written, job.moved, job.oldDir = newDir, moved, true, oldDir
	a.images.mu.Unlock()
	return true
}

func (a *App) handleImagesEnd(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Job    string `json:"job"`
		Cancel bool   `json:"cancel"`
	}
	readJSON(r, &in)
	job, ok := a.images.get(in.Job)
	if !ok {
		jsonError(w, 400, "저장 작업을 찾지 못했어요")
		return
	}
	a.images.mu.Lock()
	delete(a.images.jobs, in.Job)
	written := append([]string(nil), job.written...)
	a.images.mu.Unlock()
	if in.Cancel {
		for _, p := range written {
			os.Remove(p)
		}
		if job.folder {
			os.Remove(job.dir)
		}
		writeJSON(w, map[string]any{"ok": true, "canceled": true})
		return
	}
	if len(written) == 0 {
		if job.folder {
			os.Remove(job.dir)
		}
		jsonError(w, 400, errors.New("저장한 그림이 없어요").Error())
		return
	}
	path := written[0]
	if job.folder {
		path = job.dir
	}
	var extra map[string]any
	if job.moved {
		left := 0
		for _, p := range job.leftover { // 그사이 동기화가 끝났으면 이제 지워져요
			if imgRemove(p) != nil && fileExists(p) {
				left++
			}
		}
		if job.folder && job.oldDir != "" {
			os.Remove(job.oldDir)
		}
		if left > 0 {
			diag.line(fmt.Sprintf("원래 자리에 그림 %d장이 남음 · %s", left, job.oldDir))
		}
		extra = map[string]any{"moved": true, "left": left, "leftDir": composeHangul(filepath.Base(job.oldDir))}
	}
	a.finish(w, job.task, path, len(written), job.folder, extra)
}

var _ = filepath.Join
