//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/koboshchan/cs2-remote-viewer/mousectl"
	"golang.org/x/sys/windows"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	comctl32 = windows.NewLazySystemDLL("comctl32.dll")

	pRegisterClassExW              = user32.NewProc("RegisterClassExW")
	pCreateWindowExW               = user32.NewProc("CreateWindowExW")
	pDefWindowProcW                = user32.NewProc("DefWindowProcW")
	pDestroyWindow                 = user32.NewProc("DestroyWindow")
	pShowWindow                    = user32.NewProc("ShowWindow")
	pPeekMessageW                  = user32.NewProc("PeekMessageW")
	pTranslateMessage              = user32.NewProc("TranslateMessage")
	pDispatchMessageW              = user32.NewProc("DispatchMessageW")
	pPostMessageW                  = user32.NewProc("PostMessageW")
	pSendMessageW                  = user32.NewProc("SendMessageW")
	pSetWindowTextW                = user32.NewProc("SetWindowTextW")
	pGetWindowTextW                = user32.NewProc("GetWindowTextW")
	pGetWindowTextLengthW          = user32.NewProc("GetWindowTextLengthW")
	pEnableWindow                  = user32.NewProc("EnableWindow")
	pIsDialogMessageW              = user32.NewProc("IsDialogMessageW")
	pRegisterHotKey                = user32.NewProc("RegisterHotKey")
	pUnregisterHotKey              = user32.NewProc("UnregisterHotKey")
	pRegisterRawInputDevices       = user32.NewProc("RegisterRawInputDevices")
	pGetRawInputData               = user32.NewProc("GetRawInputData")
	pSetProcessDPIAware            = user32.NewProc("SetProcessDPIAware")
	pSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	pLoadCursorW                   = user32.NewProc("LoadCursorW")

	pGetStockObject       = gdi32.NewProc("GetStockObject")
	pGetModuleHandleW     = kernel32.NewProc("GetModuleHandleW")
	pInitCommonControlsEx = comctl32.NewProc("InitCommonControlsEx")
)

const (
	wsChild        = 0x40000000
	wsVisible      = 0x10000000
	wsBorder       = 0x00800000
	wsTabStop      = 0x00010000
	wsCaption      = 0x00C00000
	wsSysMenu      = 0x00080000
	wsMinimizeBox  = 0x00020000
	wsVScroll      = 0x00200000
	esAutoHScroll  = 0x0080
	bsPushButton   = 0x0000
	bsAutoCheckBox = 0x0003
	lbsNoSel       = 0x4000

	bmGetCheck     = 0x00F0
	bmSetCheck     = 0x00F1
	lbAddString    = 0x0180
	lbDeleteString = 0x0182
	lbGetCount     = 0x018B
	lbSetTopIndex  = 0x0197

	wmDestroy    = 0x0002
	wmClose      = 0x0010
	wmSetFont    = 0x0030
	wmInput      = 0x00FF
	wmCommand    = 0x0111
	wmHotkey     = 0x0312
	wmAppRefresh = 0x8001

	pmRemove       = 0x0001
	swShow         = 5
	bnClicked      = 0
	defaultGUIFont = 17
	idcArrow       = 32512

	modNoRepeat   = 0x4000
	vkF12         = 0x7B
	hotkeyStopF12 = 91

	hidUsagePageGeneric  = 0x01
	hidUsageGenericMouse = 0x02
	ridevRemove          = 0x00000001
	ridevInputSink       = 0x00000100
	ridInput             = 0x10000003
	rimTypeMouse         = 0
	mouseMoveAbsolute    = 0x01

	idDelayEdit  = 301
	idDeltaEdit  = 302
	idDurEdit    = 303
	idNoCoalesce = 304
	idGuardFG    = 305
	idMoveLeft   = 310
	idMoveRight  = 311
	idMoveUp     = 312
	idMoveDown   = 313
	idStopRun    = 314
	idRefreshEnv = 315
)

type probePoint struct {
	x, y int32
}

type probeWndClassEx struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     windows.Handle
	hIcon         windows.Handle
	hCursor       windows.Handle
	hbrBackground windows.Handle
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       windows.Handle
}

type probeMsg struct {
	hwnd     uintptr
	message  uint32
	wParam   uintptr
	lParam   uintptr
	time     uint32
	pt       probePoint
	lPrivate uint32
}

