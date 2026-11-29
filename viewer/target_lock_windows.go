//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	idLockDetails = 236
	idLockApply   = 1 // IDOK enables Enter through IsDialogMessage.
	idLockReset   = 401
	idLockMore    = 402
)

var gLockSettings *lockSettingsWindow

type lockSettingsWindow struct {
	hwnd, status, liveStatus             uintptr
	lastLiveStatus                       string
	fields                               map[string]uintptr
	labels                               map[string]uintptr
	moreButton, applyButton, resetButton uintptr
	expanded                             bool
	settings                             targetLockSettings
	owner                                *controlsWindow
	visible                              bool
	lastStatus                           string
}

func lockSettingsWndProc(hwnd, message, wParam, lParam uintptr) uintptr {
	c := gLockSettings
	if c != nil {
		switch message {
		case wmClose:
			c.Hide()
			pSetForegroundWindow.Call(c.owner.hwnd)
			return 0
		case wmCommand:
			if int(wParam>>16&0xffff) == bnClicked {
				switch int(wParam & 0xffff) {
				case 2: // IDCANCEL
					c.Hide()
					pSetForegroundWindow.Call(c.owner.hwnd)
					return 0
				case idLockMore:
					c.expanded = !c.expanded
					c.Layout()
					return 0
				case idLockApply:
					c.Apply()
					return 0
				case idLockReset:
					c.Populate(defaultTargetLockSettings())
					c.SetStatus("已恢复默认值，点击应用设置。")
					return 0
				}
			}
		}
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, message, wParam, lParam)
	return r
}

func newLockSettingsWindow(owner *controlsWindow) (*lockSettingsWindow, error) {
	instance, _, _ := pGetModuleHandleW.Call(0)
	className, _ := windows.UTF16PtrFromString("Cs2RemoteTargetLockSettings")
	wc := wndClassEx{cbSize: uint32(unsafe.Sizeof(wndClassEx{})), lpfnWndProc: syscall.NewCallback(lockSettingsWndProc),
		hInstance: windows.Handle(instance), hIcon: applicationIcon(), hIconSm: applicationIcon(), hbrBackground: windows.Handle(16), lpszClassName: className}
	if ok, _, err := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); ok == 0 {
		return nil, fmt.Errorf("register lock settings: %v", err)
	}
	title, _ := windows.UTF16PtrFromString("目标锁定设置")
	hwnd, _, err := pCreateWindowExW.Call(wsExTopmost|wsExToolWindow, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(title)),
		wsCaption|wsSysMenu, 80, 20, 640, 700, owner.hwnd, 0, instance, 0)
	if hwnd == 0 {
		return nil, fmt.Errorf("create lock settings: %v", err)
	}
	c := &lockSettingsWindow{hwnd: hwnd, owner: owner, fields: make(map[string]uintptr), labels: make(map[string]uintptr), settings: loadTargetLockSettings()}
	gLockSettings = c
	for i, field := range lockFields {
		y := int32(16 + i*30)
		if field.Kind == "bool" {
			c.fields[field.Key] = createNativeControl(hwnd, "BUTTON", field.Label, 450+i, bsAutoCheckBox|wsTabStop, 20, y, 590, 26)
			continue
		}
		c.labels[field.Key] = createNativeControl(hwnd, "STATIC", field.Label, 0, 0, 20, y+3, 345, 24)
		if field.Kind == "choice" {
			handle := createNativeControl(hwnd, "COMBOBOX", "", 450+i, cbsDropdownList|wsVScroll|wsTabStop, 370, y, 230, 180)
			for _, choice := range field.Choices {
				text, _ := windows.UTF16PtrFromString(choice.Label)
				pSendMessageW.Call(handle, cbAddString, 0, uintptr(unsafe.Pointer(text)))
			}
			c.fields[field.Key] = handle
		} else {
			c.fields[field.Key] = createNativeControl(hwnd, "EDIT", "", 450+i, wsBorder|wsTabStop|esAutoHScroll, 370, y, 230, 26)
		}
	}
	c.status = createNativeControl(hwnd, "STATIC", "", 0, 0, 20, 562, 580, 32)
	c.resetButton = createNativeControl(hwnd, "BUTTON", "恢复默认", idLockReset, wsTabStop, 20, 616, 160, 32)
	c.applyButton = createNativeControl(hwnd, "BUTTON", "应用并保存", idLockApply, wsTabStop|1, 390, 616, 210, 32)
	c.liveStatus = createNativeControl(hwnd, "STATIC", "Lock OFF", 0, 0, 20, 596, 580, 20)
	c.moreButton = createNativeControl(hwnd, "BUTTON", "更多设置 ▾", idLockMore, wsTabStop, 20, 200, 180, 28)
	c.Layout()
	c.Populate(c.settings)
	c.SetStatus("更改后点击应用。参数保存在本机，启动时锁定保持关闭。")
	if !owner.lockToggleAvailable(c.settings.ToggleKey) {
		c.SetStatus("锁定总开关键与查看端快捷键冲突，请重新选择。")
	}
	return c, nil
}

