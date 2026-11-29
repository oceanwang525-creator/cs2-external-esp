package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type lockChoice struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type lockField struct {
	Key     string       `json:"key"`
	Label   string       `json:"label"`
	Kind    string       `json:"kind"`
	Choices []lockChoice `json:"choices,omitempty"`
}

var lockActivationChoices = []lockChoice{
	{"right", "鼠标右键"}, {"left", "鼠标左键"}, {"alt", "Alt / Option"}, {"shift", "Shift"},
	{"middle", "鼠标中键"}, {"side1", "鼠标侧键 1"}, {"side2", "鼠标侧键 2"}, {"ctrl", "Ctrl / Control"}, {"space", "空格"},
}
var lockBoneChoices = []lockChoice{{"head", "头部"}, {"neck", "颈部"}, {"chest", "胸部"}}

var lockToggleChoices = makeLockToggleChoices()

func makeLockToggleChoices() []lockChoice {
	choices := []lockChoice{{"none", "不使用快捷键"}}
	for i := 1; i <= 11; i++ {
		choices = append(choices, lockChoice{"f" + strconv.Itoa(i), "F" + strconv.Itoa(i)})
	}
	for _, key := range "abcdefghijklmnopqrstuvwxyz0123456789" {
		choices = append(choices, lockChoice{string(key), strings.ToUpper(string(key))})
	}
	return append(choices, lockChoice{"middle", "鼠标中键"}, lockChoice{"side1", "鼠标侧键 1"}, lockChoice{"side2", "鼠标侧键 2"})
}

// Virtual-key codes are also the bridge's portable input identifiers.
func lockToggleKeyCode(key string) uint32 {
	switch key {
	case "middle":
		return 0x04
	case "side1":
		return 0x05
	case "side2":
		return 0x06
	}
	if len(key) == 1 {
		return uint32(strings.ToUpper(key)[0])
	}
	if strings.HasPrefix(key, "f") {
		if number, err := strconv.Atoi(key[1:]); err == nil && number >= 1 && number <= 11 {
			return uint32(0x6f + number)
		}
	}
	return 0
}

const lockBasicFieldCount = 8

var lockFields = []lockField{
	{Key: "enabled", Label: "启用目标锁定（F12 停止）", Kind: "bool"},
	{Key: "toggle_key", Label: "锁定总开关键（按一下切换）", Kind: "choice", Choices: lockToggleChoices},
	{Key: "activation", Label: "按住触发键", Kind: "choice", Choices: lockActivationChoices},
	{Key: "fov", Label: "锁定范围（1–30°）", Kind: "number"},
	{Key: "show_range", Label: "显示锁定范围圈", Kind: "bool"},
	{Key: "bone", Label: "瞄准部位", Kind: "choice", Choices: lockBoneChoices},
	{Key: "sensitivity", Label: "游戏灵敏度（0.1–10）", Kind: "number"},
	{Key: "keep_target", Label: "保持目标（关闭后每帧选最近）", Kind: "bool"},
	{Key: "smooth_ms", Label: "平滑时间（0–500 ms，0 为直接修正）", Kind: "number"},
	{Key: "max_step", Label: "单帧位移上限（1–100 counts）", Kind: "number"},
	{Key: "deadzone", Label: "中心死区（0–2°，须小于锁定范围）", Kind: "number"},
	{Key: "stale_ms", Label: "数据过期停止（50–500 ms）", Kind: "number"},
	{Key: "yaw", Label: "水平系数 m_yaw（0.001–1）", Kind: "number"},
	{Key: "pitch", Label: "垂直系数 m_pitch（0.001–1）", Kind: "number"},
	{Key: "show_target", Label: "标记当前锁定目标", Kind: "bool"},
	{Key: "show_status", Label: "显示叠加层锁定状态", Kind: "bool"},
	{Key: "range_color", Label: "范围圈颜色（#RRGGBB）", Kind: "text"},
	{Key: "range_opacity", Label: "范围圈不透明度（0–100%）", Kind: "number"},
	{Key: "line_width", Label: "范围圈线宽（1–4 px）", Kind: "number"},
}

func defaultTargetLockSettings() targetLockSettings {
	return targetLockSettings{Sensitivity: 2.5, FOV: 5, Activation: "right", ToggleKey: "f7", Bone: "head", KeepTarget: true,
		SmoothMS: 120, MaxStep: 24, StaleMS: 150, Yaw: 0.022, Pitch: 0.022,
		ShowRange: true, ShowTarget: true, ShowStatus: true, RangeColor: "#64D8FF", RangeOpacity: 75, LineWidth: 2}
}

