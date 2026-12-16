package main

// 맥에서 새로 만드는 파일 · 폴더 이름의 한글 모양 (v1.4.3, 2026-12-16)
//
// 한글은 컴퓨터에 두 가지 모양으로 적을 수 있어요: 모아 쓴 '쪽'(NFC)과 풀어 쓴 'ㅉㅗㄱ'(NFD, 화면에서는 똑같이 보여요).
// 맥(Finder)은 파일을 찾을 때 늘 풀어 쓴 모양으로 찾아요. 맥 디스크(APFS)는 둘을 같게 봐 줘서 문제가 없지만,
// 회사 · 교회의 공유 폴더(NAS, SMB)는 글자를 그대로 비교해서 모아 쓴 이름의 파일을 Finder 가 못 찾아요(오류 -43),
// 엔진도 방금 만든 폴더를 가끔 못 찾았어요("no such file or directory" → 그림이 다운로드 폴더로 나뉨, 사용자 신고 2026-12-16).
// 그래서 맥에서는 우리가 만드는 이름을 Finder 와 같은 모양(애플식 NFD)으로 바꿔서 만들어요. Windows · 리눅스는 그대로.
// 애플식: 한자 호환 글자 등(U+2000–U+2FFF, U+F900–U+FAFF, U+2F800–U+2FAFF)은 풀지 않아요.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"golang.org/x/text/unicode/norm"
)

func fsName(name string) string {
	if runtime.GOOS != "darwin" && env("FAKE_FSNAME") != "darwin" {
		return name
	}
	return appleNFD(name)
}

func appleNFD(s string) string {
	var b strings.Builder
	start := 0
	for i, r := range s {
		if (r >= 0x2000 && r <= 0x2FFF) || (r >= 0xF900 && r <= 0xFAFF) || (r >= 0x2F800 && r <= 0x2FAFF) {
			b.WriteString(norm.NFD.String(s[start:i]))
			b.WriteRune(r)
			start = i + len(string(r))
		}
	}
	b.WriteString(norm.NFD.String(s[start:]))
	return b.String()
}

// repairAbandonedImageFolders (맥, 한 번만): 1.4.2 이전에 공유 폴더에 그림을 저장하다 다운로드 폴더로 옮겨 간 작업은
// 공유 폴더에 모아 쓴 이름의 "<이름> JPG" 폴더와 그림 몇 장을 남겼어요. Finder 가 이것들을 못 찾아서(오류 -43)
// 옮기지도 지우지도 못해요. 기록(launcher.log)에 남은 그 폴더들만 골라 Finder 가 찾을 수 있는 이름으로 바꿔 줘요.
// 우리가 만든 이름(폴더 "… JPG"/"… PNG", 그림 "…_3쪽.jpg")만 건드리고, 지우는 것은 빈 폴더뿐이에요.
// 공유 폴더가 연결돼 있지 않으면 다음에 켤 때 다시 해 봐요.
func (a *App) repairAbandonedImageFolders() {
	if runtime.GOOS != "darwin" && env("FAKE_FSNAME") != "darwin" {
		return
	}
	defer recoverLog("repairAbandonedImageFolders")
	mark := filepath.Join(a.support, "repaired-names-1")
	if fileExists(mark) {
		return
	}
	logb, _ := os.ReadFile(filepath.Join(a.support, "launcher.log"))
	const key = "그림 저장 위치를 다운로드 폴더로 바꿈 · "
	folderRe := regexp.MustCompile(` (JPG|PNG)( \(\d+\))?$`)
	fileRe := regexp.MustCompile(`_\d+쪽( \(\d+\))?\.(jpg|png)$`)
	seen, waiting := map[string]bool{}, false
	for _, line := range strings.Split(string(logb), "\n") {
		i := strings.Index(line, key)
		if i < 0 {
			continue
		}
		old, _, ok := strings.Cut(line[i+len(key):], " → ")
		if !ok || seen[old] || !folderRe.MatchString(composeHangul(filepath.Base(old))) {
			continue
		}
		seen[old] = true
		parent := filepath.Dir(old)
		ents, err := os.ReadDir(parent)
		if err != nil {
			if !dirExists(parent) {
				waiting = true // 공유 폴더가 지금 연결돼 있지 않아요
			}
			continue
		}
		for _, e := range ents { // 공유 폴더가 가진 그대로의 이름으로 찾아요
			if !e.IsDir() || composeHangul(e.Name()) != composeHangul(filepath.Base(old)) || e.Name() == fsName(e.Name()) {
				continue
			}
			dir := filepath.Join(parent, e.Name())
			files, _ := os.ReadDir(dir)
			fixed := 0
			for _, f := range files {
				n := f.Name()
				if f.IsDir() || n == fsName(n) || !fileRe.MatchString(composeHangul(n)) {
					continue
				}
				if to := filepath.Join(dir, fsName(n)); !otherExists(filepath.Join(dir, n), to) && os.Rename(filepath.Join(dir, n), to) == nil {
					fixed++
				}
			}
			if left, _ := os.ReadDir(dir); len(left) == 0 {
				os.Remove(dir)
				diag.line(fmt.Sprintf("이름 고치기 · 빈 폴더 지움 · %s", dir))
				continue
			}
			to := filepath.Join(parent, fsName(e.Name()))
			err := errors.New("같은 이름이 이미 있음")
			if !otherExists(dir, to) {
				err = os.Rename(dir, to)
			}
			diag.line(fmt.Sprintf("이름 고치기 · %s · 그림 %d장 · 폴더 %v", dir, fixed, err))
		}
	}
	if !waiting {
		os.WriteFile(mark, []byte(time.Now().Format(time.RFC3339)), 0o644)
	}
}

// otherExists: to 자리에 from 과 '다른' 파일이 있는지. 맥 디스크(APFS)는 모아 쓴 · 풀어 쓴 이름을 같은 파일로 보니
// 그때는 이름 모양만 바꾸면 돼요(대소문자만 바꾸는 것처럼).
func otherExists(from, to string) bool {
	st2, err := os.Stat(to)
	if err != nil {
		return false
	}
	st1, err := os.Stat(from)
	return err != nil || !os.SameFile(st1, st2)
}
