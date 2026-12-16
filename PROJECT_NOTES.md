> **이 파일을 읽은 Claude는 작업이 끝날 때마다 이 파일을 업데이트할 것.**
> (구조가 바뀌면 「구조」, 새로 정한 것은 「결정 사항」, 한 일·남은 일은 「진행 사항」에 적고 커밋·푸시까지 할 것)

# PaperROAD — 프로젝트 노트

PDF 페이지 정리 · 변환 앱. macOS (Apple Silicon) + Windows 10/11 (2026-12-13~). made by. Nevertheless_D
사용자는 개발자가 아니에요. 한국어로 쉽게 설명하고, 터미널 사용을 요구하지 말 것. 결과물은 더블클릭으로 쓸 수 있게.

---

## 진행 사항

작업이 중간에 끊기면 아래 체크리스트에서 **처음으로 체크 안 된 항목부터** 이어서 하면 돼요. 각 단계가 끝날 때마다 커밋 · 푸시.

- [x] 0. 사용자와 기능 정하기 (페이지 정리 앱: 합치기 · 순서, 분할 · 추출, 회전 · 삭제, 압축 · 이미지 변환 / 이름 PaperROAD / 작업 고르고 시작)
- [x] 1. 디자인 시안 (Design 캔버스 'PaperROAD 디자인 시안') → 수정 4번 → 2026-11-08 사용자 "확정"
- [x] 2. 저장소 뼈대 (이 파일, CLAUDE.md, VERSION, .gitignore, README)
- [x] 3. 엔진: 파일 넣기 · 합치기/순서/회전/삭제 · 분할 · 압축 · 그림 저장 · 이미지→PDF · 저장 위치 · 최근 작업 · 업데이트 · 지킴이 · 진단 (go test 통과)
- [x] 4. 화면: 시안 8개 화면 그대로 (라이트/다크), pdf.js 썸네일, 끌어서 순서, 단축키, 설정 창
- [x] 5. 맥 앱 껍데기(Swift): Dock 앱 · 파일/폴더 고르기 창 · Finder 끌어 놓기 · Dock 아이콘에 떨어뜨리기 · 투명 제목 막대 + 설정 단추
- [x] 6. 리눅스에서 Playwright 로 모든 흐름 시험 (합치기 · 회전 · 끌기 · 지우기/되돌리기 · 분할 4가지 · 압축 · PDF→PNG · 사진→PDF · 매번 물어보기)
- [x] 7. 사용 가이드 이미지 (docs/PaperROAD_사용가이드.png)
- [x] 8. 맥 빌드 서버: build=ok · smoke=ok (24/24, macOS 15 · Apple Silicon), 스크린샷이 시안과 같음 확인
- [x] 9. v1.0.0 release.sh → releases/ · download/ · 커밋 · 푸시, '앱 받기' 링크 확인
- [x] 10. v1.1.0 (사용자 요청): 창이 앞에 있을 때 맨 위를 잡아도 창이 안 옮겨짐 → main.swift DragStrip(맨 위 52pt) · smoke M1(scripts/drag-test.swift)
      · ⌫ 뒤로 가기(ROAD 앱 공통, 고른 페이지 · 사진이 있으면 ⌫ 는 지우기가 먼저, ⌘[ 도 뒤로) → 맥 빌드 서버 통과(M1 창 옮기기 실제 확인) · 내보냄

- [x] 11. v1.2.0 (사용자 요청 2026-11-28): PDF → PPT · PPT → PDF, 원본 비율 그대로 '깨짐 없이'
      · [x] 시안: 디자인 캔버스 'v1.2 새 기능' 줄 (첫 화면 카드 6개 + 넓은 놓는 곳 · PDF → PPT · PPT → PDF · 다크/바꾸는 중 · 프로그램 없음 창) → 2026-11-28 "확정"
      · [x] 엔진: pptx.go(+pptxtpl/) · topdf.go · files.go(kind ppt) · go test (LibreOffice 로 다시 바꿔 A4 크기 그대로 확인)
      · [x] 화면: js/office.js · 첫 화면 카드 · 고르는 창 · 끌어 놓기(PPT 만 → 바로 PPT → PDF) · ⌫ 뒤로 · 라이트/다크
      · [x] 리눅스 Playwright: PDF → PPT 저장, PPT 2개 → PDF(LibreOffice), 프로그램 없음 창, 쪽 크기 그대로(16:9 → 960×540pt, 4:3 → 720×540pt)
      · [x] Info.plist: NSAppleEventsUsageDescription · 문서 종류 PowerPoint · 파일 고르기 창 ppt 종류 · 사용 가이드 이미지
      · [x] 맥 빌드 서버 build=ok · smoke=ok (X1~X3 통과: 만든 pptx 를 맥 '훑어보기'가 읽음 · A4 크기 그대로), 화면 2장이 시안과 같음 → 내보냄
      · [ ] 사용자 맥에서 PowerPoint · Keynote 로 실제 PPT → PDF 확인 (빌드 서버에는 두 프로그램이 없어서 시험 못 함)

- [x] 12. v1.3.0 (사용자 요청 2026-11-30): 이미지 → PDF · PDF → 이미지에서 크기 지정
      · [x] 시안: 디자인 캔버스 'v1.3 새 기능 — 크기 지정' 줄 (라이트/다크 4장) → 2026-11-30 "확정"
      · [x] 엔진: img2pdf.go paper=custom (w · h mm, 한 변 20~1500mm, 방향은 A4 처럼) · go test
      · [x] 화면: 용지 '직접 입력'(mm · cm · 인치, A3 · A5 · B5 · 엽서 · 정사각 20cm) · '이미지 크기'(DPI 72/150/300/600/직접 50~1200 · 픽셀 가로/세로/긴 변 100~8000)
            · 1쪽 결과 크기 미리 보기 · 분할 'JPG 저장'에도 같은 설정 · 설정 기억(settings.ui.imgSize · ui.paper)
      · [x] 리눅스 Playwright: 1920 긴 변 → 1357×1920 PNG, 200 DPI → 1653×2339, 분할 72 DPI → 595×842, 100×150mm PDF, 범위 밖 막기, 기억, 1024 폭에서 잘림 없음
      · [x] 맥 빌드 서버 build=ok · smoke=ok (28/28), shot-convert-size · shot-img2pdf-dark 가 시안과 같음 → 내보냄

- [x] 13. v1.4.0 (사용자 요청 2026-11-30, 시안 없이 바로 확정): 이미지 → PDF 맞춤 방식(contain/cover) · 남길 부분(start/center/end) · 한 쪽에 1/2/4장
      · 사진 용량(original/normal 2400px q85/light 1600px q72, EXIF 방향은 픽셀에 적용) · 쪽 미리 보기(엔진 /api/img2pdf/preview 가 실제 PDF 와 같은 배치를 계산, 화면은 썸네일로 그림)
      · 비율 잠금: 용지 직접 입력(IP.lock/ratio) · PDF → 이미지 픽셀(SZ.lock: 잠그면 한쪽 + 쪽 비율, 풀면 정확한 W × H + 여백 두기/꽉 채우기, 4천만 화소까지)
      · go test · Playwright(라이트/다크, 1024 폭) · 맥 빌드 서버 build=ok · smoke=ok 28/28 → 내보냄
- [x] 14. v1.4.1 (사용자 제보 2026-12-09: PDF → 이미지에서 '그림을 저장하지 못했어요'): 진짜 원인을 기록에 남기고, 흔한 원인을 피해 가게
      · 저장 실패 때 OS 오류를 requests.log 에 '저장 실패 · …' 로 남김(saveErr) + 알아듣는 말(디스크 공간 · 권한 · 읽기 전용 · 이름 길이)
      · 결과 이름을 200바이트로 줄임(fitName, uniquePath · uniqueDir 모두): 긴 한글 원본 이름 + "_12쪽.jpg" 가 255바이트를 넘던 문제
      · 원래 고른 곳에 그림을 쓸 수 없으면 다운로드 폴더로 작업을 옮겨(먼저 저장한 쪽도 함께) 이어서 저장, 알림에 '처음 고른 곳에는 저장할 수 없어서 …'
      · PPT 쪽 그림 저장 실패도 같은 saveErr · go test(TestImagesLongNameAndFallback)
      · 사용자 맥의 실제 원인은 아직 모름(지원 폴더는 원격으로 못 읽음) → 다시 생기면 '진단 정보 보기'의 requests.log '저장 실패' 줄을 볼 것

- [x] 15. Windows 판 1.4.1 (사용자 요청 2026-12-13 "윈도우용 프로그램 만들어줘"): 맥 1.4.1 과 같은 기능 · 같은 화면(확정 디자인 그대로라 새 시안 없이)
      · 실행기(launcher_windows.go, MSROAD 방식): PaperROAD.exe → %LOCALAPPDATA%\PaperROAD\bin\paperroad-engine.exe 로 복사해 --engine, Edge/Chrome --app 창(1320×880)
      · 창을 닫으면 엔진도 끝: 화면 pagehide → /api/bye → 8초 안에 요청 없으면 종료, bye 없이 사라져도 20분 소식 없으면 종료(PPT → PDF · 업데이트 중이면 기다림)
      · winps.go(PowerShell 5.1, 스크립트는 Support/ps/*.ps1 BOM UTF-8, 경로는 인자로): 파일 고르기 · 폴더 고르기(맨 앞 투명 주인 창),
        HEIC → JPEG(WIC, 'HEIF 이미지 확장' 필요, 방향 적용), PPT → PDF(PowerPoint COM: 읽기 전용 · 창 없이 열고 SaveAs 32, 우리가 켰으면 끔) · LibreOffice(soffice.exe). Keynote 는 목록에서 뺌
      · 끌어 넣기는 경로를 몰라서: /api/locate 가 이름 · 크기 · 고친 시각(±2초)이 같은 파일을 바탕 화면 · 다운로드 · 문서 · 사진(OneDrive 포함) · 이번에 연 폴더에서 찾아
        딱 하나면 원본으로 엶(→ '원본 옆에' 저장), 아니면 예전처럼 내용 받기(→ 다운로드 폴더)
      · 화면 글자: 엔진이 <html data-os="windows"> → core.js PR.L (Finder→탐색기, ⌘→Ctrl, 이 맥→이 PC, 맥 설정 따름→Windows 설정 따름, 신호등 숨김)
      · 파일 이름: Windows 에서 못 쓰는 <>"|?* · 끝의 점/빈칸 지움(safeName). update.go 다시 시작 환경 변수 PaperROAD_ → PAPERROAD_ 고침(Windows 다시 시작에 필요)
      · 시험: go test · 리눅스 Playwright 15/15 (FAKE_OS=windows: 문구 · 신호등 · Ctrl+Z · 끌어 넣기 원래 자리 찾기 · 설정 · 라이트/다크 · 새로고침은 그대로 · 창 닫으면 엔진 끝)
      · Wine 은 이 작업 환경에서 wine 자체가 멈춰(free(): invalid pointer) 못 돌림 — MSROAD 와 같은 실행기 코드
      · scripts/build-win.sh → releases/PaperROAD-win-1.4.1.zip · latest-win.json · download/PaperROAD-Windows.zip(+ docs/PaperROAD_Windows_사용가이드.png, guide-win.html)
      · [ ] 실제 Windows PC 에서 확인: SmartScreen, 앱 창, 파일/폴더 고르기 창이 앞에 뜨는지, HEIC, PowerPoint → PDF, 창 닫으면 엔진 끝, 업데이트

### 다음에 할 수 있는 일
- [ ] 사용자 맥에서 실제로 써 보기 (끌어 놓기 · 파일 선택 창 · 저장 위치 · HEIC)

### 작업 기록
- 2026-12-16 v1.4.3 (맥 · Windows) — 진짜 원인(사용자 진단 정보): 고른 곳 = 공유 폴더(NAS, /Volumes/행정공유/…). 엔진이 방금 만든
  "<이름> JPG" 폴더 안에 그림을 만들 때 가끔 "open …: no such file or directory"(1쪽 · 2쪽 · 3쪽 어디서든). 엔진이 만드는 이름은
  모아 쓴 한글(NFC, Item.Base = composeHangul)인데, Finder 는 늘 풀어 쓴 한글(NFD)로 찾고 NAS(SMB)는 글자를 그대로 비교해서
  Finder 가 그 파일을 못 찾음(오류 -43), 엔진도 가끔 폴더를 못 찾음. 고침: fsname.go — 맥에서는 uniquePath · uniqueDir 가 만드는
  모든 결과 이름을 애플식 NFD 로(한자 호환 글자 등 U+2000–2FFF · F900–FAFF · 2F800–2FAFF 는 그대로). 화면 표시는 그대로 NFC.
  + repairAbandonedImageFolders(맥, 한 번만, Support/repaired-names-1): launcher.log 의 "그림 저장 위치를 다운로드 폴더로 바꿈 · <옛 폴더> →"
  줄에 남은 "… JPG/PNG" 폴더와 "_n쪽.jpg" 그림만 NFD 이름으로 바꾸고 빈 폴더는 지움(공유 폴더가 연결돼 있지 않으면 다음에 켤 때 다시).
  시험: TestFsNameNFD · TestRepairAbandonedImageFolders, 그리고 전체 엔진 시험을 PAPERROAD_FAKE_FSNAME=darwin 으로 한 번 더
  (리눅스 ext4 = 글자 그대로 비교라 NAS 와 같은 조건 — 시험 안 예상 경로는 fsName() 으로). fitName 길이는 NFD 바이트로 잼.
  맥 빌드 서버 시험은 이름을 composeHangul 로 비교(맥 디스크는 NFD 로 적힘).
  Windows 는 바뀐 것 없음(버전만 맞춤). 다른 ROAD 앱도 결과 이름을 NFC 로 만들면 NAS 에서 같은 문제 — 고칠 때 fsName 을 가져가기.
- 2026-12-16 v1.4.2 (맥 · Windows) — 사용자 신고: PDF → 이미지에서 "한 장은 고른 폴더, 나머지는 다운로드 폴더"에 나뉘어 저장되고,
  남은 한 장을 Finder 에서 옮기려니 오류 -43(파일을 찾을 수 없음). 원인(imagejobs.go): 고른 폴더에 그림 쓰기가 한 번만 실패해도 바로
  다운로드 폴더로 옮겼고, 옮기기가 '복사 후 지우기'로 갈 때 원래 것을 지우지 못하면(동기화 · 클라우드 · NAS 폴더가 잠깐 막을 때) 조용히 넘어감.
  고침: ① 쓰기 실패 때 0.3초 · 1초 · 2초 기다리며 3번 더 해 봄(writeRetry) ② 그래도 안 되면 이미 쓴 그림까지 모두 다운로드 폴더로
  옮기거나 복사한 뒤 원래 것을 지움, 못 지운 것은 기억했다가 끝날 때 한 번 더 지우고, 그래도 남으면 알림에
  "‘…’ 폴더에 남은 n장은 같은 그림이라 지워도 돼요" ③ 한 작업의 put 은 하나씩(job.mu). 시험: TestImagesSaveFallback(잠깐 막힘 ·
  계속 막힘 · 원래 것 못 지움), 맥 빌드 서버 build=ok · smoke=ok, 맥 · Windows 1.4.2 내보냄. 고른 폴더가 어디였는지(iCloud · 외장 · NAS 등)는 사용자에게 물어봄 — 진단 정보의 '저장 실패' 줄로 확인.
- 2026-12-13 Windows 판 1.4.1 — 위 15. 맥 코드는 바뀐 동작 없음(공통 코드에 isWindows 갈래만 추가, main.go 의 launcherMode 는 맥에서 늘 false).
  Windows 판과 맥 판은 피드가 따로(latest-win.json / latest.json)라 한쪽만 내도 돼요. 공통 코드(엔진 · 화면)를 고쳤으면 둘 다 내기.
- 2026-12-09 v1.4.1 — 그림 저장 실패 대응(위 14). writable() 은 빈 숨김 파일로만 시험해서 디스크가 꽉 찼거나 이름이 너무 긴 경우를 못 잡아요 → 실제 쓰기에서 saveErr + 다운로드 폴더로 옮기기.
- 2026-11-30 v1.4.0 — 이미지 → PDF 배치는 img2pdf.go layoutImages(imgLayoutIn) 하나가 PDF 와 미리 보기를 함께 계산(따로 계산하지 않기).
  한 쪽에 2장: 자동이면 첫 사진이 가로 → 세로 용지 위아래, 세로 → 가로 용지 나란히. 여러 장이면 '사진 크기' 용지는 A4. 사진 사이 간격 3/6/8mm(여백 없음/좁게/보통).
  PDF → 이미지 '분할 JPG'도 같은 SZ. 예전 '기준(가로/세로/긴 변)' 단추는 없앰 — 잠금 상태에서 적은 칸이 기준(SZ.side), 긴 변 단추는 side=long.
- 2026-11-30 v1.3.0 — 크기 지정 (사용자 요청). 시안 확정 뒤 제작. 분할 JPG 저장에도 같은 설정을 넣음(사용자가 따로 답하지 않아 추천안대로).
  그림 크기는 화면(pdf.js)이 정하므로 core.js outSize() 하나로 계산(미리 보기 · 실제 저장이 같은 식). 맥 WKWebView 한도에 맞춰 긴 변 8000px · 4천만 화소까지(PDF → PPT 와 같음),
  넘으면 비율 그대로 줄이고 미리 보기에 알려 줌(예전엔 6000px 에서 말없이 줄였음). 숫자 칸은 적는 동안 다시 그리지 않음(커서 유지).
  smoke: settings ui.smoke 에 tab 을 줄 수 있음(convert 의 toimg 화면).
- 2026-11-28 v1.2.0 — PDF ↔ PPT 변환 (사용자 요청 "원본 비율 그대로 깨짐 없이"). 시안 확정 뒤 제작.
  PDF → PPT 는 쪽 그림 + 슬라이드 크기 = 쪽 크기로 직접 pptx 를 씀(편집 가능한 글자 대신 모양을 지키는 쪽을 고름, 사용자 확정).
  PPT → PDF 는 진짜 PPT 프로그램(PowerPoint 먼저, Keynote 다음)에 맡김. 빌드 서버엔 둘 다 없어 실제 변환은 사용자 맥에서 확인 필요.
  배운 것: zip 에 Store 로 넣을 때 데이터 설명자를 쓰면 LibreOffice 가 'source file could not be loaded' → CreateRaw 로 크기 · CRC 를 먼저.
- 2026-11-13 v1.1.0 — 사용자 제보: 창이 선택(활성)된 상태에서는 창 위쪽을 잡아 옮길 수 없고, 다른 창을 눌렀다 오면 됨.
  원인: fullSizeContentView + 투명 제목 막대라 WKWebView 가 제목 막대 밑까지 덮음. 활성 창에서는 맥이 그 누름을 WKWebView 에 넘기는데
  WKWebView 는 창 옮기기를 허락하지 않음(비활성일 때 첫 누름은 맥이 '창 앞으로 + 끌기'로 직접 처리해서 됐던 것). DayROAD v1.2.0 과 같은 문제.
  해결: DayROAD 와 같은 투명 DragStrip(52pt = 통합 도구 막대 높이, 화면 .titlebar 52px 와 같음, performDrag · 두 번 누르기는 맥 설정대로).
  '설정' 단추 · 신호등은 제목 막대 위라 그대로 눌림. 같은 날 ⌫ 뒤로 가기(road-app-skill 공통 규칙)도 넣음.
- 2026-11-08 v1.0.1 — 사용자 제보: 불러온 파일을 빼는 기능이 없음. 모든 화면에 '목록에서 빼기'(원본 파일은 그대로) + 되돌리기 알림:
  합치기 = 파일 카드 ✕ 를 잘 보이게(흐린 색 → muted) + '모두 빼기'(⌘Z 로도 되돌림) · 분할 / 압축·변환 = 도구 줄 '✕ 빼기' ·
  이미지 → PDF = 사진 칸 오른쪽 위 ✕(늘 보임) + '모두 빼기'. 빼기 알림은 마지막 것만, 다른 화면으로 가면 '되돌리기' 알림은 치움.
  화면에서만 빼요(엔진의 넣은 파일 목록은 그대로 → 되돌리기 가능, 다음 실행 때 정리).
- 2026-11-08 v1.0.0 — 첫 버전 (디자인 확정 뒤 제작). 맥 빌드 서버 첫 실행에서 24/24 통과.
  실제 맥 스크린샷(shot-merge · shot-img2pdf-dark · shot-split · shot-open-with)에서 WKWebView 안 pdf.js 썸네일 · HEIC · 투명 제목 막대 + 설정 단추 확인.
  참고: 시험용 HEIC 는 투명 PNG 를 바꾼 것이라 모서리가 검게 보여요(앱 문제 아님).

## 구조

```
app/shell/main.swift   PaperROAD.app 본체(Swift/AppKit): Dock 아이콘 · 메뉴(파일 넣기 ⌘O · 설정 ⌘,) · WKWebView 창 ·
                       엔진 실행/종료 · Dock 다시 열기 · 업데이트 후 다시 열기(restart-requested → NSWorkspace) · launcher.log
                       Bridge('paperroad'): pickFiles(NSOpenPanel) · chooseFolder(NSOpenPanel 폴더)
                       PaperWebView: Finder 에서 끌어 온 파일 경로 → PR.native('drop', {paths, x, y}) (끄는 동안 'dragOver')
                       application(open:) : Dock 아이콘에 떨어뜨리기 · '다음으로 열기' → 같은 drop
                       창: 제목 막대 투명 + fullSizeContentView + NSToolbar(통합형, 오른쪽 '설정' 단추) → 화면 머리와 하나로 보임
app/Info.plist         LSUIElement 없음, NSAllowsLocalNetworking, 자동/갑작스런 종료 끔, CFBundleDocumentTypes(PDF · 사진, Alternate)
app/AppIcon.svg/png    아이콘 원본 (build-mac.sh 가 sips + iconutil 로 icns 를 만들어요)
engine/main.go         설정(settings.json: appearance · autoUpdate · saveTo · ui) · 라우트 · 127.0.0.1:47931 + 토큰
engine/supervise.go    지킴이 (MSROAD 와 같음): 엔진을 자식으로, '고장'일 때만 다시 켬, 종료 신호는 항상 따름, 앱이 사라지면 끝
engine/files.go        넣은 파일 목록(메모리) · /api/open(경로) · /api/upload(경로 모를 때) · /api/pick · /api/choose-folder(osascript, 시험 env)
                       · /api/file(pdf.js · 그림) · HEIC → JPEG(sips, Support/work/heic)
engine/pdfops.go       /api/build: 페이지 목록(파일 · 쪽 · 회전) → MergeCreateFile → CollectFile(순서) → RotateFile(각도별)
                       /api/split: pick(고른 쪽 → <이름>_2-3,6쪽.pdf) · every · range("1-3, 6, 8-") → "<이름> 나눔" 폴더
engine/compress.go     그림 다시 저장(긴 변 2400/1700/1100px · JPEG 85/72/55) · 세 단계를 미리 만들어 크기를 보여 줌
engine/imagejobs.go    PDF → 그림: 화면(pdf.js)이 그린 그림을 받아 저장 (begin → put × N → end, 여러 장이면 "<이름> JPG" 폴더)
engine/img2pdf.go      사진 → PDF 배치 (용지 photo/a4/letter/custom(w·h mm) · 방향 · 여백) → pdfout.go
engine/pdfout.go       MSROAD 의 그림 → PDF 쓰기 + 회전(Rot) + 쪽마다 다른 용지 크기(geo)
engine/outputs.go      저장 위치(beside · downloads · ask) · 같은 이름이면 " (2)" · 최근 작업(recent.json 12개) · Finder 에서 보기
engine/update.go       자동 업데이트 (MSROAD 와 같음, releases/latest.json, backup.noindex)
engine/pptx.go         PDF → PPT: /api/toppt/begin · put(그림 + 쪽 크기 pt) · note(노트 글자) · end → pptx 를 직접 씀
                       슬라이드 크기 = 첫 쪽 크기(1pt = 12700 EMU, 한 변 1~56인치 안으로 비율 그대로), 다른 크기 쪽은 비율 그대로 가운데.
                       그림은 Store(크기 · CRC 를 머리에 먼저 — 데이터 설명자가 있으면 LibreOffice 등이 못 읽음). 틀은 pptxtpl/(python-pptx MIT)
engine/topdf.go        PPT → PDF: PowerPoint → Keynote → LibreOffice 순서로(고른 것 먼저, 안 되면 다음), osascript(argv 로 경로).
                       복사본(이름에 ~pr…)을 늘 같은 폴더 Support/topdf 에서 열고 닫아요(PowerPoint '파일 접근 허용'이 한 번이면 되게,
                       사용자가 연 같은 이름 문서는 건드리지 않게). 결과 자리를 touch 한 뒤 alias 로 넘김(샌드박스). 뒤에서 한 파일씩, 화면은 status 를 0.6초마다 봄.
                       시험: PAPERROAD_TEST_OFFICE=none|libreoffice|powerpoint,keynote
engine/diag.go         /diag 진단 페이지 · requests.log · alive/clean-exit
engine/ops_test.go     실제 PDF 로 모든 작업 시험 (빌드 서버도 빌드 전에 돌림)
engine/web/            index.html · css/app.css(토큰 · 라이트/다크) · js/core.js(엔진 요청 · 파일 넣기 · 썸네일 · 알림)
                       · js/screens.js(화면 6개 + 설정) · js/office.js(PDF ↔ PPT 화면, v1.2) · js/main.js(누르기 · 끌기 · 단축키 · 시작) · fonts · vendor/pdfjs(4.10.38)
scripts/build-mac.sh   (맥 전용) Go + Swift → 번들 → 아이콘 → codesign --deep -s - → zip 2개
scripts/smoke-mac.sh   (맥 전용) 켜기 · 자식 관계 · 실제 PDF 작업(HEIC 포함) · 화면 스크린샷 3장 · 다시 열기 · '다음으로 열기' · 고장 복구 · ⌘Q · 종료 · 강제 종료 · 업데이트 재실행
scripts/ci-mac.sh      빌드 서버 진입점 → ci-results 브랜치에 결과
scripts/release.sh     ci-results 확인 → releases/PaperROAD-<v>.zip · latest.json · download/PaperROAD.zip(publish-download.sh)
scripts/guide.py       docs/guide.html → docs/PaperROAD_사용가이드.png
```
Windows (2026-12-13~):
```
engine/launcher_windows.go  PaperROAD.exe 두 번 누르기 → 켜져 있으면 창만 · 아니면 bin 으로 복사해 --engine(PAPERROAD_VIA=windows) · Edge/Chrome --app 창
engine/launcher_other.go    맥 · 리눅스: launcherMode() = false
engine/proc_windows.go      창 숨기기 · 분리 실행 · ShellExecute · 탐색기 /select · MessageBox
engine/winps.go             PowerShell: 파일/폴더 고르기 · HEIC(WIC) · PowerPoint COM · LibreOffice 경로 · Windows 버전
engine/platform.go          isWindows · uiOS()(PAPERROAD_FAKE_OS)
scripts/build-win.sh        리눅스에서 빌드(go-winres 아이콘 · 매니페스트) → releases/PaperROAD-win-<v>.zip · latest-win.json · download/PaperROAD-Windows.zip
docs/guide-win.html         Windows 사용 가이드 원본 → python3 scripts/guide.py win
```
기록(Windows): %LOCALAPPDATA%\PaperROAD\{engine.log, requests.log, settings.json, recent.json, ps\, bin\, backup\PaperROAD.exe}

엔진 실행 사슬: PaperROAD.app(Swift, Dock) → paperroad-engine(지킴이, PAPERROAD_SUPERVISOR=1) → paperroad-engine(엔진, PAPERROAD_CHILD=1).
기록: ~/Library/Application Support/PaperROAD/{launcher.log, requests.log, engine.log, engine.out, settings.json, recent.json}

### 리눅스에서 시험하는 법
```
cd engine && go test ./... && go build -o /tmp/pr-engine .
PAPERROAD_SUPPORT=/tmp/prsup PAPERROAD_TOKEN=tok PAPERROAD_PORT=47931 PAPERROAD_DOWNLOADS=/tmp/dl \
PAPERROAD_TEST_PICK="/path/a.pdf|/path/b.jpg" PAPERROAD_TEST_CHOOSE=/tmp/out PAPERROAD_UPDATE_URL=http://127.0.0.1:1/x /tmp/pr-engine
```
→ Playwright 로 `http://127.0.0.1:47931/?t=tok`. 맥 껍데기의 끌어 놓기는 `PR.native('drop', {paths:[...], x, y})` 로 흉내 내요.
HEIC 는 리눅스에 sips 가 없어서 맥 빌드 서버에서만 시험돼요.
Windows 화면 시험: 위 명령에 `PAPERROAD_FAKE_OS=windows PAPERROAD_VIA=windows PAPERROAD_BYE_WAIT=3s PAPERROAD_LOCATE_DIRS=<폴더>` 를 더해요
(창 닫기는 Playwright 에서 page.goto('about:blank') 로 흉내 — page.close() 는 pagehide 를 안 보냄).
맥 빌드 서버 화면 시험: settings.json 의 `ui.smoke = {screen, paths}` 면 그 화면을 파일과 함께 열어요 (사용자는 안 씀).

## 결정 사항

- **디자인 (2026-11-08 확정)**: 종이처럼 깨끗한 흰 바탕 + 잉크 파랑. 라이트 #F6F7F9(바탕) · #FFFFFF(면) · #16181D(글자) · #5B6270(흐린 글자) ·
  #E3E6EB(선) · 강조 #2C4BDB / 다크 #121417 · #1B1E23 · #ECEEF2 · #A1A8B4 · #2C313A · 강조 #7C95FF. 노란 접힌 모서리 #F2B807(로고).
  형식 배지: PDF 빨강 #C62828 · JPG/PNG/HEIC 초록 #0F7A6F — 카드 · 썸네일 · 작업 화면 제목 옆에 '무엇이 무엇으로' 보이게.
  글꼴: 본문 IBM Plex Sans KR(400/500/600/700) · 제목/로고 Gothic A1 ExtraBold — 둘 다 OFL, 앱 안에 넣음.
  첫 화면: 머리 그림(PDF → JPG) + 작업 카드 5개(가로로 넓은 2열) + 6번째 칸 '파일 놓는 곳' + 최근 작업.
  작업 화면: 위 도구 줄(처음으로 · 제목 · 형식 흐름 · 단추) / 가운데 썸네일 / 옆 칸(파일 목록 또는 선택지, 저장 단추는 늘 아래에 보이게) / 아래 줄.
  **단어 단위로만 줄바꿈**(word-break: keep-all, 모든 요소) — 사용자 요청.
- **크기 지정 (v1.3, 2026-11-30 확정)**: 이미지 → PDF 용지에 '직접 입력'(값은 늘 mm 로 두고 보이는 단위만 mm/cm/인치),
  PDF → 이미지 · 분할 JPG 는 '이미지 크기' 하나를 같이 씀(화질(DPI)로 / 픽셀로, 기본 150 DPI). 오른쪽에 '1쪽 기준 결과 W × H px'. 지난번 고른 값을 기억.
  새 색 토큰 --well(라이트 #F6F7F9 · 다크 #23272E): 결과 상자 · 직접 입력 상자 바탕.
- **PDF ↔ PPT (v1.2, 2026-11-28 확정)**: 첫 화면 6번째 카드 'PDF ↔ PPT 변환'(새 기능 표시), 놓는 곳은 가로로 넓게.
  PPT 배지 색 #C43E1C(--ppt). PDF → PPT 는 쪽을 그림으로(화질 보통=150dpi JPG · 선명=220dpi PNG(기본) · 아주 선명=300dpi PNG,
  긴 변 8000px · 4천만 화소까지), 글자는 발표자 노트(기본 켬). PPT → PDF 는 여러 파일 한 번에, 결과 이름 <이름>.pdf.
  사용자 맥에는 PowerPoint · Keynote 둘 다 있어요. 처음 한 번 '제어 허락'(자동화) · PowerPoint '파일 접근 허용'이 뜰 수 있어요.
  임시 서명(ad-hoc)이라 업데이트 뒤 '제어 허락'을 다시 물을 수 있어요.
- '빼기'는 늘 '목록에서 빼기'예요 — 디스크의 원본 파일은 절대 지우지 않아요. 빼면 '되돌리기' 알림을 보여 줘요.
- '회전 · 삭제'는 합치기 화면과 같은 화면(제목만 다름, 저장 이름 _정리됨). 페이지를 누르면 아래에 회전 · 삭제 단추.
- '이미지 → PDF'는 첫 화면 카드로 따로 (사용자 요청). '압축 · PDF → 이미지' 화면에는 이미지 → PDF 탭이 없어요.
- 분할의 'JPG 저장': 전체 / 고른 페이지만, 크기는 '이미지 크기' 설정(v1.3), 이름 <이름>_<쪽>쪽.jpg.
- 결과 이름: _합침(여러 파일, 첫 페이지의 파일 이름) · _정리됨 · _2-3,6쪽 · "<이름> 나눔"/<이름>_1-3쪽 · _압축 · "<이름> JPG|PNG" · 사진모음(바꿀 수 있음).
  같은 이름이 있으면 덮어쓰지 않고 " (2)". 원본은 절대 바꾸지 않아요.
- 저장 위치 기본은 '원본 파일 옆'. 원본 폴더를 모르거나 쓸 수 없으면 다운로드 폴더.
- 화면에 GitHub · 저장소 이름을 쓰지 않아요 ("새 버전이 나오면 앱이 알아서 받아요"). 화면 아래 made by. Nevertheless_D.
- 커밋 작성자: `Nevertheless_D <NeverthelessD@users.noreply.github.com>`

## 업데이트 내보내는 법 (Claude용)

1. 수정 → `VERSION` 올리기 → 커밋 · 푸시 (app/ · engine/ · VERSION 이 바뀌면 맥 빌드 서버가 자동으로 돎, 5~10분)
2. `git ls-remote origin ci-results` 가 바뀔 때까지 기다린 뒤 결과 확인:
   `git fetch origin +refs/heads/ci-results:refs/remotes/origin/ci-results && git archive origin/ci-results | tar -x -C <임시폴더>`
   → status.json(build/smoke 모두 ok), results.txt, shot-*.png 확인
3. `scripts/release.sh --notes "바뀐 점 1" "바뀐 점 2"` → 커밋 · 푸시. 처음 설치용은 download/PaperROAD.zip(최신판 1개만).
4. 맥 기계가 배정되지 않으면 워크플로 파일을 조금 바꿔 다시 푸시.
5. Windows 도 낼 때: `PATH=$PATH:~/go/bin scripts/build-win.sh --notes "바뀐 점"` (go-winres 필요: `go install github.com/tc-hib/go-winres@latest`)
   → releases/PaperROAD-win-<v>.zip · latest-win.json · download/PaperROAD-Windows.zip 커밋 · 푸시. 링크: raw/main/download/PaperROAD-Windows.zip