func (s targetLockSettings) validate() error {
	for _, n := range []struct {
		name             string
		value, low, high float64
	}{
		{"游戏灵敏度", s.Sensitivity, 0.1, 10}, {"锁定半径", s.FOV, 1, 30},
		{"平滑时间", s.SmoothMS, 0, 500}, {"位移上限", float64(s.MaxStep), 1, 100},
		{"中心死区", s.Deadzone, 0, 2}, {"数据过期时间", float64(s.StaleMS), 50, 500},
		{"水平系数", s.Yaw, 0.001, 1}, {"垂直系数", s.Pitch, 0.001, 1},
		{"范围圈不透明度", float64(s.RangeOpacity), 0, 100}, {"范围圈线宽", float64(s.LineWidth), 1, 4},
	} {
		if !finite(float32(n.value)) || n.value < n.low || n.value > n.high {
			return fmt.Errorf("%s需要在 %g–%g 范围内", n.name, n.low, n.high)
		}
	}
	if s.Deadzone >= s.FOV {
		return fmt.Errorf("中心死区需要小于锁定半径")
	}
	if !lockChoiceValid(s.Activation, lockActivationChoices) || !lockChoiceValid(s.Bone, lockBoneChoices) {
		return fmt.Errorf("请选择有效的触发键和瞄准部位")
	}
	if !lockChoiceValid(s.ToggleKey, lockToggleChoices) {
		return fmt.Errorf("请选择有效的锁定总开关键")
	}
	if _, err := parseRGB(s.RangeColor); err != nil {
		return fmt.Errorf("范围圈颜色需要使用 #RRGGBB 格式")
	}
	return nil
}

func lockChoiceValid(value string, choices []lockChoice) bool {
	for _, c := range choices {
		if c.Value == value {
			return true
		}
	}
	return false
}

func (s targetLockSettings) activationIndex() int {
	for i, c := range lockActivationChoices {
		if c.Value == s.Activation {
			return i
		}
	}
	return 0
}

func (s targetLockSettings) boneIndex() int {
	switch s.Bone {
	case "neck":
		return boneNeck
	case "chest":
		return boneChest
	default:
		return boneHead
	}
}

func targetLockSettingsPath() string {
	path := configPath()
	if path == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(path), "target-lock.json")
}

func decodeTargetLockSettings(raw []byte) targetLockSettings {
	cfg := defaultTargetLockSettings()
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &cfg); err != nil || cfg.validate() != nil {
			return defaultTargetLockSettings()
		}
	}
	cfg.Enabled = false
	return cfg
}

func loadTargetLockSettings() targetLockSettings {
	raw, _ := os.ReadFile(targetLockSettingsPath())
	return decodeTargetLockSettings(raw)
}

func saveTargetLockSettings(cfg targetLockSettings) error {
	if err := cfg.validate(); err != nil {
		return err
	}
	cfg.Enabled = false
	return saveJSONFile(targetLockSettingsPath(), cfg)
}

func (s targetLockSettings) values() map[string]string {
	raw, _ := json.Marshal(s)
	var values map[string]json.RawMessage
	_ = json.Unmarshal(raw, &values)
	result := make(map[string]string, len(values))
	for key, value := range values {
		var text string
		if json.Unmarshal(value, &text) == nil {
			result[key] = text
		} else {
			result[key] = string(value)
		}
	}
	return result
}

// Both native panels feed the same parser and validator. Invalid edits are
// rejected atomically, preserving the last applied settings.
func parseTargetLockValues(values map[string]string) (targetLockSettings, error) {
	converted := make(map[string]any, len(lockFields))
	for _, field := range lockFields {
		text, ok := values[field.Key]
		if !ok {
			return targetLockSettings{}, fmt.Errorf("缺少设置项 %s", field.Label)
		}
		switch field.Kind {
		case "bool":
			v, err := strconv.ParseBool(text)
			if err != nil {
				return targetLockSettings{}, fmt.Errorf("%s需要开关值", field.Label)
			}
			converted[field.Key] = v
		case "number":
			v, err := strconv.ParseFloat(text, 64)
			if err != nil || !finite(float32(v)) {
				return targetLockSettings{}, fmt.Errorf("%s需要有效数值", field.Label)
			}
			converted[field.Key] = v
		default:
			converted[field.Key] = text
		}
	}
	raw, err := json.Marshal(converted)
	if err != nil {
		return targetLockSettings{}, err
	}
	var cfg targetLockSettings
	if err = json.Unmarshal(raw, &cfg); err != nil {
		return cfg, fmt.Errorf("位移上限、过期时间、不透明度和线宽需要填写整数")
	}
	return cfg, cfg.validate()
}
