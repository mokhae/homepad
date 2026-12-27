#!/bin/sh
# Windows와 macOS 실행 파일을 dist 폴더에 만든다.
set -e
cd "$(dirname "$0")"
export CGO_ENABLED=0
build() { GOOS=$1 GOARCH=$2 go build -trimpath -ldflags="-s -w" -o "dist/$3" .; }
build windows amd64 ipad-dashboard.exe
build darwin arm64 ipad-dashboard-mac-arm64
build darwin amd64 ipad-dashboard-mac-intel
