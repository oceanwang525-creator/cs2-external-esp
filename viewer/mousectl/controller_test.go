package mousectl

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"testing"
	"time"
)

type fakeBackend struct {
	mu        sync.Mutex
	permitted bool
	note      string
	moves     []StepDelta
	closed    int
	failAt    int // 1-based move call index to fail; 0 disables
}

func newFakeBackend() *fakeBackend {
	return &fakeBackend{
		permitted: true,
		note:      "fake-ready",
	}
}

func (f *fakeBackend) platformName() string { return "test-os" }
func (f *fakeBackend) backendName() string  { return "fake-backend" }

func (f *fakeBackend) inspectPermission() (bool, string, bool, string, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.permitted, f.note, false, "Medium (标准用户)", "explorer.exe (PPID=100 -> PID=200)"
}

func (f *fakeBackend) moveRelative(dx, dy int32) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.permitted {
		return ErrPermissionDenied
	}
	nextIdx := len(f.moves) + 1
	if f.failAt > 0 && nextIdx == f.failAt {
		return errors.New("simulated transport failure")
	}
	f.moves = append(f.moves, StepDelta{DX: dx, DY: dy})
	return nil
}

func (f *fakeBackend) closeResources() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed++
	return nil
}

func (f *fakeBackend) snapshotMoves() ([]StepDelta, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	cp := make([]StepDelta, len(f.moves))
	copy(cp, f.moves)
	return cp, f.closed
}

func TestControllerLifecycleAndDirections(t *testing.T) {
	fb := newFakeBackend()
	ctrl := newBaseController(Options{MaxStepDelta: 120}, fb)

	// Default stationary check.
	st := ctrl.Status()
	if st.State != StateReady || st.SubmittedEvents != 0 || st.TotalDX != 0 || st.TotalDY != 0 {
		t.Fatalf("unexpected initial status: %+v", st)
	}

	// (0, 0) must not emit any OS move.
	if err := ctrl.MoveRelative(0, 0); err != nil {
		t.Fatalf("MoveRelative(0,0) failed: %v", err)
	}
	moves, _ := fb.snapshotMoves()
	if len(moves) != 0 {
		t.Fatalf("expected 0 moves after (0,0), got %d", len(moves))
	}

	// Horizontal (+X, -X) and vertical (-Y, +Y) relative displacements.
	cases := []StepDelta{
		{DX: 45, DY: 0},
		{DX: -20, DY: 0},
		{DX: 0, DY: -30},
		{DX: 0, DY: 50},
	}
	for _, c := range cases {
		if err := ctrl.MoveRelative(c.DX, c.DY); err != nil {
			t.Fatalf("MoveRelative(%d, %d) failed: %v", c.DX, c.DY, err)
		}
	}

	st = ctrl.Status()
	if st.SubmittedEvents != 4 || st.TotalDX != 25 || st.TotalDY != 20 {
		t.Fatalf("unexpected counters: submitted=%d dx=%d dy=%d", st.SubmittedEvents, st.TotalDX, st.TotalDY)
	}

	// Out-of-range delta rejected.
	if err := ctrl.MoveRelative(121, 0); !errors.Is(err, ErrDeltaOutOfRange) {
		t.Fatalf("expected ErrDeltaOutOfRange, got %v", err)
	}

	// Stop blocks subsequent moves until Resume.
	if err := ctrl.Stop(); err != nil {
		t.Fatalf("Stop failed: %v", err)
	}
	if err := ctrl.MoveRelative(5, 0); !errors.Is(err, ErrStopped) {
		t.Fatalf("expected ErrStopped while stopped, got %v", err)
	}
	if err := ctrl.Resume(); err != nil {
		t.Fatalf("Resume failed: %v", err)
	}
	if err := ctrl.MoveRelative(-5, 10); err != nil {
		t.Fatalf("MoveRelative after Resume failed: %v", err)
	}

	// Close is terminal and idempotent.
	if err := ctrl.Close(); err != nil {
		t.Fatalf("first Close failed: %v", err)
	}
	if err := ctrl.Close(); err != nil {
		t.Fatalf("second Close failed: %v", err)
	}
	if err := ctrl.MoveRelative(1, 1); !errors.Is(err, ErrClosed) {
		t.Fatalf("expected ErrClosed after Close, got %v", err)
	}
	if err := ctrl.Resume(); !errors.Is(err, ErrClosed) {
		t.Fatalf("expected ErrClosed on Resume after Close, got %v", err)
	}

	_, closedCount := fb.snapshotMoves()
	if closedCount != 1 {
		t.Fatalf("expected backend closeResources once, got %d", closedCount)
	}
}

