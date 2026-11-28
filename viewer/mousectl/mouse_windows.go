//go:build windows

package mousectl

import (
	"fmt"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	inputTypeMouse            = 0
	mouseEventFMove           = 0x0001
	mouseEventFMoveNoCoalesce = 0x2000

	desktopWriteObjects = 0x0080

	securityMandatoryUntrustedRID = 0x0000
	securityMandatoryLowRID       = 0x1000
	securityMandatoryMediumRID    = 0x2000
	securityMandatoryHighRID      = 0x3000
	securityMandatorySystemRID    = 0x4000
)

var (
	user32               = windows.NewLazySystemDLL("user32.dll")
	pSendInput           = user32.NewProc("SendInput")
	pGetForegroundWindow = user32.NewProc("GetForegroundWindow")
	pGetCursorPos        = user32.NewProc("GetCursorPos")
	pGetWindowTextW      = user32.NewProc("GetWindowTextW")
	pGetWindowTextLength = user32.NewProc("GetWindowTextLengthW")
	pOpenInputDesktop    = user32.NewProc("OpenInputDesktop")
	pCloseDesktop        = user32.NewProc("CloseDesktop")
)

// mouseInput matches Win32 MOUSEINPUT (32 bytes on amd64).
type mouseInput struct {
	dx          int32
	dy          int32
	mouseData   uint32
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

// inputRecord matches Win32 INPUT when union holds MOUSEINPUT (40 bytes on amd64).
type inputRecord struct {
	inputType uint32
	mi        mouseInput
}

type winPoint struct {
	X int32
	Y int32
}

// ForegroundTarget describes the active foreground window and whether UIPI permits SendInput to it.
type ForegroundTarget struct {
	HWND           uintptr
	PID            uint32
	Executable     string
	Title          string
	IntegrityRID   uint32
	IntegrityKnown bool
	IntegrityLabel string
	UIPIBlocked    bool
}

type windowsBackend struct {
	noCoalesce bool
	parentDesc string
}

func newPlatformBackend(opts Options) (platformBackend, error) {
	if err := pSendInput.Find(); err != nil {
		return nil, fmt.Errorf("未找到 user32.SendInput: %w", err)
	}
	return &windowsBackend{
		noCoalesce: opts.NoCoalesce,
		parentDesc: describeParentProcess(),
	}, nil
}

func (b *windowsBackend) platformName() string { return "windows" }

func (b *windowsBackend) backendName() string {
	if b.noCoalesce {
		return "win32-sendinput-nocoalesce"
	}
	return "win32-sendinput"
}

func buildRelativeInputRecord(dx, dy int32, noCoalesce bool) inputRecord {
	flags := uint32(mouseEventFMove)
	if noCoalesce {
		flags |= mouseEventFMoveNoCoalesce
	}
	return inputRecord{
		inputType: inputTypeMouse,
		mi: mouseInput{
			dx:      dx,
			dy:      dy,
			dwFlags: flags,
		},
	}
}

func (b *windowsBackend) inspectPermission() (permitted bool, note string, elevated bool, integrity string, parent string) {
	elevated, selfRID, integrity := inspectProcessPrivilege(windows.CurrentProcess())
	parent = b.parentDesc

	if err := pSendInput.Find(); err != nil {
		return false, "user32.SendInput 不可用: " + err.Error(), elevated, integrity, parent
	}

	if !inputDesktopAccessible() {
		return false, "当前输入桌面不可访问（可能处于 UAC 安全桌面或锁屏状态）", elevated, integrity, parent
	}

	fg := InspectForegroundTargetWithSelfRID(selfRID)
	if fg.UIPIBlocked {
		return true, fmt.Sprintf(
			"SendInput 就绪（自身 %s）；注意当前前台窗口 %s (%s) 完整性级别更高，UIPI 会拦截向管理员窗口投递输入",
			integrity, fg.DisplayName(), fg.IntegrityLabel,
		), elevated, integrity, parent
	}

	return true, fmt.Sprintf("SendInput 就绪（自身权限：%s，普通用户可直接运行）", integrity), elevated, integrity, parent
}

func (b *windowsBackend) moveRelative(dx, dy int32) error {
	rec := buildRelativeInputRecord(dx, dy, b.noCoalesce)
	sent, _, callErr := pSendInput.Call(
		1,
		uintptr(unsafe.Pointer(&rec)),
		unsafe.Sizeof(rec),
	)
	if sent != 1 {
		_, selfRID, _ := inspectProcessPrivilege(windows.CurrentProcess())
		fg := InspectForegroundTargetWithSelfRID(selfRID)
		if fg.UIPIBlocked {
			return fmt.Errorf(
				"%w: SendInput 返回 0，前台窗口 %s 运行在更高完整性级别 (%s)，被 Windows UIPI 隔离拦截",
				ErrPermissionDenied, fg.DisplayName(), fg.IntegrityLabel,
			)
		}
		if !inputDesktopAccessible() {
			return fmt.Errorf("%w: SendInput 返回 0，当前处于安全桌面或锁屏状态", ErrPermissionDenied)
		}
		if callErr != nil && callErr != windows.ERROR_SUCCESS {
			return fmt.Errorf("%w: SendInput 返回 0 (%v)", ErrPermissionDenied, callErr)
		}
		return fmt.Errorf("%w: SendInput 返回 0（可能被 UIPI 或输入桌面策略拦截）", ErrPermissionDenied)
	}
	return nil
}

func (b *windowsBackend) closeResources() error {
	return nil
}

func inputDesktopAccessible() bool {
	if pOpenInputDesktop.Find() != nil || pCloseDesktop.Find() != nil {
		return true
	}
	desk, _, _ := pOpenInputDesktop.Call(0, 0, desktopWriteObjects)
	if desk == 0 {
		return false
	}
	pCloseDesktop.Call(desk)
	return true
}

func inspectProcessPrivilege(proc windows.Handle) (elevated bool, rid uint32, label string) {
	rid = securityMandatoryMediumRID
	label = "Medium (标准用户)"

	var token windows.Token
	if err := windows.OpenProcessToken(proc, windows.TOKEN_QUERY, &token); err != nil {
		return false, rid, label
	}
	defer token.Close()

	elevated = token.IsElevated()
	if r, ok := queryTokenIntegrityRID(token); ok {
		rid = r
		label = formatIntegrityRID(r, elevated)
	} else if elevated {
		rid = securityMandatoryHighRID
		label = "High (管理员提权)"
	}
	return elevated, rid, label
}

// tokenMandatoryLabel matches Win32 TOKEN_MANDATORY_LABEL (16 bytes on amd64).
type tokenMandatoryLabel struct {
	Label windows.SIDAndAttributes
}

func queryTokenIntegrityRID(token windows.Token) (uint32, bool) {
	var needed uint32
	_ = windows.GetTokenInformation(token, windows.TokenIntegrityLevel, nil, 0, &needed)
	if needed == 0 {
		return 0, false
	}
	buf := make([]byte, needed)
	if err := windows.GetTokenInformation(token, windows.TokenIntegrityLevel, &buf[0], needed, &needed); err != nil {
		return 0, false
	}
	tml := (*tokenMandatoryLabel)(unsafe.Pointer(&buf[0]))
	if tml.Label.Sid == nil || !tml.Label.Sid.IsValid() {
		return 0, false
	}
	count := tml.Label.Sid.SubAuthorityCount()
	if count == 0 {
		return 0, false
	}
	return tml.Label.Sid.SubAuthority(uint32(count - 1)), true
}

func formatIntegrityRID(rid uint32, elevated bool) string {
	switch {
	case rid < securityMandatoryLowRID:
		return fmt.Sprintf("Untrusted (0x%X)", rid)
	case rid < securityMandatoryMediumRID:
		return fmt.Sprintf("Low (0x%X)", rid)
	case rid < securityMandatoryHighRID:
		return "Medium (标准用户 / asInvoker)"
	case rid < securityMandatorySystemRID:
		if elevated {
			return "High (管理员提权)"
		}
		return fmt.Sprintf("High (0x%X)", rid)
	default:
		return fmt.Sprintf("System (0x%X)", rid)
	}
}

func describeParentProcess() string {
	selfPID := uint32(os.Getpid())
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return fmt.Sprintf("PID=%d", selfPID)
	}
	defer windows.CloseHandle(snap)

	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	var parentPID uint32
	names := make(map[uint32]string)
	for err := windows.Process32First(snap, &entry); err == nil; err = windows.Process32Next(snap, &entry) {
		names[entry.ProcessID] = windows.UTF16ToString(entry.ExeFile[:])
		if entry.ProcessID == selfPID {
			parentPID = entry.ParentProcessID
		}
	}
	if parentPID == 0 {
		return fmt.Sprintf("PID=%d (父进程未知)", selfPID)
	}
	parentName := names[parentPID]
	if parentName == "" {
		if full := queryProcessImagePath(parentPID); full != "" {
			parentName = filepath.Base(full)
		}
	}
	if parentName == "" {
		parentName = "unknown"
	}
	return fmt.Sprintf("%s (PPID=%d -> PID=%d)", parentName, parentPID, selfPID)
}

