//go:build windows && amd64

package mousectl

import (
	"testing"
	"unsafe"
)

// Compile-time Win32 x64 ABI struct size and field offset checks.
var (
	_ [unsafe.Sizeof(mouseInput{}) - 32]byte
	_ [32 - unsafe.Sizeof(mouseInput{})]byte
	_ [unsafe.Offsetof(mouseInput{}.dwExtraInfo) - 24]byte
	_ [24 - unsafe.Offsetof(mouseInput{}.dwExtraInfo)]byte

	_ [unsafe.Sizeof(inputRecord{}) - 40]byte
	_ [40 - unsafe.Sizeof(inputRecord{})]byte
	_ [unsafe.Offsetof(inputRecord{}.mi) - 8]byte
	_ [8 - unsafe.Offsetof(inputRecord{}.mi)]byte

	_ [unsafe.Sizeof(tokenMandatoryLabel{}) - 16]byte
	_ [16 - unsafe.Sizeof(tokenMandatoryLabel{})]byte
)

func TestBuildRelativeInputRecord(t *testing.T) {
	rec := buildRelativeInputRecord(-48, 32, false)
	if rec.inputType != inputTypeMouse {
		t.Fatalf("inputType = %d, want %d", rec.inputType, inputTypeMouse)
	}
	if rec.mi.dx != -48 || rec.mi.dy != 32 {
		t.Fatalf("delta = (%d, %d), want (-48, 32)", rec.mi.dx, rec.mi.dy)
	}
	if rec.mi.dwFlags != mouseEventFMove {
		t.Fatalf("dwFlags = 0x%x, want 0x%x", rec.mi.dwFlags, mouseEventFMove)
	}

	noCoalesce := buildRelativeInputRecord(15, -20, true)
	wantFlags := uint32(mouseEventFMove | mouseEventFMoveNoCoalesce)
	if noCoalesce.mi.dwFlags != wantFlags {
		t.Fatalf("noCoalesce dwFlags = 0x%x, want 0x%x", noCoalesce.mi.dwFlags, wantFlags)
	}
}
