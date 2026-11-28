package main

import (
	"runtime"
	"testing"
)

func TestViewerMouseControllerZeroInput(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		t.Skipf("mouse controller unsupported on %s", runtime.GOOS)
	}
	ctrl, err := newMouseController(mouseControlOptions{})
	if err != nil {
		t.Fatalf("newMouseController failed: %v", err)
	}
	defer ctrl.Close()

	status := ctrl.Status()
	if status.Platform != runtime.GOOS {
		t.Fatalf("status.Platform = %q, want %q", status.Platform, runtime.GOOS)
	}
	if status.State != mouseStateReady || status.SubmittedEvents != 0 {
		t.Fatalf("unexpected initial status: %+v", status)
	}
	if err := ctrl.MoveRelative(0, 0); err != nil {
		t.Fatalf("MoveRelative(0, 0) failed: %v", err)
	}
	if err := ctrl.Stop(); err != nil {
		t.Fatalf("Stop failed: %v", err)
	}
	if got := ctrl.Status().State; got != mouseStateStopped {
		t.Fatalf("state after Stop = %q, want %q", got, mouseStateStopped)
	}
	if err := ctrl.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	if got := ctrl.Status().State; got != mouseStateClosed {
		t.Fatalf("state after Close = %q, want %q", got, mouseStateClosed)
	}
}