func queryProcessImagePath(pid uint32) string {
	if pid == 0 {
		return ""
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, 32768)
	size := uint32(len(buf))
	if windows.QueryFullProcessImageName(h, 0, &buf[0], &size) != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:size])
}

// CursorPosition reads the current screen cursor coordinates via GetCursorPos.
func CursorPosition() (x, y int32, ok bool) {
	var pt winPoint
	r, _, _ := pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	return pt.X, pt.Y, r != 0
}

// InspectForegroundTarget returns metadata and UIPI compatibility for the active foreground window.
func InspectForegroundTarget() ForegroundTarget {
	_, selfRID, _ := inspectProcessPrivilege(windows.CurrentProcess())
	return InspectForegroundTargetWithSelfRID(selfRID)
}

// InspectForegroundTargetWithSelfRID compares the foreground window's integrity level against selfRID.
func InspectForegroundTargetWithSelfRID(selfRID uint32) ForegroundTarget {
	hwnd, _, _ := pGetForegroundWindow.Call()
	if hwnd == 0 {
		return ForegroundTarget{}
	}
	var pid uint32
	windows.GetWindowThreadProcessId(windows.HWND(hwnd), &pid)
	exe := queryProcessImagePath(pid)
	title := readWin32WindowTitle(hwnd)

	out := ForegroundTarget{
		HWND:           hwnd,
		PID:            pid,
		Executable:     exe,
		Title:          title,
		IntegrityLabel: "未知",
	}

	if pid != 0 {
		if h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid); err == nil {
			defer windows.CloseHandle(h)
			var tok windows.Token
			if windows.OpenProcessToken(h, windows.TOKEN_QUERY, &tok) == nil {
				defer tok.Close()
				if rid, ok := queryTokenIntegrityRID(tok); ok {
					out.IntegrityRID = rid
					out.IntegrityKnown = true
					out.IntegrityLabel = formatIntegrityRID(rid, tok.IsElevated())
					out.UIPIBlocked = rid > selfRID
				}
			}
		}
	}
	return out
}

// DisplayName formats a concise human-readable description of a foreground window.
func (f ForegroundTarget) DisplayName() string {
	if f.HWND == 0 {
		return "无前台窗口"
	}
	base := filepath.Base(f.Executable)
	if base == "" || base == "." {
		base = fmt.Sprintf("PID=%d", f.PID)
	} else {
		base = fmt.Sprintf("%s (PID=%d)", base, f.PID)
	}
	if f.Title != "" {
		return fmt.Sprintf("%s [%s]", base, f.Title)
	}
	return base
}

func readWin32WindowTitle(hwnd uintptr) string {
	length, _, _ := pGetWindowTextLength.Call(hwnd)
	if length == 0 {
		return ""
	}
	buf := make([]uint16, length+1)
	n, _, _ := pGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}
