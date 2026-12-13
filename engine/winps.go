package main

// Windows 판 도우미 — Windows 10/11 에 늘 들어 있는 Windows PowerShell 5.1 로 하는 일
//   · 파일 고르기 창 · 폴더 고르기 창 (맥의 NSOpenPanel 대신)
//   · HEIC → JPEG (Windows 의 'HEIF 이미지 확장'이 있으면 WIC 로 읽어요, 맥의 sips 대신)
//   · PPT → PDF (PowerPoint 를 COM 으로, 맥의 osascript 대신)
// 스크립트는 Support/ps/ 에 BOM 붙은 UTF-8 로 써 두고(한글 문구), 경로는 늘 인자로 넘겨요(따옴표 · 특수 문자 걱정 없이).
// PowerShell 창은 숨겨요(hideWindow). 결과는 UTF-8 한 줄에 하나.

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

func powershellPath() string {
	if r := os.Getenv("SystemRoot"); r != "" {
		p := filepath.Join(r, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
		if fileExists(p) {
			return p
		}
	}
	return "powershell.exe"
}

var psMu sync.Mutex

// psScript writes a script once per run into Support/ps/<name>.ps1 (UTF-8 with BOM, so Windows PowerShell 5.1 reads 한글 correctly).
func psScript(name, body string) (string, error) {
	psMu.Lock()
	defer psMu.Unlock()
	dir := filepath.Join(app.support, "ps")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	p := filepath.Join(dir, name+".ps1")
	want := append([]byte("\xEF\xBB\xBF"), []byte(strings.ReplaceAll(body, "\n", "\r\n"))...)
	if old, err := os.ReadFile(p); err == nil && bytes.Equal(old, want) {
		return p, nil
	}
	return p, os.WriteFile(p, want, 0o644)
}

// psErr: PowerShell 스크립트가 남긴 오류 (stderr 마지막 줄)
type psErr struct{ msg string }

func (e *psErr) Error() string { return e.msg }

func runPS(ctx context.Context, name, body string, args ...string) (string, error) {
	if !isWindows {
		return "", errors.New("이 컴퓨터에서는 쓸 수 없어요")
	}
	p, err := psScript(name, body)
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, powershellPath(), append([]string{"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-STA", "-File", p}, args...)...)
	hideWindow(cmd)
	var so, se bytes.Buffer
	cmd.Stdout, cmd.Stderr = &so, &se
	err = cmd.Run()
	out := strings.TrimPrefix(so.String(), "\xEF\xBB\xBF")
	if err != nil {
		msg := strings.TrimSpace(se.String())
		if msg == "" {
			msg = err.Error()
		}
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		return out, &psErr{msg: lastLine(msg)}
	}
	return out, nil
}

// 공통 머리: 오류는 멈추고 stderr 로, 결과는 UTF-8 로
const psHead = `$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = New-Object System.Text.UTF8Encoding $false
`

// 고르기 창은 보이지 않는 '맨 앞' 창을 주인으로 삼아 열어요 — 그래야 앱 창 뒤에 숨지 않아요.
const psOwner = `Add-Type -AssemblyName System.Windows.Forms
[System.Windows.Forms.Application]::EnableVisualStyles()
$owner = New-Object System.Windows.Forms.Form
$owner.TopMost = $true
$owner.ShowInTaskbar = $false
$owner.FormBorderStyle = 'None'
$owner.Opacity = 0
$owner.StartPosition = 'CenterScreen'
$owner.Size = New-Object System.Drawing.Size(1, 1)
$owner.Show()
$owner.Activate()
`

// 인자: 필터 · 여러 개(1/0)
const psPickFiles = psHead + psOwner + `try {
  $d = New-Object System.Windows.Forms.OpenFileDialog
  $d.Title = '파일을 골라 주세요'
  $d.Filter = $args[0]
  $d.Multiselect = ($args[1] -eq '1')
  $d.RestoreDirectory = $true
  if ($d.ShowDialog($owner) -eq [System.Windows.Forms.DialogResult]::OK) {
    foreach ($f in $d.FileNames) { [Console]::Out.WriteLine($f) }
  }
} finally { $owner.Close() }
`

// 인자: 처음 보여 줄 폴더(없으면 ”)
const psChooseFolder = psHead + psOwner + `try {
  $d = New-Object System.Windows.Forms.FolderBrowserDialog
  $d.Description = '저장할 폴더를 골라 주세요'
  $d.ShowNewFolderButton = $true
  if ($args.Count -gt 0 -and $args[0] -and (Test-Path -LiteralPath $args[0])) { $d.SelectedPath = $args[0] }
  if ($d.ShowDialog($owner) -eq [System.Windows.Forms.DialogResult]::OK) { [Console]::Out.WriteLine($d.SelectedPath) }
} finally { $owner.Close() }
`

// 파일 고르기 창의 종류 (한 줄: '이름|*.pdf;…|이름|…')
func winFilter(kind string) string {
	const pdf, img, ppt = "*.pdf", "*.jpg;*.jpeg;*.png;*.heic;*.heif;*.gif;*.webp;*.bmp;*.tif;*.tiff", "*.pptx;*.ppt;*.ppsx;*.pps"
	switch kind {
	case "pdf":
		return "PDF 파일|" + pdf
	case "image":
		return "사진 · 그림|" + img
	case "ppt":
		return "PowerPoint 파일|" + ppt
	}
	return "PDF · 사진 · PPT|" + pdf + ";" + img + ";" + ppt + "|PDF 파일|" + pdf + "|사진 · 그림|" + img + "|PowerPoint 파일|" + ppt
}

