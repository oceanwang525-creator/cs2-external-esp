//go:build windows && amd64

package main

import "unsafe"

// Compile-time Win32 x64 ABI struct layout assertions.
var (
	_ [unsafe.Sizeof(probeWndClassEx{}) - 80]byte
	_ [80 - unsafe.Sizeof(probeWndClassEx{})]byte

	_ [unsafe.Sizeof(probeMsg{}) - 48]byte
	_ [48 - unsafe.Sizeof(probeMsg{})]byte

	_ [unsafe.Sizeof(rawInputDevice{}) - 16]byte
	_ [16 - unsafe.Sizeof(rawInputDevice{})]byte
	_ [unsafe.Offsetof(rawInputDevice{}.hwndTarget) - 8]byte
	_ [8 - unsafe.Offsetof(rawInputDevice{}.hwndTarget)]byte

	_ [unsafe.Sizeof(rawInputHeader{}) - 24]byte
	_ [24 - unsafe.Sizeof(rawInputHeader{})]byte

	_ [unsafe.Sizeof(rawMouse{}) - 24]byte
	_ [24 - unsafe.Sizeof(rawMouse{})]byte
	_ [unsafe.Offsetof(rawMouse{}.lLastX) - 12]byte
	_ [12 - unsafe.Offsetof(rawMouse{}.lLastX)]byte
	_ [unsafe.Offsetof(rawMouse{}.lLastY) - 16]byte
	_ [16 - unsafe.Offsetof(rawMouse{}.lLastY)]byte
)