// rawInputDevice matches Win32 RAWINPUTDEVICE (16 bytes on amd64).
type rawInputDevice struct {
	usUsagePage uint16
	usUsage     uint16
	dwFlags     uint32
	hwndTarget  uintptr
}

// rawInputHeader matches Win32 RAWINPUTHEADER (24 bytes on amd64).
type rawInputHeader struct {
	dwType  uint32
	dwSize  uint32
	hDevice uintptr
	wParam  uintptr
}

// rawMouse matches Win32 RAWMOUSE (24 bytes on amd64; 2 bytes padding before ulButtons).
type rawMouse struct {
	usFlags            uint16
	_                  uint16
	ulButtons          uint32
	ulRawButtons       uint32
	lLastX             int32
	lLastY             int32
	ulExtraInformation uint32
}

func runPlatformZeroInputSelfTest() error {
	ctrl, err := mousectl.NewController(mousectl.Options{})
	if err != nil {
		return fmt.Errorf("Windows SendInput 控制器初始化失败: %w", err)
	}
	defer ctrl.Close()

	st := ctrl.Status()
	if st.Platform != "windows" || st.State != mousectl.StateReady || st.SubmittedEvents != 0 {
		return fmt.Errorf("Windows 控制器初始状态异常: %+v", st)
	}
	if err := ctrl.MoveRelative(0, 0); err != nil {
		return fmt.Errorf("MoveRelative(0,0) 失败: %w", err)
	}
	if err := ctrl.Stop(); err != nil {
		return fmt.Errorf("Stop 失败: %w", err)
	}
	if err := ctrl.Resume(); err != nil {
		return fmt.Errorf("Resume 失败: %w", err)
	}
	if err := ctrl.Close(); err != nil {
		return fmt.Errorf("Close 失败: %w", err)
	}
	return nil
}

func runPlatformCheck(opts probeOptions) error {
	ctrl, err := mousectl.NewController(mousectl.Options{NoCoalesce: opts.noCoalesce})
	if err != nil {
		return err
	}
	defer ctrl.Close()

	st := ctrl.Status()
	fg := mousectl.InspectForegroundTarget()
	cx, cy, curOK := mousectl.CursorPosition()

	fmt.Printf("平台后端:     %s (%s)\n", st.Backend, st.Platform)
	fmt.Printf("进程环境:     %s\n", st.ParentProcess)
	fmt.Printf("权限与完整性: %s (管理员提权=%v)\n", st.IntegrityLabel, st.ProcessElevated)
	fmt.Printf("发送就绪状态: %v (%s)\n", st.Permitted, st.PermissionNote)
	fmt.Printf("控制器状态:   %s (默认静止，已提交事件=%d)\n", st.State, st.SubmittedEvents)
	if curOK {
		fmt.Printf("当前光标坐标: (%d, %d)\n", cx, cy)
	}
	fmt.Printf("当前前台窗口: %s [完整性=%s, UIPI拦截=%v]\n", fg.DisplayName(), fg.IntegrityLabel, fg.UIPIBlocked)
	return nil
}

