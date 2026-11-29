package main

import (
	"encoding/json"
	"math"
	"testing"
	"time"
)

func TestTargetLockSettingsRoundTrip(t *testing.T) {
	cfg := defaultTargetLockSettings()
	if err := cfg.validate(); err != nil {
		t.Fatal(err)
	}
	values := cfg.values()
	if len(values) != len(lockFields) {
		t.Fatal("native field schema does not cover the settings")
	}
	got, err := parseTargetLockValues(values)
	if err != nil || got != cfg {
		t.Fatalf("settings round-trip: %v, %v", got, err)
	}
	cfg.Enabled = true
	cfg.ShowRange = false
	cfg.FOV = 12
	raw, _ := json.Marshal(cfg)
	loaded := decodeTargetLockSettings(raw)
	cfg.Enabled = false
	if loaded != cfg {
		t.Fatalf("persisted settings did not preserve controls or disarm: %+v", loaded)
	}
	legacy := decodeTargetLockSettings([]byte(`{"fov":8,"sensitivity":3,"enabled":true}`))
	if legacy.Enabled || legacy.FOV != 8 || legacy.Sensitivity != 3 || legacy.MaxStep != 24 || legacy.Activation != "right" || legacy.ToggleKey != "f7" {
		t.Fatal(legacy)
	}
	for _, raw := range []string{`invalid`, `{"fov":999}`, `{"range_color":"invalid"}`} {
		if got := decodeTargetLockSettings([]byte(raw)); got != defaultTargetLockSettings() {
			t.Fatal("invalid saved configuration was accepted")
		}
	}
}

func TestTargetLockSettingsRejectInvalidEdits(t *testing.T) {
	for key, value := range map[string]string{"fov": "31", "sensitivity": "NaN", "smooth_ms": "-1", "max_step": "2.5", "deadzone": "3",
		"stale_ms": "49", "yaw": "0", "pitch": "2", "activation": "unsupported", "toggle_key": "unsupported", "bone": "unsupported", "range_color": "invalid",
		"range_opacity": "101", "line_width": "0", "show_range": "invalid"} {
		t.Run(key, func(t *testing.T) {
			values := defaultTargetLockSettings().values()
			values[key] = value
			if _, err := parseTargetLockValues(values); err == nil {
				t.Fatal("accepted invalid edit")
			}
		})
	}
	values := defaultTargetLockSettings().values()
	delete(values, "show_range")
	if _, err := parseTargetLockValues(values); err == nil {
		t.Fatal("accepted incomplete native panel")
	}
	cfg := defaultTargetLockSettings()
	cfg.FOV, cfg.Deadzone = 1, 1
	if cfg.valid() {
		t.Fatal("deadzone swallowed the whole range")
	}
}

func TestTargetLockDetailedControlsAffectMotion(t *testing.T) {
	t.Run("step-limit", func(t *testing.T) {
		l, m, snap, cfg, now := lockFixture()
		cfg.SmoothMS = 0
		cfg.MaxStep = 3
		l.step(snap, "", cfg, true, true, now)
		if len(m.moves) != 1 || m.moves[0][0] != 3 || m.moves[0][1] != -3 {
			t.Fatal(m.moves)
		}
	})
	t.Run("deadzone", func(t *testing.T) {
		l, m, snap, cfg, now := lockFixture()
		cfg.Deadzone = 1
		snap.Frame.Players[1].Bones[0] = Vec3{X: 100, Y: -0.5}
		l.step(snap, "", cfg, true, true, now)
		if len(m.moves) != 0 || l.target != "steam:2" {
			t.Fatalf("deadzone output=%v target=%s", m.moves, l.target)
		}
	})
	t.Run("timeout", func(t *testing.T) {
		l, m, snap, cfg, now := lockFixture()
		cfg.StaleMS = 300
		snap.FrameAt = now.Add(-200 * time.Millisecond)
		l.step(snap, "", cfg, true, true, now)
		if len(m.moves) != 1 {
			t.Fatal("configured timeout was ignored")
		}
	})
	t.Run("aim-bone", func(t *testing.T) {
		l, m, snap, cfg, now := lockFixture()
		cfg.Bone = "chest"
		snap.Frame.Players[1].BoneMask = 1<<boneHead | 1<<boneChest
		snap.Frame.Players[1].Bones = append(snap.Frame.Players[1].Bones, Vec3{X: 100, Y: 5})
		l.step(snap, "", cfg, true, true, now)
		if len(m.moves) != 1 || m.moves[0][0] >= 0 {
			t.Fatal("chest selection did not change the aim point", m.moves)
		}
	})
	t.Run("nearest-every-frame", func(t *testing.T) {
		l, _, snap, cfg, now := lockFixture()
		cfg.KeepTarget = false
		l.step(snap, "", cfg, true, true, now)
		closer := snap.Frame.Players[1]
		closer.Index, closer.SteamID = 3, 3
		closer.Bones = []Vec3{{X: 100, Y: -1}}
		frame := *snap.Frame
		frame.Seq++
		frame.Players = append(append([]Player(nil), frame.Players...), closer)
		snap.Frame, snap.FrameAt = &frame, now.Add(16*time.Millisecond)
		l.step(snap, "", cfg, true, true, snap.FrameAt)
		if l.target != "steam:3" {
			t.Fatalf("nearest target mode kept %s", l.target)
		}
	})
	t.Run("smoothing", func(t *testing.T) {
		var counts []int32
		for _, smooth := range []float64{0, 500} {
			l, m, snap, cfg, now := lockFixture()
			cfg.SmoothMS = smooth
			cfg.MaxStep = 100
			l.step(snap, "", cfg, true, true, now)
			counts = append(counts, m.moves[0][0])
		}
		if counts[0] <= counts[1] || counts[1] <= 0 {
			t.Fatal("smoothing setting had no effect", counts)
		}
	})
}

