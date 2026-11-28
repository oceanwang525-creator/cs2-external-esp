package mousectl

import (
	"errors"
	"fmt"
	"sync"
)

// DefaultMaxStepDelta is the default per-call |dx| and |dy| limit accepted by MoveRelative.
const DefaultMaxStepDelta int32 = 400

// State represents the lifecycle state of a mouse controller.
type State string

const (
	// StateReady indicates the controller is initialized, stationary, and ready for explicit MoveRelative calls.
	StateReady State = "ready"
	// StateStopped indicates Stop() was invoked; MoveRelative calls are rejected until Resume() is called.
	StateStopped State = "stopped"
	// StateClosed indicates Close() released underlying platform resources permanently.
	StateClosed State = "closed"
)

var (
	// ErrClosed is returned when an operation is attempted after Close().
	ErrClosed = errors.New("鼠标控制器已释放关闭")
	// ErrStopped is returned when MoveRelative is called while the controller is in StateStopped.
	ErrStopped = errors.New("鼠标控制器已处于停止状态")
	// ErrDeltaOutOfRange is returned when |dx| or |dy| exceeds MaxStepDelta.
	ErrDeltaOutOfRange = errors.New("单步相对位移超出安全上限")
	// ErrPermissionDenied is returned when the OS denies or blocks synthetic mouse input.
	ErrPermissionDenied = errors.New("当前进程环境缺少鼠标输入发送权限或被系统隔离拦截")
	// ErrAlreadyRunning is returned when a bounded motion sequence is triggered while another is active.
	ErrAlreadyRunning = errors.New("已有位移测试正在运行，请勿重复触发")
	// ErrUnsupportedPlatform is returned on platforms without a native mouse backend.
	ErrUnsupportedPlatform = errors.New("当前平台暂未提供原生鼠标控制实现")
)

// Options configures a platform mouse controller.
type Options struct {
	// MaxStepDelta caps |dx| and |dy| per MoveRelative call (defaults to DefaultMaxStepDelta when <= 0).
	MaxStepDelta int32
	// NoCoalesce sets MOUSEEVENTF_MOVE_NOCOALESCE on Windows SendInput so intermediate relative deltas are not coalesced.
	NoCoalesce bool
	// Tap selects the macOS Quartz event tap location: "hid" (default), "session", or "annotated".
	Tap string
}

func (o Options) normalized() Options {
	if o.MaxStepDelta <= 0 {
		o.MaxStepDelta = DefaultMaxStepDelta
	}
	if o.Tap == "" {
		o.Tap = "hid"
	}
	return o
}

// Status snapshots the controller's platform backend, permission diagnostics, lifecycle state, and counters.
type Status struct {
	Platform        string `json:"platform"`
	Backend         string `json:"backend"`
	State           State  `json:"state"`
	Permitted       bool   `json:"permitted"`
	PermissionNote  string `json:"permission_note"`
	ProcessElevated bool   `json:"process_elevated"`
	IntegrityLabel  string `json:"integrity_label"`
	ParentProcess   string `json:"parent_process"`
	SubmittedEvents uint64 `json:"submitted_events"`
	TotalDX         int64  `json:"total_dx"`
	TotalDY         int64  `json:"total_dy"`
	StoppedCount    uint64 `json:"stopped_count"`
	LastError       string `json:"last_error,omitempty"`
}

// Controller defines the unified cross-platform mouse control interface shared by Windows and macOS viewers.
// Implementations stay completely stationary until MoveRelative is explicitly invoked.
type Controller interface {
	// MoveRelative submits a bounded relative cursor/camera displacement (dx, dy).
	// Passing (0, 0) while ready is a safe no-op that sends no OS event.
	MoveRelative(dx, dy int32) error

	// Status inspects current platform readiness, permissions, state, and cumulative counters without sending input.
	Status() Status

	// Stop immediately halts further relative movement and cancels any attached active sequence.
	Stop() error

	// Resume transitions a stopped controller back to StateReady. Returns ErrClosed if already closed.
	Resume() error

	// Close stops the controller and releases all platform handles/resources (idempotent).
	Close() error
}