func runPlatformCLI(ctx context.Context, opts probeOptions) error {
	ctrl, err := mousectl.NewController(mousectl.Options{NoCoalesce: opts.noCoalesce})
	if err != nil {
		return err
	}
	st := ctrl.Status()
	fmt.Printf("启动环境: %s | 权限: %s | 后端: %s\n", st.ParentProcess, st.IntegrityLabel, st.Backend)
	fmt.Printf("权限诊断: %s\n", st.PermissionNote)

	var startCursorX, startCursorY int32
	var startCursorOK bool
	var lockedFG uintptr

	runner := mousectl.NewRunner(ctrl, mousectl.RunnerConfig{
		CountdownSlice: 1 * time.Second,
	})
	defer runner.Close()

	req := opts.toMotionRequest()
	req.OnCountdownEnd = func() error {
		fg := mousectl.InspectForegroundTarget()
		if fg.HWND == 0 {
			return errors.New("当前无有效前台窗口，测试已停止")
		}
		if fg.UIPIBlocked {
			return fmt.Errorf("前台窗口 %s 为更高完整性级别 (%s)，被 Windows UIPI 拦截", fg.DisplayName(), fg.IntegrityLabel)
		}
		lockedFG = fg.HWND
		startCursorX, startCursorY, startCursorOK = mousectl.CursorPosition()
		fmt.Printf("倒计时结束 -> 目标前台窗口: %s\n", fg.DisplayName())
		return nil
	}
	if opts.guardForeground {
		req.StepGuard = func(_ int) error {
			cur := mousectl.InspectForegroundTarget()
			if lockedFG != 0 && cur.HWND != lockedFG {
				return fmt.Errorf("前台窗口已切换至 %s", cur.DisplayName())
			}
			return nil
		}
	}

	fmt.Printf("将在 %.1f 秒后发送相对位移 dx=%d, dy=%d（共 %d 步，每步 %d ms，按 Ctrl+C 可随时停止）…\n",
		opts.delaySeconds, opts.dx, opts.dy, opts.steps, opts.stepMS)

	snap, runErr := runner.RunSync(ctx, req)
	endX, endY, endOK := mousectl.CursorPosition()
	cursorSummary := "光标坐标不可读"
	if startCursorOK && endOK {
		cursorSummary = fmt.Sprintf("桌面光标前后变化 ΔX=%d, ΔY=%d (%d,%d -> %d,%d)",
			endX-startCursorX, endY-startCursorY, startCursorX, startCursorY, endX, endY)
	}

	if runErr != nil {
		fmt.Printf("%s | %s\n", snap.Message, cursorSummary)
		return runErr
	}
	fmt.Printf("%s | %s\n请结合目标程序内光标或视角画面确认实际响应结果。\n", snap.Message, cursorSummary)
	return nil
}

type probeGUI struct {
	hwnd         uintptr
	envBox       uintptr
	phaseLabel   uintptr
	observeLabel uintptr
	delayEdit    uintptr
	deltaEdit    uintptr
	durEdit      uintptr
	noCoalesceCb uintptr
	guardFGCb    uintptr
	dirButtons   [4]uintptr
	stopBtn      uintptr
	refreshBtn   uintptr
	logList      uintptr

	quit          atomic.Bool
	hotkeyBound   bool
	rawRegistered bool

	mu             sync.Mutex
	ctrl           mousectl.Controller
	ctrlNoCoalesce bool
	runner         *mousectl.Runner
	latestSnap     mousectl.RunnerSnapshot
	measuring      bool
	startCursorX   int32
	startCursorY   int32
	startCursorOK  bool
	rawDX          int64
	rawDY          int64
	rawSynthCount  uint64
	rawHWCount     uint64
	pendingLogs    []string
}

var gProbeGUI *probeGUI

func enableProbeDPI() {
	// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = -4
	if pSetProcessDpiAwarenessContext.Find() == nil {
		if ok, _, _ := pSetProcessDpiAwarenessContext.Call(^uintptr(3)); ok != 0 {
			return
		}
	}
	if pSetProcessDPIAware.Find() == nil {
		pSetProcessDPIAware.Call()
	}
}