func winPickFiles(kind string, multiple bool) ([]string, error) {
	m := "0"
	if multiple {
		m = "1"
	}
	out, err := runPS(context.Background(), "pick-files", psPickFiles, winFilter(kind), m)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			paths = append(paths, l)
		}
	}
	return paths, nil
}

func winChooseFolder(start string) (string, error) {
	out, err := runPS(context.Background(), "choose-folder", psChooseFolder, start)
	return strings.TrimSpace(out), err
}

// HEIC → JPEG: WIC(Windows Imaging Component)로 읽어요. 'HEIF 이미지 확장'(Microsoft Store, 대부분 PC 에 이미 있음)이 있어야 해요.
// 사진의 방향(EXIF Orientation)은 픽셀에 적용해서 저장해요. 인자: 원본 · 결과
const psHEIC = psHead + `Add-Type -AssemblyName PresentationCore
Add-Type -AssemblyName WindowsBase
$src = $args[0]; $dst = $args[1]
$in = [System.IO.File]::OpenRead($src)
try {
  $dec = [System.Windows.Media.Imaging.BitmapDecoder]::Create($in, [System.Windows.Media.Imaging.BitmapCreateOptions]::PreservePixelFormat, [System.Windows.Media.Imaging.BitmapCacheOption]::OnLoad)
  $frame = $dec.Frames[0]
  $bmp = [System.Windows.Media.Imaging.BitmapSource]$frame
  $o = 1
  try { $v = $frame.Metadata.GetQuery('System.Photo.Orientation'); if ($v) { $o = [int]$v } } catch { }
  $tg = New-Object System.Windows.Media.TransformGroup
  switch ($o) {
    2 { $tg.Children.Add((New-Object System.Windows.Media.ScaleTransform(-1, 1))) }
    3 { $tg.Children.Add((New-Object System.Windows.Media.RotateTransform(180))) }
    4 { $tg.Children.Add((New-Object System.Windows.Media.ScaleTransform(1, -1))) }
    5 { $tg.Children.Add((New-Object System.Windows.Media.ScaleTransform(-1, 1))); $tg.Children.Add((New-Object System.Windows.Media.RotateTransform(270))) }
    6 { $tg.Children.Add((New-Object System.Windows.Media.RotateTransform(90))) }
    7 { $tg.Children.Add((New-Object System.Windows.Media.ScaleTransform(-1, 1))); $tg.Children.Add((New-Object System.Windows.Media.RotateTransform(90))) }
    8 { $tg.Children.Add((New-Object System.Windows.Media.RotateTransform(270))) }
  }
  if ($tg.Children.Count -gt 0) { $bmp = New-Object System.Windows.Media.Imaging.TransformedBitmap($bmp, $tg) }
  $enc = New-Object System.Windows.Media.Imaging.JpegBitmapEncoder
  $enc.QualityLevel = 92
  $enc.Frames.Add([System.Windows.Media.Imaging.BitmapFrame]::Create($bmp))
  $out = [System.IO.File]::Create($dst)
  try { $enc.Save($out) } finally { $out.Close() }
} finally { $in.Close() }
[Console]::Out.WriteLine('ok')
`

func winHEIC(src, dst string) error {
	_, err := runPS(context.Background(), "heic", psHEIC, src, dst)
	return err
}

// PPT → PDF: PowerPoint 를 COM 으로 불러 복사본을 '읽기 전용 · 창 없이' 열고 PDF 로 저장한 뒤 닫아요.
// PowerPoint 가 원래 꺼져 있었고 다른 문서가 없으면 다시 꺼요. 인자: 원본 · 결과
const psPowerPoint = psHead + `$src = $args[0]; $dst = $args[1]
$was = @(Get-Process -Name POWERPNT -ErrorAction SilentlyContinue).Count -gt 0
$pp = New-Object -ComObject PowerPoint.Application
try {
  # Open(FileName, ReadOnly=msoTrue, Untitled=msoFalse, WithWindow=msoFalse)
  $pres = $pp.Presentations.Open($src, -1, 0, 0)
  try {
    $pres.SaveAs($dst, 32)   # 32 = ppSaveAsPDF
  } finally { $pres.Close() }
} finally {
  if (-not $was) { try { if ($pp.Presentations.Count -eq 0) { $pp.Quit() } } catch { } }
  [void][System.Runtime.InteropServices.Marshal]::ReleaseComObject($pp)
}
[Console]::Out.WriteLine('ok')
`

func winPowerPoint(ctx context.Context, src, dst string) error {
	_, err := runPS(ctx, "powerpoint", psPowerPoint, src, dst)
	return err
}

// PowerPoint 가 깔려 있는지: COM 이름(PowerPoint.Application)이 등록돼 있으면 있어요
func winHasPowerPoint() bool {
	if !isWindows {
		return false
	}
	cmd := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "reg.exe"), "query", `HKCR\PowerPoint.Application\CLSID`)
	hideWindow(cmd)
	return cmd.Run() == nil
}

func winSoffice() string {
	for _, root := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramW6432")} {
		if root == "" {
			continue
		}
		if p := filepath.Join(root, "LibreOffice", "program", "soffice.exe"); fileExists(p) {
			return p
		}
	}
	return ""
}

// winOSVersion: 진단 정보용 (예: Windows 10.0.22631)
func winOSVersion() string {
	cmd := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"), "/c", "ver")
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return "windows"
	}
	return strings.TrimSpace(string(out))
}
