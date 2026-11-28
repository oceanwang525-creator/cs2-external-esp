package main

// Unified cross-platform relative mouse control interface for the viewer.
//
// Platform implementations live in viewer/mousectl:
//   - Windows (windows/amd64, CGO_ENABLED=0): Win32 SendInput relative movement (mouse_windows.go)
//   - macOS   (darwin/arm64,  CGO_ENABLED=1): CoreGraphics CGEvent relative movement (mouse_darwin.go)
//
// The controller remains completely stationary until MoveRelative is explicitly
// called, and provides Status(), Stop(), Resume(), and Close() across platforms.

import "github.com/koboshchan/cs2-remote-viewer/mousectl"

type (
	mouseController      = mousectl.Controller
	mouseControlOptions  = mousectl.Options
	mouseControlStatus   = mousectl.Status
	mouseControlState    = mousectl.State
	mouseMotionRunner    = mousectl.Runner
	mouseMotionRequest   = mousectl.MotionRequest
	mouseMotionSnapshot  = mousectl.RunnerSnapshot
	mouseRunnerConfig    = mousectl.RunnerConfig
)

const (
	mouseStateReady   = mousectl.StateReady
	mouseStateStopped = mousectl.StateStopped
	mouseStateClosed  = mousectl.StateClosed
)

func newMouseController(opts mouseControlOptions) (mouseController, error) {
	return mousectl.NewController(opts)
}

func newMouseMotionRunner(ctrl mouseController, cfg mouseRunnerConfig) *mouseMotionRunner {
	return mousectl.NewRunner(ctrl, cfg)
}
