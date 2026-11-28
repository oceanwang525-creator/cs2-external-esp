//go:build darwin

package mousectl

/*
#cgo LDFLAGS: -framework CoreGraphics -framework CoreFoundation

#include <CoreGraphics/CoreGraphics.h>
#include <CoreFoundation/CoreFoundation.h>

static int mc_preflight_post_access(void) {
	return CGPreflightPostEventAccess() ? 1 : 0;
}

static CGEventSourceRef mc_create_source(void) {
	return CGEventSourceCreate(kCGEventSourceStateHIDSystemState);
}

static void mc_release_source(CGEventSourceRef src) {
	if (src != NULL) {
		CFRelease(src);
	}
}

static int mc_post_relative_move(CGEventSourceRef src, int tap_mode, int32_t dx, int32_t dy) {
	if (src == NULL) {
		return -1;
	}
	CGEventRef probe = CGEventCreate(NULL);
	if (probe == NULL) {
		return -2;
	}
	CGPoint loc = CGEventGetLocation(probe);
	CFRelease(probe);

	CGPoint next = CGPointMake(loc.x + (CGFloat)dx, loc.y + (CGFloat)dy);
	CGEventRef ev = CGEventCreateMouseEvent(src, kCGEventMouseMoved, next, kCGMouseButtonLeft);
	if (ev == NULL) {
		return -3;
	}
	CGEventSetIntegerValueField(ev, kCGMouseEventDeltaX, (int64_t)dx);
	CGEventSetIntegerValueField(ev, kCGMouseEventDeltaY, (int64_t)dy);

	CGEventTapLocation tap = kCGHIDEventTap;
	if (tap_mode == 1) {
		tap = kCGSessionEventTap;
	} else if (tap_mode == 2) {
		tap = kCGAnnotatedSessionEventTap;
	}
	CGEventPost(tap, ev);
	CFRelease(ev);
	return 0;
}
*/
import "C"

import (
	"fmt"
	"os"
	"sync"
)

type darwinBackend struct {
	mu         sync.Mutex
	source     C.CGEventSourceRef
	tapMode    C.int
	tapLabel   string
	parentDesc string
}

func newPlatformBackend(opts Options) (platformBackend, error) {
	var tapMode C.int
	switch opts.Tap {
	case "", "hid":
		tapMode = 0
		opts.Tap = "hid"
	case "session":
		tapMode = 1
	case "annotated":
		tapMode = 2
	default:
		return nil, fmt.Errorf("未知 macOS 事件投递位置 %q（支持 hid、session、annotated）", opts.Tap)
	}

	src := C.mc_create_source()
	return &darwinBackend{
		source:     src,
		tapMode:    tapMode,
		tapLabel:   opts.Tap,
		parentDesc: fmt.Sprintf("PPID=%d -> PID=%d", os.Getppid(), os.Getpid()),
	}, nil
}

func (b *darwinBackend) platformName() string { return "darwin" }

func (b *darwinBackend) backendName() string {
	return "darwin-cgevent-" + b.tapLabel
}

func (b *darwinBackend) inspectPermission() (permitted bool, note string, elevated bool, integrity string, parent string) {
	elevated = os.Geteuid() == 0
	if elevated {
		integrity = "root (UID=0)"
	} else {
		integrity = fmt.Sprintf("Standard User (UID=%d)", os.Geteuid())
	}
	parent = b.parentDesc
	permitted = C.mc_preflight_post_access() != 0
	if permitted {
		note = fmt.Sprintf("Quartz 事件发送权限已授权（tap=%s）", b.tapLabel)
	} else {
		note = "Quartz 事件发送权限待授权（需在系统设置 → 隐私与安全性 → 辅助功能中授权当前独立应用）"
	}
	return permitted, note, elevated, integrity, parent
}

func (b *darwinBackend) moveRelative(dx, dy int32) error {
	if C.mc_preflight_post_access() == 0 {
		return fmt.Errorf("%w: macOS 辅助功能 / PostEvent 尚未授权当前应用", ErrPermissionDenied)
	}

	b.mu.Lock()
	defer b.mu.Unlock()
	if b.source == 0 {
		b.source = C.mc_create_source()
		if b.source == 0 {
			return fmt.Errorf("无法创建 macOS CGEventSource")
		}
	}

	rc := C.mc_post_relative_move(b.source, b.tapMode, C.int32_t(dx), C.int32_t(dy))
	switch rc {
	case 0:
		return nil
	case -2:
		return fmt.Errorf("无法读取当前 macOS 光标位置")
	case -3:
		return fmt.Errorf("无法创建 macOS CGEvent 鼠标移动事件")
	default:
		return fmt.Errorf("macOS CGEvent 相对位移投递失败 (code=%d)", int(rc))
	}
}

func (b *darwinBackend) closeResources() error {
	b.mu.Lock()
	src := b.source
	b.source = 0
	b.mu.Unlock()

	if src != 0 {
		C.mc_release_source(src)
	}
	return nil
}