func runPlatformGUI(ctx context.Context, opts probeOptions) error {
	enableProbeDPI()
	common := struct{ Size, Classes uint32 }{8, 0x00000004}
	if pInitCommonControlsEx.Find() == nil {
		pInitCommonControlsEx.Call(uintptr(unsafe.Pointer(&common)))
	}

	ctrl, err := mousectl.NewController(mousectl.Options{NoCoalesce: opts.noCoalesce})
	if err != nil {
		return err
	}

	gui := &probeGUI{
		ctrl:           ctrl,
		ctrlNoCoalesce: opts.noCoalesce,
	}
	gui.runner = mousectl.NewRunner(ctrl, mousectl.RunnerConfig{
		CountdownSlice: 200 * time.Millisecond,
		OnChange:       gui.onRunnerUpdate,
	})
	gui.latestSnap = gui.runner.Snapshot()
	gProbeGUI = gui
	defer func() {
		gui.cleanup()
		gProbeGUI = nil
	}()

	instanceRaw, _, _ := pGetModuleHandleW.Call(0)
	className, err := windows.UTF16PtrFromString("Cs2WinMouseProbeWindow")
	if err != nil {
		return err
	}
	cursor, _, _ := pLoadCursorW.Call(0, idcArrow)
	wc := probeWndClassEx{
		cbSize:        uint32(unsafe.Sizeof(probeWndClassEx{})),
		lpfnWndProc:   syscall.NewCallback(probeWndProc),
		hInstance:     windows.Handle(instanceRaw),
		hCursor:       windows.Handle(cursor),
		hbrBackground: windows.Handle(16), // COLOR_BTNFACE + 1
		lpszClassName: className,
	}
	if atom, _, regErr := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
		return fmt.Errorf("注册窗口类失败: %v", regErr)
	}

	title, _ := windows.UTF16PtrFromString("CS2 Windows SendInput 相对位移对照测试 (普通用户 / 默认静止)")
	hwnd, _, createErr := pCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		wsCaption|wsSysMenu|wsMinimizeBox,
		140, 100, 620, 700,
		0, 0, instanceRaw, 0,
	)
	if hwnd == 0 {
		return fmt.Errorf("创建窗口失败: %v", createErr)
	}
	gui.hwnd = hwnd
	gui.buildControls(opts)

	if ok, _, _ := pRegisterHotKey.Call(hwnd, hotkeyStopF12, modNoRepeat, vkF12); ok != 0 {
		gui.hotkeyBound = true
		gui.appendLogUI("已初始化：默认保持静止，未发送任何鼠标输入（紧急停止热键 F12 已就绪）。")
	} else {
		gui.appendLogUI("已初始化：默认保持静止（F12 已被其他程序占用，可使用窗口「立即停止」按钮）。")
	}

	rid := rawInputDevice{
		usUsagePage: hidUsagePageGeneric,
		usUsage:     hidUsageGenericMouse,
		dwFlags:     ridevInputSink,
		hwndTarget:  hwnd,
	}
	if ok, _, _ := pRegisterRawInputDevices.Call(uintptr(unsafe.Pointer(&rid)), 1, unsafe.Sizeof(rid)); ok != 0 {
		gui.rawRegistered = true
	}

	gui.refreshEnvironmentUI()
	gui.syncSnapshotUI()
	pShowWindow.Call(hwnd, swShow)

	var m probeMsg
	for ctx.Err() == nil && !gui.quit.Load() {
		for {
			r, _, _ := pPeekMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, pmRemove)
			if r == 0 {
				break
			}
			if dlg, _, _ := pIsDialogMessageW.Call(hwnd, uintptr(unsafe.Pointer(&m))); dlg == 0 {
				pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
				pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
			}
		}
		time.Sleep(15 * time.Millisecond)
	}
	return nil
}

func (g *probeGUI) cleanup() {
	if g.hwnd != 0 {
		if g.hotkeyBound {
			pUnregisterHotKey.Call(g.hwnd, hotkeyStopF12)
			g.hotkeyBound = false
		}
		if g.rawRegistered {
			rid := rawInputDevice{
				usUsagePage: hidUsagePageGeneric,
				usUsage:     hidUsageGenericMouse,
				dwFlags:     ridevRemove,
				hwndTarget:  0,
			}
			pRegisterRawInputDevices.Call(uintptr(unsafe.Pointer(&rid)), 1, unsafe.Sizeof(rid))
			g.rawRegistered = false
		}
	}
	g.mu.Lock()
	runner := g.runner
	g.runner = nil
	g.ctrl = nil
	g.mu.Unlock()
	if runner != nil {
		_ = runner.Close()
	}
	if g.hwnd != 0 {
		h := g.hwnd
		g.hwnd = 0
		pDestroyWindow.Call(h)
	}
}

func (g *probeGUI) createCtrl(class, text string, id int, style uint32, x, y, w, h int32) uintptr {
	cls, _ := windows.UTF16PtrFromString(class)
	txt, _ := windows.UTF16PtrFromString(text)
	inst, _, _ := pGetModuleHandleW.Call(0)
	child, _, _ := pCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(txt)),
		uintptr(wsChild|wsVisible|style),
		uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		g.hwnd, uintptr(id), inst, 0,
	)
	font, _, _ := pGetStockObject.Call(defaultGUIFont)
	pSendMessageW.Call(child, wmSetFont, font, 1)
	return child
}

func setCtrlText(hwnd uintptr, text string) {
	if hwnd == 0 {
		return
	}
	ptr, err := windows.UTF16PtrFromString(text)
	if err == nil {
		pSetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(ptr)))
	}
}

