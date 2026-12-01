package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveJSONFileReplacement(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "appearance.json")
	if err := saveJSONFile(path, defaultViewerAppearance()); err != nil {
		t.Fatal(err)
	}
	a := defaultViewerAppearance()
	a.OverlayOpacity = 43
	if err := saveJSONFile(path, a); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if decodeViewerAppearance(data).OverlayOpacity != 43 {
		t.Fatal("existing settings were not replaced")
	}
	if err := saveJSONFile(path, make(chan int)); err == nil {
		t.Fatal("invalid settings should fail")
	}
	previous, err := os.ReadFile(path)
	if err != nil || string(previous) != string(data) {
		t.Fatal("failed save changed existing settings")
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 {
		t.Fatal("temporary settings file was left behind")
	}
}

func TestReadSessionConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	for _, invalid := range []string{"", "{", `{"server":"ws://localhost/ws","room":"ABC123"}`} {
		if err := os.WriteFile(path, []byte(invalid), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := readSessionConfig(path); err == nil {
			t.Fatal("incomplete session was accepted")
		}
	}
	if err := saveJSONFile(path, viewerConfig{Server: "ws://localhost/ws", Room: "ABC123", Key: "test-viewer-key"}); err != nil {
		t.Fatal(err)
	}
	session, err := readSessionConfig(path)
	if err != nil || session.Room != "ABC123" || session.Key != "test-viewer-key" {
		t.Fatalf("session read failed, error %v", err)
	}
}