func (c *lockSettingsWindow) Populate(cfg targetLockSettings) {
	values := cfg.values()
	for _, field := range lockFields {
		handle := c.fields[field.Key]
		switch field.Kind {
		case "bool":
			checked := uintptr(0)
			if values[field.Key] == "true" {
				checked = 1
			}
			pSendMessageW.Call(handle, bmSetCheck, checked, 0)
		case "choice":
			for i, choice := range field.Choices {
				if choice.Value == values[field.Key] {
					pSendMessageW.Call(handle, cbSetCurSel, uintptr(i), 0)
				}
			}
		default:
			setNativeText(handle, values[field.Key])
		}
	}
}

func (c *lockSettingsWindow) Values() map[string]string {
	values := make(map[string]string, len(lockFields))
	for _, field := range lockFields {
		handle := c.fields[field.Key]
		switch field.Kind {
		case "bool":
			v, _, _ := pSendMessageW.Call(handle, bmGetCheck, 0, 0)
			values[field.Key] = strconv.FormatBool(v == 1)
		case "choice":
			v, _, _ := pSendMessageW.Call(handle, cbGetCurSel, 0, 0)
			if v < uintptr(len(field.Choices)) {
				values[field.Key] = field.Choices[v].Value
			}
		default:
			values[field.Key] = strings.TrimSpace(readWindowText(handle))
		}
	}
	return values
}

func (c *lockSettingsWindow) Apply() {
	cfg, err := parseTargetLockValues(c.Values())
	if err != nil {
		c.SetStatus(err.Error())
		return
	}
	if !c.owner.lockToggleAvailable(cfg.ToggleKey) {
		c.SetStatus("锁定总开关键与查看端快捷键冲突，请选择其他按键。")
		return
	}
	c.settings = cfg
	c.owner.SetLockEnabled(cfg.Enabled)
	c.owner.UpdateLockSummary()
	if err := saveTargetLockSettings(cfg); err != nil {
		c.SetStatus("参数已应用，保存失败。" + err.Error())
		return
	}
	c.SetStatus("参数已应用并保存。F12 可立即关闭锁定。")
}

func (c *lockSettingsWindow) SetStatus(text string) {
	if c.lastStatus == text {
		return
	}
	c.lastStatus = text
	setNativeText(c.status, text)
}

func (c *lockSettingsWindow) Show() {
	cfg := c.owner.TargetLockSettings()
	c.Populate(cfg)
	c.owner.desktop.Follow(c.owner.hwnd, c.hwnd)
	placeNativeWindow(c.hwnd, c.owner.hwnd)
	pShowWindow.Call(c.hwnd, swShow)
	pSetForegroundWindow.Call(c.hwnd)
	pSetFocus.Call(c.fields["activation"])
	c.visible = true
}
func (c *lockSettingsWindow) Hide()  { pShowWindow.Call(c.hwnd, swHide); c.visible = false }
func (c *lockSettingsWindow) Close() { pDestroyWindow.Call(c.hwnd); gLockSettings = nil }

func (c *controlsWindow) SetLockEnabled(enabled bool) {
	checked := uintptr(0)
	if enabled {
		checked = 1
	}
	pSendMessageW.Call(c.lockCheck, bmSetCheck, checked, 0)
	if c.lockPanel != nil {
		pSendMessageW.Call(c.lockPanel.fields["enabled"], bmSetCheck, checked, 0)
		c.lockPanel.settings.Enabled = enabled
	}
}
func (c *controlsWindow) UpdateLockSummary() {
	cfg := c.TargetLockSettings()
	boneLabel := cfg.Bone
	for _, choice := range lockBoneChoices {
		if choice.Value == cfg.Bone {
			boneLabel = choice.Label
		}
	}
	setNativeText(c.lockSummary, fmt.Sprintf("%g° · %s · %s", cfg.FOV, lockActivationChoices[cfg.activationIndex()].Label, boneLabel))
}