func getCtrlText(hwnd uintptr) string {
	length, _, _ := pGetWindowTextLengthW.Call(hwnd)
	if length == 0 {
		return ""
	}
	buf := make([]uint16, length+1)
	n, _, _ := pGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return strings.TrimSpace(windows.UTF16ToString(buf[:n]))
}

func (g *probeGUI) buildControls(opts probeOptions) {
	g.createCtrl("STATIC", "1. 自身启动环境与权限状态（普通用户可直接运行，无需管理员权限）", 0, 0, 18, 14, 570, 20)
	g.envBox = g.createCtrl("STATIC", "正在读取进程权限状态…", 0, wsBorder, 18, 38, 570, 96)

	g.createCtrl("STATIC", "2. 单次受限相对位移参数（仅在点击方向按钮后触发）", 0, 0, 18, 146, 570, 20)
	g.createCtrl("STATIC", "倒计时 (1-10 秒):", 0, 0, 18, 174, 118, 22)
	g.delayEdit = g.createCtrl("EDIT", "3", idDelayEdit, wsBorder|wsTabStop|esAutoHScroll, 138, 171, 60, 24)

	g.createCtrl("STATIC", "总位移 (4-400):", 0, 0, 214, 174, 108, 22)
	g.deltaEdit = g.createCtrl("EDIT", strconv.Itoa(int(absInt32(opts.dx, 60))), idDeltaEdit, wsBorder|wsTabStop|esAutoHScroll, 324, 171, 64, 24)

	g.createCtrl("STATIC", "持续 (50-1000ms):", 0, 0, 402, 174, 118, 22)
	g.durEdit = g.createCtrl("EDIT", "200", idDurEdit, wsBorder|wsTabStop|esAutoHScroll, 522, 171, 66, 24)

	g.noCoalesceCb = g.createCtrl("BUTTON", "附加 MOUSEEVENTF_MOVE_NOCOALESCE（禁止系统合并位移事件）", idNoCoalesce, bsAutoCheckBox|wsTabStop, 18, 204, 570, 24)
	if opts.noCoalesce {
		pSendMessageW.Call(g.noCoalesceCb, bmSetCheck, 1, 0)
	}
	g.guardFGCb = g.createCtrl("BUTTON", "移动期间若前台窗口切换则自动停止（防止误投递到其他窗口）", idGuardFG, bsAutoCheckBox|wsTabStop, 18, 230, 570, 24)
	if opts.guardForeground {
		pSendMessageW.Call(g.guardFGCb, bmSetCheck, 1, 0)
	}

	g.createCtrl("STATIC", "3. 主动触发水平 / 垂直相对位移测试与紧急停止", 0, 0, 18, 264, 570, 20)
	g.dirButtons[0] = g.createCtrl("BUTTON", "← 水平左移 (-dx)", idMoveLeft, bsPushButton|wsTabStop, 18, 288, 136, 36)
	g.dirButtons[1] = g.createCtrl("BUTTON", "→ 水平右移 (+dx)", idMoveRight, bsPushButton|wsTabStop, 162, 288, 136, 36)
	g.dirButtons[2] = g.createCtrl("BUTTON", "↑ 垂直上移 (-dy)", idMoveUp, bsPushButton|wsTabStop, 306, 288, 136, 36)
	g.dirButtons[3] = g.createCtrl("BUTTON", "↓ 垂直下移 (+dy)", idMoveDown, bsPushButton|wsTabStop, 450, 288, 138, 36)

	g.stopBtn = g.createCtrl("BUTTON", "■ 立即停止 (Stop / F12)", idStopRun, bsPushButton|wsTabStop, 18, 332, 360, 36)
	g.refreshBtn = g.createCtrl("BUTTON", "刷新环境与前台状态", idRefreshEnv, bsPushButton|wsTabStop, 390, 332, 198, 36)

	g.createCtrl("STATIC", "4. 实时状态与三路对照观测（SendInput 提交值 / 桌面光标 / WM_INPUT 原始总线）", 0, 0, 18, 380, 570, 20)
	g.phaseLabel = g.createCtrl("STATIC", "当前状态：静止待命（默认不发送任何鼠标输入）", 0, wsBorder, 18, 404, 570, 40)
	g.observeLabel = g.createCtrl("STATIC", "最近观测：尚未触发测试", 0, wsBorder, 18, 450, 570, 42)
	g.logList = g.createCtrl("LISTBOX", "", 0, wsBorder|wsVScroll|lbsNoSel, 18, 500, 570, 148)
}

