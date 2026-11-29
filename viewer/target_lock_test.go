package main

import (
	"errors"
	"math"
	"testing"
	"time"
)

type lockTestMouse struct {
	moves  [][2]int32
	err    error
	closed bool
}

func (m *lockTestMouse) MoveRelative(x, y int32) error {
	if m.err != nil {
		return m.err
	}
	m.moves = append(m.moves, [2]int32{x, y})
	return nil
}
func (m *lockTestMouse) Status() mouseControlStatus { return mouseControlStatus{} }
func (m *lockTestMouse) Stop() error                { return nil }
func (m *lockTestMouse) Resume() error              { return nil }
func (m *lockTestMouse) Close() error               { m.closed = true; return nil }

func lockFixture() (*targetLock, *lockTestMouse, RelaySnapshot, targetLockSettings, time.Time) {
	now := time.Now()
	m := &lockTestMouse{}
	l := newTargetLock()
	l.openMouse = func(mouseControlOptions) (mouseController, error) { return m, nil }
	f := &Frame{Camera: Camera{HostIndex: 1}, Players: []Player{
		{Index: 1, SteamID: 1, Team: 2, Flags: playerAlive, Health: 100},
		{Index: 2, SteamID: 2, Team: 3, Flags: playerAlive, Health: 100,
			Name: "enemy", BoneMask: 1 << boneHead, Bones: []Vec3{{X: 100, Y: -5, Z: 2}}},
	}}
	cfg := defaultTargetLockSettings()
	cfg.Enabled = true
	return l, m, RelaySnapshot{Frame: f, FrameAt: now, Status: RelayStatus{Connected: true, HostOnline: true}},
		cfg, now
}

func TestAimError(t *testing.T) {
	for _, tc := range []struct {
		point        Vec3
		angles, want Vec2
	}{
		{Vec3{X: 100, Y: 100}, Vec2{}, Vec2{Y: 45}},
		{Vec3{X: 100, Z: 100}, Vec2{}, Vec2{X: -45}},
		{Vec3{X: -100, Y: -1}, Vec2{Y: 179}, Vec2{Y: 1.572939}},
	} {
		got, ok := aimError(Vec3{}, tc.angles, tc.point)
		if !ok || math.Abs(float64(got.X-tc.want.X)) > 0.001 || math.Abs(float64(got.Y-tc.want.Y)) > 0.001 {
			t.Fatalf("aimError got %v %v, want %v", got, ok, tc.want)
		}
	}
	for _, point := range []Vec3{{}, {X: float32(math.NaN())}, {X: float32(math.Inf(1))}} {
		if _, ok := aimError(Vec3{}, Vec2{}, point); ok {
			t.Fatalf("accepted invalid point %v", point)
		}
	}
}

func TestTargetLockMovesOncePerFrameAndCloses(t *testing.T) {
	l, m, snap, cfg, now := lockFixture()
	l.step(snap, "steam:1", cfg, true, true, now)
	if len(m.moves) != 1 || m.moves[0][0] <= 0 || m.moves[0][1] >= 0 {
		t.Fatalf("expected right/up correction, got %v", m.moves)
	}
	l.step(snap, "steam:1", cfg, true, true, now.Add(time.Millisecond))
	if len(m.moves) != 1 {
		t.Fatal("same snapshot moved twice")
	}
	copyFrame := *snap.Frame
	// A separately parsed retransmission still describes the same host tick.
	snap.Frame = &copyFrame
	l.step(snap, "steam:1", cfg, true, true, now.Add(2*time.Millisecond))
	if len(m.moves) != 1 {
		t.Fatal("retransmitted snapshot moved twice")
	}
	copyFrame.Seq++
	snap.Frame = &copyFrame
	snap.FrameAt = now.Add(16 * time.Millisecond)
	l.step(snap, "steam:1", cfg, true, true, snap.FrameAt)
	if len(m.moves) != 2 {
		t.Fatal("fresh frame did not move")
	}
	l.close()
	l.close()
	if !m.closed {
		t.Fatal("mouse was not released")
	}
}

