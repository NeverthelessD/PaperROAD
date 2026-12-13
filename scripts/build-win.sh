#!/bin/bash
# PaperROAD Windows 빌드 — 리눅스에서 바로 만들어요 (맥 빌드 서버 필요 없음)
#   PaperROAD.exe 하나 = 실행기 + 엔진 (engine/launcher_windows.go). 아이콘 · 매니페스트는 go-winres 로 넣어요.
#   → releases/PaperROAD-win-<v>.zip (업데이트용: PaperROAD.exe + version.txt) · releases/latest-win.json
#   → dist/PaperROAD-Windows.zip (처음 설치용: PaperROAD 폴더 안에 PaperROAD.exe + 사용 가이드)
#
#   scripts/build-win.sh --notes "바뀐 점 1" "바뀐 점 2"
# 필요: Go 1.24+, python3, go-winres (go install github.com/tc-hib/go-winres@latest)
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
VERSION="$(tr -d ' \n' < "$ROOT/VERSION")"
NOTES=()
if [ "${1:-}" = "--notes" ]; then shift; NOTES=("$@"); fi
WIN="$ROOT/dist/win"
rm -rf "$WIN"; mkdir -p "$WIN/stage" "$WIN/PaperROAD" "$ROOT/releases"

echo "▶ 엔진 테스트 · 빌드 (windows/amd64, v$VERSION)"
( cd "$ROOT/engine" && go test ./... )
WINRES="${GO_WINRES:-$(go env GOPATH)/bin/go-winres}"
( cd "$ROOT/engine" && "$WINRES" simply --arch amd64 --manifest gui --icon "$ROOT/app/AppIcon.png" \
    --product-name PaperROAD --file-description "PaperROAD - PDF page organizer and converter" \
    --product-version "$VERSION.0" --file-version "$VERSION.0" --original-filename PaperROAD.exe \
    --copyright "made by. Nevertheless_D" --out rsrc )
( cd "$ROOT/engine" && CGO_ENABLED=0 GOOS=windows GOARCH=amd64 \
    go build -trimpath -ldflags "-s -w -H windowsgui -X main.build=$VERSION" -o "$WIN/stage/PaperROAD.exe" . )
rm -f "$ROOT/engine/rsrc_windows_amd64.syso"
printf '%s' "$VERSION" > "$WIN/stage/version.txt"

ZIP="PaperROAD-win-$VERSION.zip"
python3 "$ROOT/scripts/zipdir.py" "$WIN/stage" "$ROOT/releases/$ZIP"
python3 "$ROOT/scripts/feed.py" "$ROOT/releases/latest-win.json" "$VERSION" "$ROOT/releases/$ZIP" "${NOTES[@]+"${NOTES[@]}"}"
find "$ROOT/releases" -maxdepth 1 -name "PaperROAD-win-*.zip" ! -name "$ZIP" -delete   # 업데이트용 zip 은 최신판만

cp "$WIN/stage/PaperROAD.exe" "$WIN/PaperROAD/PaperROAD.exe"
[ -f "$ROOT/docs/PaperROAD_Windows_사용가이드.png" ] && cp "$ROOT/docs/PaperROAD_Windows_사용가이드.png" "$WIN/PaperROAD/"
python3 "$ROOT/scripts/zipdir.py" "$WIN" "$ROOT/dist/PaperROAD-Windows.zip" PaperROAD
echo "✔ releases/$ZIP · latest-win.json · dist/PaperROAD-Windows.zip"
bash "$ROOT/scripts/publish-download.sh"   # download/PaperROAD-Windows.zip 도 새 버전으로 (커밋 · 푸시)