func absInt32(v, fallback int32) int32 {
	if v < 0 {
		v = -v
	}
	if v < 4 || v > 400 {
		return fallback
	}
	return v
}

func (g *probeGUI) appendLogUI(line string) {
	if g.logList == 0 {
		return
	}
	stamped := fmt.Sprintf("[%s] %s", time.Now().Format("15:04:05"), line)
	ptr, err := windows.UTF16PtrFromString(stamped)
	if err != nil {
		return
	}
	count, _, _ := pSendMessageW.Call(g.logList, lbGetCount, 0, 0)
	if count >= 200 {
		pSendMessageW.Call(g.logList, lbDeleteString, 0, 0)
	}
	idx, _, _ := pSendMessageW.Call(g.logList, lbAddString, 0, uintptr(unsafe.Pointer(ptr)))
	pSendMessageW.Call(g.logList, lbSetTopIndex, idx, 0)
}

func (g *probeGUI) queueLog(line string) {
	g.mu.Lock()
	g.pendingLogs = append(g.pendingLogs, line)
	hwnd := g.hwnd
	g.mu.Unlock()
	if hwnd != 0 {
		pPostMessageW.Call(hwnd, wmAppRefresh, 0, 0)
	}
}

func (g *probeGUI) onRunnerUpdate(snap mousectl.RunnerSnapshot) {
	g.mu.Lock()
	g.latestSnap = snap
	hwnd := g.hwnd
	g.mu.Unlock()
	if hwnd != 0 {
		pPostMessageW.Call(hwnd, wmAppRefresh, 0, 0)
	}
}

func (g *probeGUI) refreshEnvironmentUI() {
	g.mu.Lock()
	ctrl := g.ctrl
	g.mu.Unlock()
	if ctrl == nil {
		return
	}
	st := ctrl.Status()
	fg := mousectl.InspectForegroundTarget()
	cx, cy, curOK := mousectl.CursorPosition()
	curText := "不可读"
	if curOK {
		curText = fmt.Sprintf("(%d, %d)", cx, cy)
	}
	uipiHint := "正常（可投递）"
	if fg.UIPIBlocked {
		uipiHint = "被 UIPI 隔离（目标为管理员高权限窗口）"
	}
	summary := fmt.Sprintf(
		"进程与父进程: %s | PID=%d\r\n权限与完整性: %s | 管理员提权=%v | 后端=%s\r\n%s\r\n当前光标=%s | 前台窗口=%s [%s]",
		st.ParentProcess, os.Getpid(),
		st.IntegrityLabel, st.ProcessElevated, st.Backend,
		st.PermissionNote,
		curText, fg.DisplayName(), uipiHint,
	)
	setCtrlText(g.envBox, summary)
}

func (g *probeGUI) syncSnapshotUI() {
	g.mu.Lock()
	snap := g.latestSnap
	logs := g.pendingLogs
	g.pendingLogs = nil
	g.mu.Unlock()

	setCtrlText(g.phaseLabel, "当前状态："+snap.Message)
	busy := uintptr(1)
	if snap.Busy() {
		busy = 0
	}
	for _, btn := range g.dirButtons {
		pEnableWindow.Call(btn, busy)
	}
	for _, line := range logs {
		g.appendLogUI(line)
	}
}

