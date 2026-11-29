package main

import (
	"encoding/json"
	"testing"
	"time"
)

func TestLockTogglePressEdges(t *testing.T) {
	var state lockToggleState
	steps := []struct {
		binding            string
		held, active, want bool
	}{
		{"f7", true, true, false}, // A key held at startup is consumed.
		{"f7", false, true, false},
		{"f7", true, true, true},
		{"f7", true, true, false}, // Holding never repeats.
		{"f7", true, false, false},
		{"f7", true, true, false}, // Closing a panel never synthesizes a press.
		{"f7", false, true, false},
		{"f7", true, true, true},
		{"f10", true, true, false}, // Changing a binding consumes held state.
		{"f10", false, false, false},
		{"f10", true, false, false}, // Modifier combinations and editing are gated.
		{"f10", true, true, false},
		{"f10", false, true, false},
		{"f10", true, true, true},
		{"none", false, true, false},
		{"none", true, true, false},
	}
	for i, step := range steps {
		if got := state.pressed(step.binding, step.held, step.active); got != step.want {
			t.Fatalf("step %d pressed=%v, want %v", i, got, step.want)
		}
	}
}

func TestLockToggleChoicesAndPersistence(t *testing.T) {
	seen := map[uint32]bool{}
	for _, choice := range lockToggleChoices {
		code := lockToggleKeyCode(choice.Value)
		if (code == 0) != (choice.Value == "none") || seen[code] || code == 0x7b {
			t.Fatalf("unsupported, duplicate or stop key: %s", choice.Value)
		}
		seen[code] = true
		cfg := defaultTargetLockSettings()
		cfg.ToggleKey = choice.Value
		cfg.Enabled = true
		got, err := parseTargetLockValues(cfg.values())
		if err != nil || got != cfg {
			t.Fatalf("toggle binding edit failed: %s, %v", choice.Value, err)
		}
		raw, _ := json.Marshal(cfg)
		cfg.Enabled = false
		if decodeTargetLockSettings(raw) != cfg {
			t.Fatalf("toggle binding reload failed: %s", choice.Value)
		}
	}
	for key, want := range map[string]uint32{"f7": 0x76, "f11": 0x7a, "a": 'A', "f": 'F', "9": '9', "side1": 5} {
		if got := lockToggleKeyCode(key); got != want {
			t.Fatalf("%s maps to %d, want %d", key, got, want)
		}
	}
}

func TestLockToggleAffectsInput(t *testing.T) {
	lock, mouse, snap, cfg, now := lockFixture()
	cfg.Enabled = false
	var state lockToggleState
	state.pressed(cfg.ToggleKey, false, true)
	for i, held := range []bool{true, true, false, true, true} {
		if state.pressed(cfg.ToggleKey, held, true) {
			cfg.Enabled = !cfg.Enabled
		}
		frame := *snap.Frame
		frame.Seq += uint32(i + 1)
		snap.Frame = &frame
		snap.FrameAt = now.Add(time.Duration(i) * 16 * time.Millisecond)
		lock.step(snap, "", cfg, true, true, snap.FrameAt)
	}
	if cfg.Enabled || len(mouse.moves) != 3 {
		t.Fatalf("toggle state=%v, mouse moves=%d, want off and 3", cfg.Enabled, len(mouse.moves))
	}
}