func (c *controlsWindow) lockControlsSelfTest() error {
	cfg := defaultTargetLockSettings()
	cfg.FOV = 9
	cfg.Activation = "alt"
	cfg.Bone = "chest"
	cfg.ShowRange = false
	c.lockPanel.Populate(cfg)
	// Exercise native expand/collapse while retaining all edited values.
	pShowWindow.Call(c.lockPanel.hwnd, swShow)
	for _, expanded := range []bool{false, true, false} {
		c.lockPanel.expanded = expanded
		c.lockPanel.Layout()
		for i, field := range lockFields {
			visible, _, _ := pIsWindowVisible.Call(c.lockPanel.fields[field.Key])
			if (visible != 0) != (expanded || i < lockBasicFieldCount) {
				return fmt.Errorf("native lock panel visibility failed: %s", field.Key)
			}
		}
	}
	c.lockPanel.Hide()
	got, err := parseTargetLockValues(c.lockPanel.Values())
	if err != nil || got != cfg {
		return fmt.Errorf("native lock panel round-trip failed: %v", err)
	}
	setNativeText(c.lockPanel.fields["fov"], "invalid")
	if _, err = parseTargetLockValues(c.lockPanel.Values()); err == nil {
		return fmt.Errorf("native lock panel accepted invalid FOV")
	}
	for _, choice := range lockActivationChoices {
		cfg.Activation = choice.Value
		c.lockPanel.Populate(cfg)
		candidate, err := parseTargetLockValues(c.lockPanel.Values())
		if err != nil || candidate != cfg {
			return fmt.Errorf("native activation choice failed: %s", choice.Value)
		}
	}
	for _, choice := range lockToggleChoices {
		cfg.ToggleKey = choice.Value
		c.lockPanel.Populate(cfg)
		candidate, err := parseTargetLockValues(c.lockPanel.Values())
		if err != nil || candidate != cfg {
			return fmt.Errorf("native lock toggle choice failed: %s", choice.Value)
		}
	}
	for i := 0; i < 4; i++ {
		c.SetLockEnabled(i%2 == 0)
		if c.TargetLockSettings().Enabled != (i%2 == 0) {
			return fmt.Errorf("native lock toggle did not update the master checkbox")
		}
	}
	c.lockPanel.Populate(defaultTargetLockSettings())
	raw, _ := json.Marshal(got)
	fmt.Printf("lock controls self-test passed: %s\n", raw)
	return nil
}

func (c *lockSettingsWindow) SetLiveStatus(text string) {
	if c.lastLiveStatus == text {
		return
	}
	c.lastLiveStatus = text
	setNativeText(c.liveStatus, text)
}

func (c *lockSettingsWindow) Layout() {
	count, step, width := lockBasicFieldCount, int32(30), int32(520)
	fieldX, fieldWidth := int32(300), int32(180)
	if c.expanded {
		count, step, width = len(lockFields), 28, 640
		fieldX, fieldWidth = 370, 230
	}
	moreY := int32(20) + int32(count)*step
	feedbackY, liveY, buttonsY := moreY+36, moreY+74, moreY+100
	move := func(handle uintptr, x, y, w, h int32) {
		pSetWindowPos.Call(handle, 0, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0x14)
	}
	pSetWindowPos.Call(c.hwnd, 0, 0, 0, uintptr(width), uintptr(buttonsY+82), 0x16)
	for i, field := range lockFields {
		show := uintptr(swShow)
		if i >= count {
			show = swHide
		}
		handle := c.fields[field.Key]
		y := int32(16) + int32(i)*step
		if field.Kind == "bool" {
			move(handle, 20, y, width-50, 26)
		} else {
			height := int32(26)
			if field.Kind == "choice" {
				height = 240
			}
			move(handle, fieldX, y, fieldWidth, height)
			move(c.labels[field.Key], 20, y+3, fieldX-40, 24)
			pShowWindow.Call(c.labels[field.Key], show)
		}
		pShowWindow.Call(handle, show)
	}
	move(c.moreButton, 20, moreY, 180, 28)
	move(c.status, 20, feedbackY, width-50, 32)
	move(c.liveStatus, 20, liveY, width-50, 20)
	move(c.resetButton, 20, buttonsY, 160, 32)
	move(c.applyButton, width-250, buttonsY, 210, 32)
	title := "更多设置 ▾"
	if c.expanded {
		title = "收起更多设置 ▴"
	}
	setNativeText(c.moreButton, title)
}

func (c *controlsWindow) lockToggleAvailable(binding string) bool {
	code := lockToggleKeyCode(binding)
	if code == 0 {
		return true
	}
	return code != vkF8 && code != vkF9 && code != 0x7b &&
		!(c.hotkey.Modifiers == 0 && c.hotkey.Key == code)
}

func lockToggleModifiersClear() bool {
	for _, key := range []uintptr{0x10, 0x11, 0x12, 0x5b, 0x5c} {
		down, _, _ := pGetAsyncKeyState.Call(key)
		if down&0x8000 != 0 {
			return false
		}
	}
	return true
}
