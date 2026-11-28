#!/usr/bin/env sh
# Builds the viewer for macOS (arm64) and Windows (amd64), plus the standalone
# Windows 10/11 x64 SendInput relative-displacement comparison probe.
#
# macOS: native AppKit launcher, transparent click-through overlay, Quartz CGEvent mouse backend.
# Windows: layered click-through overlay and Win32 SendInput mouse backend, pure Go (no cgo).
set -eu

cd "$(dirname "$0")"
mkdir -p dist

echo "== tests =="
go test ./...
go vet ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./...

echo "== darwin/arm64 viewer =="
GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o dist/cs2-remote-viewer-macos-arm64 .

echo "== windows/amd64 viewer =="
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o dist/cs2-remote-viewer.exe .

echo "== windows/amd64 SendInput mouse probe =="
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o dist/cs2-win-mouse-probe.exe ./cmd/win-mouse-probe

ls -la dist