func TestLockRangeMatchesSelectionCone(t *testing.T) {
	for _, aspect := range []float32{4.0 / 3, 16.0 / 9, 21.0 / 9} {
		for _, fov := range []float32{30, 90, 110} {
			for _, pitch := range []float32{0, 45, 80} {
				angles := Vec2{X: pitch, Y: 135}
				const radius = 5.0
				m := BuildViewMatrix(Vec3{}, angles, fov, aspect, fovSourceHorPlus)
				w, h := aspect*900, float32(900)
				rx, ry := lockRangeRadii(m, w, h, radius)
				xs, ys := MatrixXScale(m), MatrixYScale(m)
				for i := 0; i < 16; i++ {
					a := float64(i) * math.Pi / 8
					across := 100 * math.Tan(radius*math.Pi/180)
					point := Vec3{
						X: 100*m[12] + float32(across*math.Cos(a))*m[0]/xs + float32(across*math.Sin(a))*m[4]/ys,
						Y: 100*m[13] + float32(across*math.Cos(a))*m[1]/xs + float32(across*math.Sin(a))*m[5]/ys,
						Z: 100*m[14] + float32(across*math.Cos(a))*m[2]/xs + float32(across*math.Sin(a))*m[6]/ys,
					}
					screen, ok := Project(m, point, w, h)
					delta, aimOK := aimError(Vec3{}, angles, point)
					if !ok || !aimOK {
						t.Fatal("valid cone boundary failed to project")
					}
					normalized := math.Hypot(float64((screen.X-w/2)/rx), float64((screen.Y-h/2)/ry))
					if math.Abs(normalized-1) > 0.0001 || math.Abs(aimAngularDistance(angles, delta)-radius) > 0.001 {
						t.Fatalf("ring and selection differ at aspect %g FOV %g pitch %g: radius=%g angle=%g", aspect, fov, pitch, normalized, aimAngularDistance(angles, delta))
					}
				}
			}
		}
	}
}

func TestLockDrawingSwitches(t *testing.T) {
	cfg := defaultTargetLockSettings()
	sc := &scene{lockSettings: cfg}
	m := BuildViewMatrix(Vec3{}, Vec2{}, 90, 16.0/9, fovSourceHorPlus)
	c := &countingCanvas{}
	sc.drawTargetLock(c, m, 1920, 1080, &Frame{})
	if c.lines != 128*cfg.LineWidth {
		t.Fatal("range guide missing", c.lines)
	}
	sc.lockSettings.ShowRange = false
	c.lines = 0
	sc.drawTargetLock(c, m, 1920, 1080, &Frame{})
	if c.lines != 0 {
		t.Fatal("disabled range still drawn")
	}
	frame := &Frame{Players: []Player{{SteamID: 2, Flags: playerAlive, BoneMask: 1 << boneHead, Bones: []Vec3{{X: 100}}}}}
	sc.lockTarget = "steam:2"
	sc.drawTargetLock(c, m, 1920, 1080, frame)
	if c.lines != 132 {
		t.Fatal("target marker missing", c.lines)
	}
	sc.lockSettings.ShowTarget = false
	c.lines = 0
	sc.drawTargetLock(c, m, 1920, 1080, frame)
	if c.lines != 0 {
		t.Fatal("disabled target marker still drawn")
	}
	sc.lockSettings.ShowRange = true
	sc.lockSettings.RangeOpacity = 0
	sc.drawTargetLock(c, m, 1920, 1080, frame)
	if c.lines != 0 {
		t.Fatal("transparent guide still drawn")
	}
}

func TestTargetLockActivationChoices(t *testing.T) {
	basic := map[string]bool{}
	for _, field := range lockFields[:lockBasicFieldCount] {
		basic[field.Key] = true
	}
	if !basic["activation"] || !basic["toggle_key"] || !basic["show_range"] {
		t.Fatal("basic controls must expose the activation key and range toggle")
	}
	for i, choice := range lockActivationChoices {
		t.Run(choice.Value, func(t *testing.T) {
			cfg := defaultTargetLockSettings()
			cfg.Activation = choice.Value
			if cfg.activationIndex() != i {
				t.Fatal("activation index does not match native mapping")
			}
			got, err := parseTargetLockValues(cfg.values())
			if err != nil || got != cfg {
				t.Fatalf("activation edit round-trip failed: %v", err)
			}
			raw, _ := json.Marshal(cfg)
			if decodeTargetLockSettings(raw) != cfg {
				t.Fatal("activation key was not retained after reload")
			}
		})
	}
}