func (g *probeGUI) triggerDirection(label string, signX, signY int32) {
	delaySec, err := strconv.Atoi(getCtrlText(g.delayEdit))
	if err != nil || delaySec < 1 || delaySec > 10 {
		g.appendLogUI("参数错误：倒计时需填写 1 到 10 之间的整数秒。")
		setCtrlText(g.phaseLabel, "参数错误：倒计时需在 1–10 秒范围内")
		return
	}
	mag, err := strconv.Atoi(getCtrlText(g.deltaEdit))
	if err != nil || mag < 4 || mag > 400 {
		g.appendLogUI("参数错误：单次总位移需填写 4 到 400 之间的整数。")
		setCtrlText(g.phaseLabel, "参数错误：单次位移需在 4–400 范围内")
		return
	}
	durMS, err := strconv.Atoi(getCtrlText(g.durEdit))
	if err != nil || durMS < 50 || durMS > 1000 {
		g.appendLogUI("参数错误：持续时间需填写 50 到 1000 之间的毫秒整数。")
		setCtrlText(g.phaseLabel, "参数错误：持续时间需在 50–1000 ms 范围内")
		return
	}

	noCoalesceChecked, _, _ := pSendMessageW.Call(g.noCoalesceCb, bmGetCheck, 0, 0)
	guardChecked, _, _ := pSendMessageW.Call(g.guardFGCb, bmGetCheck, 0, 0)
	wantNoCoalesce := noCoalesceChecked != 0
	wantGuard := guardChecked != 0

	g.mu.Lock()
	if g.latestSnap.Busy() {
		g.mu.Unlock()
		g.appendLogUI("忽略重复点击：当前已有位移测试正在运行。")
		return
	}
	if g.ctrlNoCoalesce != wantNoCoalesce {
		oldRunner := g.runner
		g.mu.Unlock()
		if oldRunner != nil {
			_ = oldRunner.Close()
		}
		newCtrl, createErr := mousectl.NewController(mousectl.Options{NoCoalesce: wantNoCoalesce})
		if createErr != nil {
			g.appendLogUI("切换 SendInput 标志失败: " + createErr.Error())
			return
		}
		newRunner := mousectl.NewRunner(newCtrl, mousectl.RunnerConfig{
			CountdownSlice: 200 * time.Millisecond,
			OnChange:       g.onRunnerUpdate,
		})
		g.mu.Lock()
		g.ctrl = newCtrl
		g.ctrlNoCoalesce = wantNoCoalesce
		g.runner = newRunner
	}
	runner := g.runner
	g.mu.Unlock()

	steps := max(1, min(100, durMS/10))
	stepInterval := max(5*time.Millisecond, time.Duration(durMS/steps)*time.Millisecond)
	dx := signX * int32(mag)
	dy := signY * int32(mag)

	var lockedFG uintptr
	var fgTitle string
	req := mousectl.MotionRequest{
		Label:        fmt.Sprintf("%s (dx=%d, dy=%d)", label, dx, dy),
		DX:           dx,
		DY:           dy,
		Countdown:    time.Duration(delaySec) * time.Second,
		Steps:        steps,
		StepInterval: stepInterval,
		OnCountdownEnd: func() error {
			fg := mousectl.InspectForegroundTarget()
			if fg.HWND == 0 {
				return errors.New("当前无有效前台窗口")
			}
			if fg.UIPIBlocked {
				return fmt.Errorf("目标窗口 %s 权限更高 (%s)，被 UIPI 拦截", fg.DisplayName(), fg.IntegrityLabel)
			}
			lockedFG = fg.HWND
			fgTitle = fg.DisplayName()
			cx, cy, ok := mousectl.CursorPosition()
			g.mu.Lock()
			g.measuring = true
			g.startCursorX, g.startCursorY, g.startCursorOK = cx, cy, ok
			g.rawDX, g.rawDY = 0, 0
			g.rawSynthCount, g.rawHWCount = 0, 0
			g.mu.Unlock()
			g.queueLog(fmt.Sprintf("倒计时结束 -> 开始向 %s 发送 %s (dx=%d, dy=%d, %d步)", fgTitle, label, dx, dy, steps))
			return nil
		},
	}
	if wantGuard {
		req.StepGuard = func(_ int) error {
			cur := mousectl.InspectForegroundTarget()
			if lockedFG != 0 && cur.HWND != lockedFG {
				return fmt.Errorf("前台已切换至 %s", cur.DisplayName())
			}
			return nil
		}
	}

	resCh, startErr := runner.Start(context.Background(), req)
	if startErr != nil {
		g.appendLogUI("启动失败: " + startErr.Error())
		return
	}
	g.appendLogUI(fmt.Sprintf("已触发 %s：%d 秒倒计时开始，请切到待观测窗口（按 F12 或点击「立即停止」可随时取消）。", label, delaySec))

	go func() {
		final := <-resCh
		endX, endY, endOK := mousectl.CursorPosition()
		g.mu.Lock()
		wasMeasuring := g.measuring
		g.measuring = false
		sx, sy, sOK := g.startCursorX, g.startCursorY, g.startCursorOK
		rDX, rDY := g.rawDX, g.rawDY
		rSynth, rHW := g.rawSynthCount, g.rawHWCount
		hwnd := g.hwnd
		g.mu.Unlock()

		obs := fmt.Sprintf("提交 Δ=(%d, %d)", final.SentDX, final.SentDY)
		if wasMeasuring && sOK && endOK {
			obs += fmt.Sprintf(" | 光标 Δ=(%d, %d)", endX-sx, endY-sy)
		}
		if wasMeasuring {
			obs += fmt.Sprintf(" | WM_INPUT 相对 Δ=(%d, %d) [零设备句柄=%d, 非零设备句柄=%d]", rDX, rDY, rSynth, rHW)
		}
		g.queueLog(fmt.Sprintf("结果 [%s]: %s", final.Phase, obs))
		if hwnd != 0 {
			setCtrlText(g.observeLabel, "最近观测："+obs)
			pPostMessageW.Call(hwnd, wmAppRefresh, 0, 0)
		}
	}()
}

