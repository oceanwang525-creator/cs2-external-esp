package mousectl

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync"
	"time"
)

const (
	// MaxTotalDelta caps total single-run displacement on each axis.
	MaxTotalDelta int32 = 400
	// MinCountdown enforces a minimum 1-second user-visible countdown before movement starts.
	MinCountdown = 1 * time.Second
	// MaxCountdown caps the countdown duration.
	MaxCountdown = 30 * time.Second
	// MaxSteps caps the number of discrete steps in one bounded movement.
	MaxSteps = 100
	// MinStepInterval is the minimum interval between consecutive steps.
	MinStepInterval = 5 * time.Millisecond
	// MaxStepInterval is the maximum interval between consecutive steps.
	MaxStepInterval = 100 * time.Millisecond
)

// Phase describes the current stage of a bounded user-triggered motion run.
type Phase string

const (
	PhaseIdle      Phase = "idle"
	PhaseCountdown Phase = "countdown"
	PhaseMoving    Phase = "moving"
	PhaseCompleted Phase = "completed"
	PhaseStopped   Phase = "stopped"
	PhaseFailed    Phase = "failed"
)

// StepDelta is one discrete relative displacement step.
type StepDelta struct {
	DX int32
	DY int32
}

// PlanRelativeSteps splits a finite (totalDX, totalDY) across steps using cumulative rounding
// so the sum of all steps equals (totalDX, totalDY) with zero drift.
func PlanRelativeSteps(totalDX, totalDY int32, steps int) []StepDelta {
	if steps <= 0 {
		return nil
	}
	plan := make([]StepDelta, steps)
	var sentX, sentY int32
	for i := 1; i <= steps; i++ {
		nextX := int32(math.Round(float64(totalDX) * float64(i) / float64(steps)))
		nextY := int32(math.Round(float64(totalDY) * float64(i) / float64(steps)))
		plan[i-1] = StepDelta{
			DX: nextX - sentX,
			DY: nextY - sentY,
		}
		sentX = nextX
		sentY = nextY
	}
	return plan
}

// MotionRequest defines a single bounded relative displacement run triggered explicitly by the user.
type MotionRequest struct {
	Label        string
	DX           int32
	DY           int32
	Countdown    time.Duration
	Steps        int
	StepInterval time.Duration
	// OnCountdownEnd runs once immediately after countdown finishes and before step 1.
	// Returning a non-nil error aborts before any mouse movement is sent.
	OnCountdownEnd func() error
	// StepGuard runs before each step; returning an error aborts remaining steps immediately.
	StepGuard func(stepIndex int) error
}

// Validate checks that a MotionRequest satisfies finite displacement, countdown, and step bounds.
func (r MotionRequest) Validate() error {
	if r.DX == 0 && r.DY == 0 {
		return errors.New("测试相对位移 dx 和 dy 不能同时为 0")
	}
	if r.DX < -MaxTotalDelta || r.DX > MaxTotalDelta || r.DY < -MaxTotalDelta || r.DY > MaxTotalDelta {
		return fmt.Errorf("单次测试位移需在 -%d…%d 范围内 (当前 dx=%d, dy=%d)", MaxTotalDelta, MaxTotalDelta, r.DX, r.DY)
	}
	if r.Countdown < MinCountdown || r.Countdown > MaxCountdown {
		return fmt.Errorf("倒计时需在 %s…%s 范围内 (当前 %s)", MinCountdown, MaxCountdown, r.Countdown)
	}
	if r.Steps < 1 || r.Steps > MaxSteps {
		return fmt.Errorf("步数需在 1…%d 范围内 (当前 %d)", MaxSteps, r.Steps)
	}
	if r.StepInterval < MinStepInterval || r.StepInterval > MaxStepInterval {
		return fmt.Errorf("单步间隔需在 %s…%s 范围内 (当前 %s)", MinStepInterval, MaxStepInterval, r.StepInterval)
	}
	return nil
}

// RunnerSnapshot captures the live state of a Runner for UI or CLI reporting.
type RunnerSnapshot struct {
	Phase            Phase
	Label            string
	TargetDX         int32
	TargetDY         int32
	SentDX           int32
	SentDY           int32
	CompletedSteps   int
	TotalSteps       int
	RemainingSeconds float64
	Message          string
	LastError        string
}

// Busy reports whether a countdown or movement is currently in progress.
func (s RunnerSnapshot) Busy() bool {
	return s.Phase == PhaseCountdown || s.Phase == PhaseMoving
}

// SleepFunc waits for d or returns ctx.Err() if cancelled early.
type SleepFunc func(ctx context.Context, d time.Duration) error

func defaultSleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			return nil
		}
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// Runner coordinates user-triggered countdown, bounded relative movement, and immediate Stop/Close.
// On creation, Runner is strictly idle and never triggers movement automatically.
type Runner struct {
	mu             sync.Mutex
	ctrl           Controller
	sleep          SleepFunc
	countdownSlice time.Duration
	onChange       func(RunnerSnapshot)
	snap           RunnerSnapshot
	cancelActive   context.CancelFunc
	doneCh         chan struct{}
	closed         bool
	unhookStop     func()
}