// platformBackend is implemented by each OS file (mouse_windows.go, mouse_darwin.go, mouse_other.go).
type platformBackend interface {
	platformName() string
	backendName() string
	inspectPermission() (permitted bool, note string, elevated bool, integrity string, parent string)
	moveRelative(dx, dy int32) error
	closeResources() error
}

// baseController provides consistent locking, bounds validation, state transitions, and stop hooks across platforms.
type baseController struct {
	mu           sync.Mutex
	opts         Options
	backend      platformBackend
	state        State
	submitted    uint64
	totalDX      int64
	totalDY      int64
	stoppedCount uint64
	lastErr      string
	stopHooks    map[uint64]func()
	nextHookID   uint64
}

func newBaseController(opts Options, backend platformBackend) *baseController {
	return &baseController{
		opts:      opts.normalized(),
		backend:   backend,
		state:     StateReady,
		stopHooks: make(map[uint64]func()),
	}
}

// NewController constructs the native mouse controller for the current OS (Windows SendInput or macOS CGEvent).
func NewController(opts Options) (Controller, error) {
	opts = opts.normalized()
	backend, err := newPlatformBackend(opts)
	if err != nil {
		return nil, err
	}
	return newBaseController(opts, backend), nil
}

func (c *baseController) registerStopHook(fn func()) func() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.nextHookID++
	id := c.nextHookID
	c.stopHooks[id] = fn
	return func() {
		c.mu.Lock()
		delete(c.stopHooks, id)
		c.mu.Unlock()
	}
}

func (c *baseController) MoveRelative(dx, dy int32) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	switch c.state {
	case StateClosed:
		return ErrClosed
	case StateStopped:
		return ErrStopped
	}

	limit := c.opts.MaxStepDelta
	if dx < -limit || dx > limit || dy < -limit || dy > limit {
		err := fmt.Errorf("%w: dx=%d, dy=%d (上限 ±%d)", ErrDeltaOutOfRange, dx, dy, limit)
		c.lastErr = err.Error()
		return err
	}

	if dx == 0 && dy == 0 {
		return nil
	}

	if err := c.backend.moveRelative(dx, dy); err != nil {
		c.lastErr = err.Error()
		return err
	}

	c.submitted++
	c.totalDX += int64(dx)
	c.totalDY += int64(dy)
	c.lastErr = ""
	return nil
}

func (c *baseController) Status() Status {
	c.mu.Lock()
	state := c.state
	submitted := c.submitted
	totalDX := c.totalDX
	totalDY := c.totalDY
	stoppedCount := c.stoppedCount
	lastErr := c.lastErr
	backend := c.backend
	c.mu.Unlock()

	permitted, note, elevated, integrity, parent := backend.inspectPermission()
	return Status{
		Platform:        backend.platformName(),
		Backend:         backend.backendName(),
		State:           state,
		Permitted:       permitted,
		PermissionNote:  note,
		ProcessElevated: elevated,
		IntegrityLabel:  integrity,
		ParentProcess:   parent,
		SubmittedEvents: submitted,
		TotalDX:         totalDX,
		TotalDY:         totalDY,
		StoppedCount:    stoppedCount,
		LastError:       lastErr,
	}
}

func (c *baseController) Stop() error {
	c.mu.Lock()
	if c.state == StateClosed {
		c.mu.Unlock()
		return nil
	}
	c.state = StateStopped
	c.stoppedCount++
	hooks := make([]func(), 0, len(c.stopHooks))
	for _, fn := range c.stopHooks {
		hooks = append(hooks, fn)
	}
	c.mu.Unlock()

	for _, fn := range hooks {
		fn()
	}
	return nil
}

func (c *baseController) Resume() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.state == StateClosed {
		return ErrClosed
	}
	c.state = StateReady
	c.lastErr = ""
	return nil
}

func (c *baseController) Close() error {
	c.mu.Lock()
	if c.state == StateClosed {
		c.mu.Unlock()
		return nil
	}
	c.state = StateClosed
	hooks := make([]func(), 0, len(c.stopHooks))
	for _, fn := range c.stopHooks {
		hooks = append(hooks, fn)
	}
	c.stopHooks = nil
	backend := c.backend
	c.mu.Unlock()

	for _, fn := range hooks {
		fn()
	}
	return backend.closeResources()
}