func (g *probeGUI) stopActiveRun(source string) {
	g.mu.Lock()
	runner := g.runner
	g.measuring = false
	g.mu.Unlock()
	if runner != nil {
		runner.Stop()
	}
	g.appendLogUI("已执行停止 (" + source + ")。")
	g.syncSnapshotUI()
}

func (g *probeGUI) handleRawInput(lParam uintptr) {
	var size uint32
	headerSize := uint32(unsafe.Sizeof(rawInputHeader{}))
	if r, _, _ := pGetRawInputData.Call(lParam, ridInput, 0, uintptr(unsafe.Pointer(&size)), uintptr(headerSize)); r == ^uintptr(0) || size == 0 || size > 4096 {
		return
	}
	buf := make([]byte, size)
	copied, _, _ := pGetRawInputData.Call(lParam, ridInput, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), uintptr(headerSize))
	minMouseSize := unsafe.Sizeof(rawInputHeader{}) + unsafe.Sizeof(rawMouse{})
	if copied == ^uintptr(0) || uintptr(copied) < minMouseSize {
		return
	}
	hdr := (*rawInputHeader)(unsafe.Pointer(&buf[0]))
	if hdr.dwType != rimTypeMouse {
		return
	}
	mouse := (*rawMouse)(unsafe.Pointer(&buf[unsafe.Sizeof(rawInputHeader{})]))
	if mouse.usFlags&mouseMoveAbsolute != 0 {
		return
	}
	if mouse.lLastX == 0 && mouse.lLastY == 0 {
		return
	}

	g.mu.Lock()
	if g.measuring {
		g.rawDX += int64(mouse.lLastX)
		g.rawDY += int64(mouse.lLastY)
		if hdr.hDevice == 0 {
			g.rawSynthCount++
		} else {
			g.rawHWCount++
		}
	}
	g.mu.Unlock()
}

func probeWndProc(hwnd, message, wParam, lParam uintptr) uintptr {
	g := gProbeGUI
	if g == nil {
		r, _, _ := pDefWindowProcW.Call(hwnd, message, wParam, lParam)
		return r
	}

	switch message {
	case wmAppRefresh:
		g.syncSnapshotUI()
		return 0
	case wmInput:
		g.handleRawInput(lParam)
		r, _, _ := pDefWindowProcW.Call(hwnd, message, wParam, lParam)
		return r
	case wmHotkey:
		if wParam == hotkeyStopF12 {
			g.stopActiveRun("F12 全局热键")
		}
		return 0
	case wmCommand:
		id := int(wParam & 0xffff)
		code := int((wParam >> 16) & 0xffff)
		if code == bnClicked {
			switch id {
			case idMoveLeft:
				g.triggerDirection("水平左移", -1, 0)
			case idMoveRight:
				g.triggerDirection("水平右移", 1, 0)
			case idMoveUp:
				g.triggerDirection("垂直上移", 0, -1)
			case idMoveDown:
				g.triggerDirection("垂直下移", 0, 1)
			case idStopRun:
				g.stopActiveRun("窗口停止按钮")
			case idRefreshEnv:
				g.refreshEnvironmentUI()
				g.appendLogUI("已刷新进程权限、光标与前台窗口状态（零输入）。")
			}
		}
		return 0
	case wmClose:
		g.stopActiveRun("窗口关闭")
		g.quit.Store(true)
		return 0
	case wmDestroy:
		g.quit.Store(true)
		return 0
	}

	r, _, _ := pDefWindowProcW.Call(hwnd, message, wParam, lParam)
	return r
}