// RunnerConfig customizes timing and state-change callbacks for Runner.
type RunnerConfig struct {
	Sleep          SleepFunc
	CountdownSlice time.Duration
	OnChange       func(RunnerSnapshot)
}

// NewRunner wraps a Controller in a stationary, user-triggered bounded motion coordinator.
func NewRunner(ctrl Controller, cfg RunnerConfig) *Runner {
	sleepFn := cfg.Sleep
	if sleepFn == nil {
		sleepFn = defaultSleep
	}
	slice := cfg.CountdownSlice
	if slice <= 0 {
		slice = 250 * time.Millisecond
	}
	r := &Runner{
		ctrl:           ctrl,
		sleep:          sleepFn,
		countdownSlice: slice,
		onChange:       cfg.OnChange,
		snap: RunnerSnapshot{
			Phase:   PhaseIdle,
			Message: "静止待命（默认不发送任何鼠标输入）",
		},
	}
	if bc, ok := ctrl.(*baseController); ok {
		r.unhookStop = bc.registerStopHook(r.cancelCurrentFromHook)
	}
	return r
}

func (r *Runner) cancelCurrentFromHook() {
	r.mu.Lock()
	cancel := r.cancelActive
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// Snapshot returns the current state of the runner.
func (r *Runner) Snapshot() RunnerSnapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.snap
}

func (r *Runner) update(mutator func(*RunnerSnapshot)) RunnerSnapshot {
	r.mu.Lock()
	mutator(&r.snap)
	snap := r.snap
	cb := r.onChange
	r.mu.Unlock()
	if cb != nil {
		cb(snap)
	}
	return snap
}

// Start asynchronously launches a validated bounded motion sequence after ensuring no run is active.
func (r *Runner) Start(parent context.Context, req MotionRequest) (<-chan RunnerSnapshot, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}

	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil, ErrClosed
	}
	if r.snap.Busy() {
		r.mu.Unlock()
		return nil, ErrAlreadyRunning
	}
	if err := r.ctrl.Resume(); err != nil {
		r.mu.Unlock()
		return nil, err
	}

	runCtx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	resultCh := make(chan RunnerSnapshot, 1)
	r.cancelActive = cancel
	r.doneCh = done
	label := req.Label
	if label == "" {
		label = fmt.Sprintf("dx=%d, dy=%d", req.DX, req.DY)
	}
	r.snap = RunnerSnapshot{
		Phase:            PhaseCountdown,
		Label:            label,
		TargetDX:         req.DX,
		TargetDY:         req.DY,
		TotalSteps:       req.Steps,
		RemainingSeconds: req.Countdown.Seconds(),
		Message:          fmt.Sprintf("倒计时 %.1f 秒后发送 %s（可随时停止）", req.Countdown.Seconds(), label),
	}
	initial := r.snap
	cb := r.onChange
	r.mu.Unlock()

	if cb != nil {
		cb(initial)
	}

	go func() {
		defer close(done)
		final := r.execute(runCtx, req, label)
		r.mu.Lock()
		if r.doneCh == done {
			r.cancelActive = nil
			r.doneCh = nil
		}
		r.mu.Unlock()
		cancel()
		resultCh <- final
		close(resultCh)
	}()

	return resultCh, nil
}

// RunSync executes a bounded motion request synchronously and returns the terminal snapshot.
func (r *Runner) RunSync(ctx context.Context, req MotionRequest) (RunnerSnapshot, error) {
	ch, err := r.Start(ctx, req)
	if err != nil {
		return r.Snapshot(), err
	}
	snap := <-ch
	switch snap.Phase {
	case PhaseCompleted:
		return snap, nil
	case PhaseStopped:
		return snap, ErrStopped
	default:
		if snap.LastError != "" {
			return snap, errors.New(snap.LastError)
		}
		return snap, errors.New(snap.Message)
	}
}

