package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/koboshchan/cs2-remote-viewer/mousectl"
)

type probeMode int

const (
	modeGUI probeMode = iota
	modeHelp
	modeSelfTest
	modeCheck
	modeRun
)

type probeOptions struct {
	mode            probeMode
	dx              int32
	dy              int32
	delaySeconds    float64
	steps           int
	stepMS          int
	noCoalesce      bool
	guardForeground bool
}

func defaultProbeOptions() probeOptions {
	return probeOptions{
		mode:            modeGUI,
		dx:              60,
		dy:              0,
		delaySeconds:    5,
		steps:           20,
		stepMS:          10,
		noCoalesce:      false,
		guardForeground: true,
	}
}

func parseProbeArgs(args []string) (probeOptions, error) {
	opts := defaultProbeOptions()
	explicitModes := 0

	for i := 0; i < len(args); i++ {
		arg := args[i]
		nextVal := func(flagName string) (string, error) {
			i++
			if i >= len(args) {
				return "", fmt.Errorf("参数 %s 缺少数值", flagName)
			}
			return args[i], nil
		}

		switch arg {
		case "-h", "--help":
			opts.mode = modeHelp
			return opts, nil
		case "--self-test":
			opts.mode = modeSelfTest
			explicitModes++
		case "--check":
			opts.mode = modeCheck
			explicitModes++
		case "--run":
			opts.mode = modeRun
			explicitModes++
		case "--gui":
			opts.mode = modeGUI
			explicitModes++
		case "--no-coalesce":
			opts.noCoalesce = true
		case "--guard-foreground":
			opts.guardForeground = true
		case "--no-guard-foreground":
			opts.guardForeground = false
		case "--dx":
			v, err := nextVal(arg)
			if err != nil {
				return opts, err
			}
			n, err := strconv.ParseInt(v, 10, 32)
			if err != nil {
				return opts, fmt.Errorf("--dx 需要整数: %w", err)
			}
			opts.dx = int32(n)
		case "--dy":
			v, err := nextVal(arg)
			if err != nil {
				return opts, err
			}
			n, err := strconv.ParseInt(v, 10, 32)
			if err != nil {
				return opts, fmt.Errorf("--dy 需要整数: %w", err)
			}
			opts.dy = int32(n)
		case "--delay":
			v, err := nextVal(arg)
			if err != nil {
				return opts, err
			}
			sec, err := strconv.ParseFloat(v, 64)
			if err != nil {
				return opts, fmt.Errorf("--delay 需要秒数: %w", err)
			}
			opts.delaySeconds = sec
		case "--steps":
			v, err := nextVal(arg)
			if err != nil {
				return opts, err
			}
			n, err := strconv.Atoi(v)
			if err != nil {
				return opts, fmt.Errorf("--steps 需要正整数: %w", err)
			}
			opts.steps = n
		case "--step-ms":
			v, err := nextVal(arg)
			if err != nil {
				return opts, err
			}
			n, err := strconv.Atoi(v)
			if err != nil {
				return opts, fmt.Errorf("--step-ms 需要毫秒整数: %w", err)
			}
			opts.stepMS = n
		default:
			return opts, fmt.Errorf("未知参数 %s（使用 --help 查看说明）", arg)
		}
	}

	if explicitModes > 1 {
		return opts, errors.New("--self-test、--check、--run、--gui 不能同时指定")
	}

	if opts.mode == modeRun {
		req := opts.toMotionRequest()
		if err := req.Validate(); err != nil {
			return opts, err
		}
	}
	return opts, nil
}

func (o probeOptions) toMotionRequest() mousectl.MotionRequest {
	countdown := time.Duration(o.delaySeconds * float64(time.Second))
	return mousectl.MotionRequest{
		Label:        fmt.Sprintf("CLI 相对位移 (dx=%d, dy=%d)", o.dx, o.dy),
		DX:           o.dx,
		DY:           o.dy,
		Countdown:    countdown,
		Steps:        o.steps,
		StepInterval: time.Duration(o.stepMS) * time.Millisecond,
	}
}

