//go:build raylib

// Package ui draws 2D HUD overlays (compass, FPS, debug text).
// Map overlay lives in render; call that separately from the game loop.
package ui

import (
	"fmt"
	"math"

	"maze/internal/config"
	"maze/internal/world"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// HUD options for what to draw this frame.
type Options struct {
	ShowCompass bool
	ShowFPS     bool
	ShowDebug   bool // phase / wall height / seed line
}

// OptionsFromConfig builds Options from cfg (runtime map toggle is separate).
func OptionsFromConfig(cfg config.Config) Options {
	return Options{
		ShowCompass: cfg.ShowCompass,
		ShowFPS:     cfg.ShowFPS,
		ShowDebug:   true, // useful during development; hide later if desired
	}
}

// Draw renders optional compass, FPS, and debug phase text after EndMode3D.
// Call after render.Draw (and optionally render.DrawMapOverlay).
func Draw(w *world.World, cfg config.Config, opts Options) {
	if w == nil {
		return
	}

	if opts.ShowDebug {
		drawDebug(w)
	}
	if opts.ShowCompass {
		drawCompass(w)
	}
	if opts.ShowFPS {
		// Bottom-left so the top-right map panel never covers the counter.
		sh := rl.GetScreenHeight()
		if sh <= 0 {
			sh = cfg.WindowH
		}
		rl.DrawFPS(16, int32(sh)-28)
	}
}

func drawDebug(w *world.World) {
	snap := w.Player()
	line := fmt.Sprintf("phase=%s  wall=%.2f  seed=%d  invert=%v  cell=%d,%d",
		w.Phase(), w.WallHeight(), w.Maze().Seed, w.Invert(),
		snap.CellX, snap.CellY)
	rl.DrawText(line, 16, 16, 20, rl.RayWhite)
}

// Compass layout: top-left below debug line.
const (
	compassCX     float32 = 56
	compassCY     float32 = 96
	compassRadius float32 = 36
)

func drawCompass(w *world.World) {
	yaw := w.Player().Yaw
	cx, cy, r := compassCX, compassCY, compassRadius

	// Disk + ring.
	rl.DrawCircleV(rl.NewVector2(cx, cy), r, rl.NewColor(0, 0, 0, 150))
	rl.DrawCircleLinesV(rl.NewVector2(cx, cy), r, rl.NewColor(200, 200, 200, 220))

	// Cardinal labels rotated so the player's facing is toward the top of the circle.
	// World yaw: 0 = South, π/2 = East, π = North, −π/2 = West.
	// Screen angle 0 = up (−Y). North's screen angle = yaw − π (see package comment).
	type card struct {
		label string
		wyaw  float64 // world yaw of that direction
		col   rl.Color
	}
	cards := []card{
		{"N", math.Pi, rl.Red},
		{"E", math.Pi / 2, rl.RayWhite},
		{"S", 0, rl.RayWhite},
		{"W", -math.Pi / 2, rl.RayWhite},
	}
	for _, c := range cards {
		// Angle from top of compass for this world direction.
		ang := float64(yaw) - c.wyaw
		// Screen: 0 = up → x = sin(ang), y = −cos(ang)
		lx := cx + float32(math.Sin(ang))*r*0.72
		ly := cy - float32(math.Cos(ang))*r*0.72
		// Center the single-character label roughly on the point.
		tw := rl.MeasureText(c.label, 14)
		rl.DrawText(c.label, int32(lx)-tw/2, int32(ly)-7, 14, c.col)
	}

	// Needle tip toward current facing (always up on a heading-up compass):
	// short fixed "forward" tick at top for readability.
	tip := rl.NewVector2(cx, cy-r*0.55)
	baseL := rl.NewVector2(cx-5, cy+4)
	baseR := rl.NewVector2(cx+5, cy+4)
	rl.DrawTriangle(tip, baseL, baseR, rl.SkyBlue)

	// Center dot.
	rl.DrawCircleV(rl.NewVector2(cx, cy), 3, rl.RayWhite)
}