func TestTargetLockGuards(t *testing.T) {
	for _, name := range []string{"disabled", "released", "unfocused", "stale", "future", "disconnected", "offline", "missing", "dead", "team", "no-bone", "outside-fov", "bad-sensitivity", "bad-fov", "missing-view"} {
		t.Run(name, func(t *testing.T) {
			l, m, snap, cfg, now := lockFixture()
			held, focused, view := true, true, "steam:1"
			switch name {
			case "disabled":
				cfg.Enabled = false
			case "released":
				held = false
			case "unfocused":
				focused = false
			case "stale":
				snap.FrameAt = now.Add(-151 * time.Millisecond)
			case "future":
				snap.FrameAt = now.Add(time.Second)
			case "disconnected":
				snap.Status.Connected = false
			case "offline":
				snap.Status.HostOnline = false
			case "missing":
				snap.Frame = nil
			case "dead":
				snap.Frame.Players[0].Flags = 0
			case "team":
				snap.Frame.Players[1].Team = 2
			case "no-bone":
				snap.Frame.Players[1].BoneMask = 0
			case "outside-fov":
				snap.Frame.Players[1].Bones[0].Y = -100
			case "bad-sensitivity":
				cfg.Sensitivity = math.NaN()
			case "bad-fov":
				cfg.FOV = math.Inf(1)
			case "missing-view":
				view = "steam:99"
			}
			l.step(snap, view, cfg, focused, held, now)
			if len(m.moves) != 0 || l.target != "" {
				t.Fatalf("guard failed: %v, %q", m.moves, l.target)
			}
		})
	}
}

func TestTargetLockRetainsTargetAndResetsOnRelease(t *testing.T) {
	l, m, snap, cfg, now := lockFixture()
	l.step(snap, "", cfg, true, true, now)
	old := snap.Frame.Players[1]
	closer := old
	closer.Index, closer.SteamID = 3, 3
	closer.Bones = []Vec3{{X: 100, Y: -1}}
	f := *snap.Frame
	f.Seq++
	f.Players = []Player{f.Players[0], closer, old}
	snap.Frame, snap.FrameAt = &f, now.Add(16*time.Millisecond)
	l.step(snap, "", cfg, true, true, snap.FrameAt)
	if l.target != "steam:2" {
		t.Fatalf("switched target to %s", l.target)
	}
	l.step(snap, "", cfg, true, false, snap.FrameAt)
	if l.target != "" {
		t.Fatal("release retained target")
	}
	newFrame := f
	newFrame.Seq++
	snap.Frame, snap.FrameAt = &newFrame, now.Add(32*time.Millisecond)
	l.step(snap, "", cfg, true, true, snap.FrameAt)
	if l.target != "steam:3" {
		t.Fatalf("reacquire selected %s", l.target)
	}
	for _, move := range m.moves {
		if move[0] < -24 || move[0] > 24 || move[1] < -24 || move[1] > 24 {
			t.Fatal("unbounded move")
		}
	}
}

func TestTargetLockInputFailure(t *testing.T) {
	l, m, snap, cfg, now := lockFixture()
	m.err = errors.New("permission denied")
	got := l.step(snap, "", cfg, true, true, now)
	if got != "Lock: permission denied" || l.target != "" {
		t.Fatalf("failed input status %s", got)
	}
	l.openMouse = func(mouseControlOptions) (mouseController, error) { return nil, errors.New("backend unavailable") }
	l.mouse, l.lastFrame = nil, nil
	if got := l.step(snap, "", cfg, true, true, now); got != "Lock: backend unavailable" {
		t.Fatal(got)
	}
}

func TestTargetLockResetsAcrossCameraAndTargetLoss(t *testing.T) {
	l, m, snap, cfg, now := lockFixture()
	l.step(snap, "", cfg, true, true, now)
	if l.target == "" {
		t.Fatal("initial acquisition failed")
	}
	// Switch to the opposite team through the host-camera option. A retained
	// target from the previous owner must never carry over as a teammate.
	f := *snap.Frame
	f.Seq++
	f.Camera.HostIndex = 2
	f.Players = append([]Player(nil), f.Players...)
	f.Players[1].EyePos = Vec3{X: 100}
	f.Players[1].EyeAngles.Y = 180
	f.Players[0].BoneMask = 1 << boneHead
	f.Players[0].Bones = []Vec3{{}}
	snap.Frame, snap.FrameAt = &f, now.Add(16*time.Millisecond)
	l.step(snap, "", cfg, true, true, snap.FrameAt)
	if l.owner != "steam:2" || l.target != "steam:1" {
		t.Fatalf("camera switch retained stale identities: owner=%s target=%s", l.owner, l.target)
	}
	count := len(m.moves)
	dead := f
	dead.Seq++
	dead.Players = append([]Player(nil), f.Players...)
	dead.Players[0].Flags = 0
	snap.Frame, snap.FrameAt = &dead, now.Add(32*time.Millisecond)
	l.step(snap, "", cfg, true, true, snap.FrameAt)
	if len(m.moves) != count || l.target != "" {
		t.Fatal("dead target received input")
	}
}