func TestPlanRelativeStepsExactSum(t *testing.T) {
	vectors := []struct {
		dx, dy int32
		steps  int
	}{
		{dx: 60, dy: 0, steps: 20},
		{dx: -60, dy: 0, steps: 20},
		{dx: 0, dy: -75, steps: 16},
		{dx: 0, dy: 75, steps: 16},
		{dx: 37, dy: -53, steps: 17},
		{dx: -1, dy: 1, steps: 10},
		{dx: 400, dy: -400, steps: 100},
	}
	for _, tc := range vectors {
		steps := PlanRelativeSteps(tc.dx, tc.dy, tc.steps)
		if len(steps) != tc.steps {
			t.Fatalf("len(steps)=%d, want %d", len(steps), tc.steps)
		}
		var sumX, sumY int32
		for _, s := range steps {
			sumX += s.DX
			sumY += s.DY
		}
		if sumX != tc.dx || sumY != tc.dy {
			t.Fatalf("sum=(%d,%d), want (%d,%d)", sumX, sumY, tc.dx, tc.dy)
		}
	}
}

func TestRunnerDefaultIdleCountdownMoveAndStop(t *testing.T) {
	fb := newFakeBackend()
	ctrl := newBaseController(Options{}, fb)
	instantSleep := func(ctx context.Context, _ time.Duration) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			return nil
		}
	}

	runner := NewRunner(ctrl, RunnerConfig{
		Sleep:          instantSleep,
		CountdownSlice: 500 * time.Millisecond,
	})
	defer runner.Close()

	// Default stationary check.
	if runner.Snapshot().Phase != PhaseIdle {
		t.Fatalf("runner must start idle, got %s", runner.Snapshot().Phase)
	}
	if moves, _ := fb.snapshotMoves(); len(moves) != 0 {
		t.Fatalf("expected 0 moves at startup, got %d", len(moves))
	}

	// Complete a bounded horizontal and vertical test.
	snap, err := runner.RunSync(context.Background(), MotionRequest{
		Label:        "水平右移",
		DX:           60,
		DY:           0,
		Countdown:    2 * time.Second,
		Steps:        15,
		StepInterval: 10 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("RunSync horizontal failed: %v", err)
	}
	if snap.Phase != PhaseCompleted || snap.SentDX != 60 || snap.SentDY != 0 || snap.CompletedSteps != 15 {
		t.Fatalf("unexpected horizontal snapshot: %+v", snap)
	}

	snap, err = runner.RunSync(context.Background(), MotionRequest{
		Label:        "垂直下移",
		DX:           0,
		DY:           45,
		Countdown:    1 * time.Second,
		Steps:        9,
		StepInterval: 10 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("RunSync vertical failed: %v", err)
	}
	if snap.Phase != PhaseCompleted || snap.SentDX != 0 || snap.SentDY != 45 || snap.CompletedSteps != 9 {
		t.Fatalf("unexpected vertical snapshot: %+v", snap)
	}
}

func TestRunnerCancelDuringCountdownEmitsZeroInput(t *testing.T) {
	fb := newFakeBackend()
	ctrl := newBaseController(Options{}, fb)

	enteredCountdown := make(chan struct{}, 1)
	blockingSleep := func(ctx context.Context, _ time.Duration) error {
		select {
		case enteredCountdown <- struct{}{}:
		default:
		}
		<-ctx.Done()
		return ctx.Err()
	}

	runner := NewRunner(ctrl, RunnerConfig{Sleep: blockingSleep})
	defer runner.Close()

	resCh, err := runner.Start(context.Background(), MotionRequest{
		Label:        "左移测试",
		DX:           -80,
		DY:           0,
		Countdown:    3 * time.Second,
		Steps:        20,
		StepInterval: 10 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}

	<-enteredCountdown

	// Duplicate trigger while busy must fail with ErrAlreadyRunning.
	if _, dupErr := runner.Start(context.Background(), MotionRequest{
		DX:           40,
		Countdown:    1 * time.Second,
		Steps:        10,
		StepInterval: 10 * time.Millisecond,
	}); !errors.Is(dupErr, ErrAlreadyRunning) {
		t.Fatalf("expected ErrAlreadyRunning, got %v", dupErr)
	}

	runner.Stop()
	final := <-resCh
	if final.Phase != PhaseStopped || final.SentDX != 0 || final.SentDY != 0 {
		t.Fatalf("expected stopped with 0 delta, got %+v", final)
	}
	if moves, _ := fb.snapshotMoves(); len(moves) != 0 {
		t.Fatalf("expected 0 backend moves when cancelled in countdown, got %d", len(moves))
	}
}

func TestRunnerStopMidMovement(t *testing.T) {
	fb := newFakeBackend()
	ctrl := newBaseController(Options{}, fb)

	stepGate := make(chan struct{})
	stepEntered := make(chan int, 16)
	sleepFn := func(ctx context.Context, d time.Duration) error {
		// Let countdown complete immediately; block on step interval after step 3.
		if d >= 100*time.Millisecond {
			return nil
		}
		fb.mu.Lock()
		n := len(fb.moves)
		fb.mu.Unlock()
		if n == 3 {
			stepEntered <- n
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-stepGate:
				return nil
			}
		}
		return nil
	}

	runner := NewRunner(ctrl, RunnerConfig{
		Sleep:          sleepFn,
		CountdownSlice: 500 * time.Millisecond,
	})
	defer runner.Close()

	resCh, err := runner.Start(context.Background(), MotionRequest{
		Label:        "上移测试",
		DX:           0,
		DY:           -100,
		Countdown:    1 * time.Second,
		Steps:        10,
		StepInterval: 10 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}

	<-stepEntered
	runner.Stop()
	close(stepGate)

	final := <-resCh
	if final.Phase != PhaseStopped || final.CompletedSteps != 3 || final.SentDY != -30 {
		t.Fatalf("expected stop after 3/10 steps (-30 dy), got %+v", final)
	}
	if moves, _ := fb.snapshotMoves(); len(moves) != 3 {
		t.Fatalf("expected exactly 3 backend moves, got %d", len(moves))
	}
}

func TestNativeControllerZeroInputLifecycle(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		t.Skipf("native controller not implemented for %s", runtime.GOOS)
	}
	ctrl, err := NewController(Options{})
	if err != nil {
		t.Fatalf("NewController failed on %s: %v", runtime.GOOS, err)
	}
	defer ctrl.Close()

	st := ctrl.Status()
	if st.Platform != runtime.GOOS {
		t.Fatalf("Platform = %q, want %q", st.Platform, runtime.GOOS)
	}
	if st.State != StateReady || st.SubmittedEvents != 0 {
		t.Fatalf("unexpected initial native status: %+v", st)
	}
	// Zero delta must never post any OS mouse event.
	if err := ctrl.MoveRelative(0, 0); err != nil {
		t.Fatalf("MoveRelative(0,0) failed: %v", err)
	}
	if err := ctrl.Stop(); err != nil {
		t.Fatalf("Stop failed: %v", err)
	}
	if ctrl.Status().State != StateStopped {
		t.Fatalf("expected StateStopped after Stop")
	}
	if err := ctrl.Resume(); err != nil {
		t.Fatalf("Resume failed: %v", err)
	}
	if err := ctrl.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	if ctrl.Status().State != StateClosed {
		t.Fatalf("expected StateClosed after Close")
	}
}
