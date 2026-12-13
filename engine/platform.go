package main

// 맥 · Windows 차이 (Windows 판 v1.4.1-win~, 2026-12-13)
//   isWindows : 실제로 Windows 에서 도는지 (실행기 · 업데이트 · 탐색기 · PowerShell)
//   uiOS      : 화면 문구를 어느 OS 에 맞출지 (리눅스에서 Windows 화면을 시험할 때 PAPERROAD_FAKE_OS=windows)

import "runtime"

var isWindows = runtime.GOOS == "windows"

func uiOS() string {
	if f := env("FAKE_OS"); f != "" {
		return f
	}
	return runtime.GOOS
}
