package main

import (
	"image/color"
	"math"
)

func lockRangeRadii(m [16]float32, width, height float32, degrees float64) (float32, float32) {
	scale := math.Tan(degrees * math.Pi / 180)
	return float32(scale) * MatrixXScale(m) * width / 2, float32(scale) * MatrixYScale(m) * height / 2
}

func (s *scene) drawTargetLock(c canvas, m [16]float32, w, h float32, f *Frame) {
	cfg := s.lockSettings
	if !cfg.valid() {
		return
	}
	col, _ := parseRGB(cfg.RangeColor)
	if cfg.ShowRange && cfg.RangeOpacity > 0 {
		col.A = uint8(cfg.RangeOpacity * 255 / 100)
		rx, ry := lockRangeRadii(m, w, h, cfg.FOV)
		if finite(rx) && finite(ry) && rx > 0 && ry > 0 {
			for stroke := 0; stroke < cfg.LineWidth; stroke++ {
				offset := float32(stroke) - float32(cfg.LineWidth-1)/2
				drawLockEllipse(c, w/2, h/2, rx+offset, ry+offset, col)
			}
		}
	}
	if cfg.ShowTarget && s.lockTarget != "" {
		for i := range f.Players {
			p := &f.Players[i]
			if !p.Alive() || playerViewKey(p) != s.lockTarget {
				continue
			}
			point, ok := p.Bone(cfg.boneIndex())
			if !ok {
				return
			}
			screen, ok := Project(m, point, w, h)
			if !ok || screen.X < 0 || screen.X > w || screen.Y < 0 || screen.Y > h {
				return
			}
			col.A = 255
			drawLockEllipse(c, screen.X, screen.Y, 6, 6, col)
			c.Line(screen.X-10, screen.Y, screen.X-4, screen.Y, col)
			c.Line(screen.X+4, screen.Y, screen.X+10, screen.Y, col)
			c.Line(screen.X, screen.Y-10, screen.X, screen.Y-4, col)
			c.Line(screen.X, screen.Y+4, screen.X, screen.Y+10, col)
			return
		}
	}
}

func drawLockEllipse(c canvas, x, y, rx, ry float32, col color.RGBA) {
	if rx <= 0 || ry <= 0 {
		return
	}
	const segments = 128
	previous := Vec2{X: x + rx, Y: y}
	for i := 1; i <= segments; i++ {
		a := float64(i) * 2 * math.Pi / segments
		point := Vec2{X: x + rx*float32(math.Cos(a)), Y: y + ry*float32(math.Sin(a))}
		c.Line(previous.X, previous.Y, point.X, point.Y, col)
		previous = point
	}
}