func (r *Runner) execute(ctx context.Context, req MotionRequest, label string) RunnerSnapshot {
	remaining := req.Countdown
	for remaining > 0 {
		wait := r.countdownSlice
		if wait > remaining {
			wait = remaining
		}
		if err := r.sleep(ctx, wait); err != nil {
			_ = r.ctrl.Stop()
			return r.update(func(s *RunnerSnapshot) {
				s.Phase = PhaseStopped
				s.RemainingSeconds = 0
				s.Message = fmt.Sprintf("倒计时已取消，未发送任何位移（已提交 dx=0, dy=0）")
				s.LastError = ""
			})
		}
		remaining -= wait
		remSec := math.Max(0, remaining.Seconds())
		r.update(func(s *RunnerSnapshot) {
			s.RemainingSeconds = remSec
			s.Message = fmt.Sprintf("倒计时 %.1f 秒后发送 %s（可随时停止）", remSec, label)
		})
	}

	if req.OnCountdownEnd != nil {
		if err := req.OnCountdownEnd(); err != nil {
			return r.update(func(s *RunnerSnapshot) {
				s.Phase = PhaseFailed
				s.RemainingSeconds = 0
				s.LastError = err.Error()
				s.Message = "测试启动前检查未通过：" + err.Error()
			})
		}
	}

	steps := PlanRelativeSteps(req.DX, req.DY, req.Steps)
	r.update(func(s *RunnerSnapshot) {
		s.Phase = PhaseMoving
		s.RemainingSeconds = 0
		s.Message = fmt.Sprintf("正在发送 %s：第 0/%d 步", label, len(steps))
	})

	var sentX, sentY int32
	for i, step := range steps {
		select {
		case <-ctx.Done():
			_ = r.ctrl.Stop()
			return r.update(func(s *RunnerSnapshot) {
				s.Phase = PhaseStopped
				s.SentDX = sentX
				s.SentDY = sentY
				s.CompletedSteps = i
				s.Message = fmt.Sprintf("已中途停止：完成 %d/%d 步，已提交 dx=%d, dy=%d", i, len(steps), sentX, sentY)
				s.LastError = ""
			})
		default:
		}

		if req.StepGuard != nil {
			if err := req.StepGuard(i); err != nil {
				_ = r.ctrl.Stop()
				return r.update(func(s *RunnerSnapshot) {
					s.Phase = PhaseFailed
					s.SentDX = sentX
					s.SentDY = sentY
					s.CompletedSteps = i
					s.LastError = err.Error()
					s.Message = fmt.Sprintf("已保护性中止（第 %d/%d 步，已提交 dx=%d, dy=%d）：%s", i, len(steps), sentX, sentY, err.Error())
				})
			}
		}

		if err := r.ctrl.MoveRelative(step.DX, step.DY); err != nil {
			if errors.Is(err, ErrStopped) || ctx.Err() != nil {
				return r.update(func(s *RunnerSnapshot) {
					s.Phase = PhaseStopped
					s.SentDX = sentX
					s.SentDY = sentY
					s.CompletedSteps = i
					s.Message = fmt.Sprintf("已停止：完成 %d/%d 步，已提交 dx=%d, dy=%d", i, len(steps), sentX, sentY)
					s.LastError = ""
				})
			}
			return r.update(func(s *RunnerSnapshot) {
				s.Phase = PhaseFailed
				s.SentDX = sentX
				s.SentDY = sentY
				s.CompletedSteps = i
				s.LastError = err.Error()
				s.Message = fmt.Sprintf("发送失败（第 %d/%d 步，已提交 dx=%d, dy=%d）：%s", i+1, len(steps), sentX, sentY, err.Error())
			})
		}

		sentX += step.DX
		sentY += step.DY
		completed := i + 1
		r.update(func(s *RunnerSnapshot) {
			s.SentDX = sentX
			s.SentDY = sentY
			s.CompletedSteps = completed
			s.Message = fmt.Sprintf("正在发送 %s：第 %d/%d 步（累计 dx=%d, dy=%d）", label, completed, len(steps), sentX, sentY)
		})

		if completed < len(steps) {
			if err := r.sleep(ctx, req.StepInterval); err != nil {
				_ = r.ctrl.Stop()
				return r.update(func(s *RunnerSnapshot) {
					s.Phase = PhaseStopped
					s.SentDX = sentX
					s.SentDY = sentY
					s.CompletedSteps = completed
					s.Message = fmt.Sprintf("已停止：完成 %d/%d 步，已提交 dx=%d, dy=%d", completed, len(steps), sentX, sentY)
					s.LastError = ""
				})
			}
		}
	}

	return r.update(func(s *RunnerSnapshot) {
		s.Phase = PhaseCompleted
		s.SentDX = sentX
		s.SentDY = sentY
		s.CompletedSteps = len(steps)
		s.LastError = ""
		s.Message = fmt.Sprintf("已完成 %s：共 %d 步，累计提交 dx=%d, dy=%d", label, len(steps), sentX, sentY)
	})
}

// Stop cancels any active countdown or movement immediately and halts the underlying controller.
func (r *Runner) Stop() {
	r.mu.Lock()
	cancel := r.cancelActive
	done := r.doneCh
	busy := r.snap.Busy()
	r.mu.Unlock()

	_ = r.ctrl.Stop()
	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	} else if !busy {
		r.update(func(s *RunnerSnapshot) {
			s.Phase = PhaseStopped
			s.RemainingSeconds = 0
			s.Message = "已保持停止状态（未发送任何位移）"
			s.LastError = ""
		})
	}
}

// Close stops any active run and releases the underlying controller's platform resources.
func (r *Runner) Close() error {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil
	}
	r.closed = true
	unhook := r.unhookStop
	r.unhookStop = nil
	r.mu.Unlock()

	if unhook != nil {
		unhook()
	}
	r.Stop()
	return r.ctrl.Close()
}
