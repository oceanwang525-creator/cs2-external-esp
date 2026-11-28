package main

import (
	"fmt"
	"math"
	"time"
)

// Settings are session-only. The sensitivity must match the controlled game.
type targetLockSettings struct {
	Enabled     bool
	Sensitivity float64
	FOV         float64
}

func (s targetLockSettings) valid() bool {
	return finite(float32(s.Sensitivity)) && s.Sensitivity >= 0.1 && s.Sensitivity <= 10 &&
		finite(float32(s.FOV)) && s.FOV >= 1 && s.FOV <= 30
}

type targetLock struct {
	mouse     mouseController
	openMouse func(mouseControlOptions) (mouseController, error)
	target    string
	view      string
	owner     string
	lastFrame *Frame
	lastMove  time.Time
	fractionX float64
	fractionY float64
	status    string
	settings  targetLockSettings
}

func newTargetLock() *targetLock {
	return &targetLock{openMouse: newMouseController}
}

func (l *targetLock) close() {
	if l.mouse != nil {
		l.mouse.Close()
		l.mouse = nil
	}
}

func (l *targetLock) reset() {
	l.target, l.view, l.owner = "", "", ""
	l.lastMove = time.Time{}
	l.fractionX, l.fractionY = 0, 0
}

// step consumes each newly received snapshot once. It never uses the display
// interpolation buffer, whose intentional delay would feed back old angles.
func (l *targetLock) step(snap RelaySnapshot, view string, cfg targetLockSettings, foreground, held bool, now time.Time) (status string) {
	defer func() { l.status = status }()
	if cfg != l.settings {
		l.reset()
		l.settings = cfg
	}
	ready := cfg.Enabled && cfg.valid() && foreground && held && snap.Status.Connected &&
		snap.Status.HostOnline && snap.Frame != nil && !snap.FrameAt.IsZero() &&
		now.Sub(snap.FrameAt) >= 0 && now.Sub(snap.FrameAt) <= 150*time.Millisecond
	if !ready {
		l.reset()
		l.lastFrame = snap.Frame
		switch {
		case !cfg.Enabled:
			return "Lock OFF"
		case !cfg.valid():
			return "Lock: invalid sensitivity / FOV"
		case !foreground:
			return "Lock: focus the mapped game window"
		case !held:
			return "Lock READY: hold right mouse | F12 stop"
		default:
			return "Lock: waiting for fresh host data"
		}
	}
	f := snap.Frame
	if l.view != view {
		l.reset()
		l.view = view
	}
	if l.lastFrame != nil && (l.lastFrame == f ||
		(l.lastFrame.Seq == f.Seq && l.lastFrame.HostTimeMS == f.HostTimeMS)) {
		return l.status
	}
	l.lastFrame = f
	owner := f.PlayerByIndex(int(f.Camera.HostIndex))
	if view != "" {
		owner = nil
		for i := range f.Players {
			if playerViewKey(&f.Players[i]) == view {
				owner = &f.Players[i]
				break
			}
		}
	}
	if owner == nil || !owner.Alive() || owner.Health == 0 || (owner.Team != 2 && owner.Team != 3) {
		l.reset()
		return "Lock: selected player unavailable or dead"
	}
	if key := playerViewKey(owner); key != l.owner {
		l.reset()
		l.view, l.owner = view, key
	}
	var target *Player
	var errorAngles Vec2
	best := cfg.FOV
	for i := range f.Players {
		p := &f.Players[i]
		if p.Index == owner.Index || !p.Alive() || p.Health == 0 || (p.Team != 2 && p.Team != 3) || p.Team == owner.Team {
			continue
		}
		head, ok := p.Bone(boneHead)
		if !ok {
			continue
		}
		delta, ok := aimError(owner.EyePos, owner.EyeAngles, head)
		distance := math.Hypot(float64(delta.X), float64(delta.Y))
		if !ok || distance > cfg.FOV {
			continue
		}
		if playerViewKey(p) == l.target {
			target, errorAngles = p, delta
			break
		}
		if distance <= best {
			best, target, errorAngles = distance, p, delta
		}
	}
	if target == nil {
		l.reset()
		return "Lock: no enemy head inside FOV"
	}
	key := playerViewKey(target)
	if key != l.target {
		l.fractionX, l.fractionY = 0, 0
		l.lastMove = time.Time{}
		l.target = key
	}
	if l.mouse == nil {
		var err error
		l.mouse, err = l.openMouse(mouseControlOptions{MaxStepDelta: 24, NoCoalesce: true})
		if err != nil {
			return "Lock: " + err.Error()
		}
	}
	dt := 1.0 / 60
	if !l.lastMove.IsZero() {
		dt = now.Sub(l.lastMove).Seconds()
	}
	l.lastMove = now
	// CS2 default m_yaw and m_pitch are 0.022 degrees per sensitivity unit.
	// Positive mouse X turns right (negative Source yaw), positive Y looks down.
	gain := min(0.25, max(0, 1-math.Exp(-dt/0.12)))
	scale := gain / (0.022 * cfg.Sensitivity)
	x := min(24.0, max(-24.0, -float64(errorAngles.Y)*scale+l.fractionX))
	y := min(24.0, max(-24.0, float64(errorAngles.X)*scale+l.fractionY))
	dx, dy := int32(math.Round(x)), int32(math.Round(y))
	l.fractionX, l.fractionY = x-float64(dx), y-float64(dy)
	if err := l.mouse.MoveRelative(dx, dy); err != nil {
		l.reset()
		return "Lock: " + err.Error()
	}
	return fmt.Sprintf("Lock: %s | F12 stop", playerLabelReplacer.Replace(target.Name))
}

func aimError(eye Vec3, angles Vec2, point Vec3) (Vec2, bool) {
	dx, dy, dz := float64(point.X-eye.X), float64(point.Y-eye.Y), float64(point.Z-eye.Z)
	horizontal := math.Hypot(dx, dy)
	if !finite(float32(horizontal)) || !finite(float32(dz)) || horizontal < 0.001 || !finite(angles.X) || !finite(angles.Y) {
		return Vec2{}, false
	}
	pitch := -math.Atan2(dz, horizontal)*180/math.Pi - float64(angles.X)
	yaw := math.Remainder(math.Atan2(dy, dx)*180/math.Pi-float64(angles.Y), 360)
	return Vec2{X: float32(pitch), Y: float32(yaw)}, true
}