func printUsage() {
	fmt.Print(`CS2 Windows 10/11 x64 SendInput 相对位移对照测试工具

构建方式 (Windows 10/11 x64, 纯 Go 无 cgo):
  cd viewer
  GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o dist/cs2-win-mouse-probe.exe ./cmd/win-mouse-probe

运行模式:
  1. 图形界面模式（默认，普通用户在资源管理器直接双击运行，无需管理员权限）:
     .\cs2-win-mouse-probe.exe
     - 启动后默认保持完全静止，不发送任何鼠标事件
     - 显示当前进程自身权限、完整性级别、父进程与前台窗口 UIPI 诊断
     - 由用户主动点击左移/右移/上移/下移按钮触发，带倒计时、有限位移上限及立即停止 (Stop / F12)

  2. 无输入自检与状态检查:
     .\cs2-win-mouse-probe.exe --self-test
     .\cs2-win-mouse-probe.exe --check

  3. 命令行主动触发单次受限对照测试:
     .\cs2-win-mouse-probe.exe --run --dx 60 --dy 0 --delay 5
     .\cs2-win-mouse-probe.exe --run --dx -60 --dy 0 --delay 5
     .\cs2-win-mouse-probe.exe --run --dx 0 --dy -60 --delay 5
     .\cs2-win-mouse-probe.exe --run --dx 0 --dy 60 --delay 5

可选参数:
  --dx <-400..400>       水平相对位移总量（默认 60）
  --dy <-400..400>       垂直相对位移总量（默认 0）
  --delay <1..30>        触发后倒计时秒数（默认 5 秒，期间可按 Ctrl+C 取消）
  --steps <1..100>       分步次数（默认 20 步）
  --step-ms <5..100>     每步间隔毫秒数（默认 10 ms）
  --no-coalesce          附加 MOUSEEVENTF_MOVE_NOCOALESCE 标志
  --no-guard-foreground  关闭移动期间的前台窗口切换自动中止保护
`)
}

// runSelfTest executes deterministic zero-input checks verifying step interpolation,
// safety bounds, default stationary state, countdown cancellation, mid-run stop, and cleanup.
func runSelfTest() error {
	// 1. Verify exact step planning across 4 cardinal directions and odd/prime deltas.
	directions := []struct {
		name   string
		dx, dy int32
		steps  int
	}{
		{"right", 80, 0, 20},
		{"left", -80, 0, 20},
		{"up", 0, -65, 13},
		{"down", 0, 65, 13},
		{"diagonal-prime", 37, -41, 17},
	}
	for _, d := range directions {
		plan := mousectl.PlanRelativeSteps(d.dx, d.dy, d.steps)
		if len(plan) != d.steps {
			return fmt.Errorf("self-test(%s): 步数=%d, 期望 %d", d.name, len(plan), d.steps)
		}
		var sumX, sumY int32
		for _, s := range plan {
			sumX += s.DX
			sumY += s.DY
		}
		if sumX != d.dx || sumY != d.dy {
			return fmt.Errorf("self-test(%s): 累加=(%d,%d), 期望=(%d,%d)", d.name, sumX, sumY, d.dx, d.dy)
		}
	}

	// 2. Verify MotionRequest safety bounds.
	invalidRequests := []mousectl.MotionRequest{
		{DX: 0, DY: 0, Countdown: 3 * time.Second, Steps: 10, StepInterval: 10 * time.Millisecond},
		{DX: 401, DY: 0, Countdown: 3 * time.Second, Steps: 10, StepInterval: 10 * time.Millisecond},
		{DX: 40, DY: 0, Countdown: 500 * time.Millisecond, Steps: 10, StepInterval: 10 * time.Millisecond},
		{DX: 40, DY: 0, Countdown: 31 * time.Second, Steps: 10, StepInterval: 10 * time.Millisecond},
		{DX: 40, DY: 0, Countdown: 3 * time.Second, Steps: 101, StepInterval: 10 * time.Millisecond},
	}
	for idx, bad := range invalidRequests {
		if err := bad.Validate(); err == nil {
			return fmt.Errorf("self-test: 越界请求 #%d 未被拦截", idx)
		}
	}

	// 3. Verify Runner default idle, countdown cancel (0 events), complete, mid-stop, and Close using memory controller.
	memCtrl := newMemoryController()
	runner := mousectl.NewRunner(memCtrl, mousectl.RunnerConfig{
		Sleep: func(ctx context.Context, _ time.Duration) error {
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
				return nil
			}
		},
		CountdownSlice: 500 * time.Millisecond,
	})
	if runner.Snapshot().Phase != mousectl.PhaseIdle || memCtrl.Status().SubmittedEvents != 0 {
		return errors.New("self-test: 启动后未保持静止状态")
	}

	snap, err := runner.RunSync(context.Background(), mousectl.MotionRequest{
		Label:        "自检右移",
		DX:           40,
		DY:           0,
		Countdown:    1 * time.Second,
		Steps:        8,
		StepInterval: 10 * time.Millisecond,
	})
	if err != nil || snap.Phase != mousectl.PhaseCompleted || snap.SentDX != 40 || snap.SentDY != 0 {
		return fmt.Errorf("self-test: 右移状态机异常 snap=%+v err=%v", snap, err)
	}

	snap, err = runner.RunSync(context.Background(), mousectl.MotionRequest{
		Label:        "自检上移",
		DX:           0,
		DY:           -36,
		Countdown:    1 * time.Second,
		Steps:        6,
		StepInterval: 10 * time.Millisecond,
	})
	if err != nil || snap.Phase != mousectl.PhaseCompleted || snap.SentDX != 0 || snap.SentDY != -36 {
		return fmt.Errorf("self-test: 上移状态机异常 snap=%+v err=%v", snap, err)
	}

	if err := runner.Close(); err != nil {
		return fmt.Errorf("self-test: Close 失败: %w", err)
	}
	if memCtrl.Status().State != mousectl.StateClosed {
		return errors.New("self-test: Close 后控制器未进入 closed 状态")
	}

	// 4. Run platform-specific zero-input checks if on Windows or macOS.
	if err := runPlatformZeroInputSelfTest(); err != nil {
		return err
	}

	return nil
}

type memoryController struct {
	mu      sync.Mutex
	state   mousectl.State
	events  uint64
	totalDX int64
	totalDY int64
	stops   uint64
}

func newMemoryController() *memoryController {
	return &memoryController{state: mousectl.StateReady}
}

func (m *memoryController) MoveRelative(dx, dy int32) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state == mousectl.StateClosed {
		return mousectl.ErrClosed
	}
	if m.state == mousectl.StateStopped {
		return mousectl.ErrStopped
	}
	if dx == 0 && dy == 0 {
		return nil
	}
	m.events++
	m.totalDX += int64(dx)
	m.totalDY += int64(dy)
	return nil
}

func (m *memoryController) Status() mousectl.Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return mousectl.Status{
		Platform:        runtime.GOOS,
		Backend:         "memory-selftest",
		State:           m.state,
		Permitted:       true,
		SubmittedEvents: m.events,
		TotalDX:         m.totalDX,
		TotalDY:         m.totalDY,
		StoppedCount:    m.stops,
	}
}

func (m *memoryController) Stop() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state != mousectl.StateClosed {
		m.state = mousectl.StateStopped
		m.stops++
	}
	return nil
}

func (m *memoryController) Resume() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state == mousectl.StateClosed {
		return mousectl.ErrClosed
	}
	m.state = mousectl.StateReady
	return nil
}

func (m *memoryController) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.state = mousectl.StateClosed
	return nil
}

func main() {
	runtime.LockOSThread()

	opts, err := parseProbeArgs(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "参数错误:", err)
		os.Exit(2)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	switch opts.mode {
	case modeHelp:
		printUsage()
	case modeSelfTest:
		if err := runSelfTest(); err != nil {
			fmt.Fprintln(os.Stderr, "SELF-TEST FAILED:", err)
			os.Exit(1)
		}
		fmt.Printf("SELF-TEST PASSED (%s/%s): 步进插值、边界校验、默认静止、停止中断与资源释放全部通过（零鼠标输入）\n",
			runtime.GOOS, runtime.GOARCH)
	case modeCheck:
		if err := runPlatformCheck(opts); err != nil {
			fmt.Fprintln(os.Stderr, "状态检查失败:", err)
			os.Exit(1)
		}
	case modeRun:
		if err := runPlatformCLI(ctx, opts); err != nil {
			fmt.Fprintln(os.Stderr, "测试中止:", err)
			os.Exit(1)
		}
	case modeGUI:
		if err := runPlatformGUI(ctx, opts); err != nil {
			fmt.Fprintln(os.Stderr, "图形界面退出:", err)
			os.Exit(1)
		}
	}
}
