//go:build raylib

package render

import (
	"math"

	"maze/internal/maze"
	"maze/internal/world"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Classic 2D map color legend (Windows 3D Maze).
var (
	mapWallColor   = rl.White
	mapPlayerColor = rl.Blue
	mapStartColor  = rl.Red
	mapExitColor   = rl.Green
	mapRockColor   = rl.White
	mapLogoColor   = rl.White
	mapRatColor    = rl.Orange
	mapBorderColor = rl.NewColor(80, 80, 80, 200)
	mapPanelColor  = rl.NewColor(0, 0, 0, 140)
)

// defaultMapOverlaySize is the design target size in pixels (top-right panel).
const defaultMapOverlaySize float32 = 200

// mapMargin is inset from the screen edge.
const mapMargin float32 = 12

// DrawMapOverlay draws the classic 2D vector plan after EndMode3D.
//
// Layout: top-right panel ~200px. Scale = overlaySize / max(width, height).
// Grid (+X East, +Y South) maps to screen (+X right, +Y down).
//
// Colors: walls white; player blue triangle; start red; exit green;
// rocks white rotating; logos white static; rat orange.
func DrawMapOverlay(w *world.World, overlaySize float32) {
	if w == nil {
		return
	}
	g := w.Maze()
	if g == nil || g.Width <= 0 || g.Height <= 0 {
		return
	}
	if overlaySize <= 0 {
		overlaySize = defaultMapOverlaySize
	}

	sw := float32(rl.GetScreenWidth())
	// sh unused for placement (top-right); kept available if layout changes.

	// Fit maze in panel with a small inner pad so wall lines are not clipped.
	pad := float32(8)
	inner := overlaySize - 2*pad
	if inner < 8 {
		inner = overlaySize
		pad = 0
	}
	maxDim := float32(g.Width)
	if float32(g.Height) > maxDim {
		maxDim = float32(g.Height)
	}
	cellPx := inner / maxDim

	// Maze drawing size (may be smaller than panel on non-square mazes).
	mazeW := cellPx * float32(g.Width)
	mazeH := cellPx * float32(g.Height)

	// Panel top-right; maze centered inside the panel.
	panelX := sw - overlaySize - mapMargin
	panelY := mapMargin
	originX := panelX + pad + (inner-mazeW)*0.5
	originY := panelY + pad + (inner-mazeH)*0.5

	// Semi-transparent panel background + border.
	rl.DrawRectangle(
		int32(panelX), int32(panelY),
		int32(overlaySize), int32(overlaySize),
		mapPanelColor,
	)
	rl.DrawRectangleLines(
		int32(panelX), int32(panelY),
		int32(overlaySize), int32(overlaySize),
		mapBorderColor,
	)

	// Wall segments (undirected, each once).
	// Cell corner (cx, cy) in pixel space: origin + (cx, cy)*cellPx.
	// North edge of (x,y): (x,y)→(x+1,y); West: (x,y)→(x,y+1); etc.
	for _, e := range UndirectedWallEdges(g) {
		x0, y0, x1, y1 := wallEndpoints(e)
		p0 := rl.NewVector2(originX+x0*cellPx, originY+y0*cellPx)
		p1 := rl.NewVector2(originX+x1*cellPx, originY+y1*cellPx)
		rl.DrawLineEx(p0, p1, 1.5, mapWallColor)
	}

	// Props: start / exit / rocks / logos (rat is a live agent below).
	rockAngle := float32(rl.GetTime() * rockSpinDegPerSec) // degrees, same as 3D rocks
	for _, p := range w.Props() {
		if !p.Alive {
			continue
		}
		cx := originX + (float32(p.CellX)+0.5)*cellPx
		cy := originY + (float32(p.CellY)+0.5)*cellPx
		r := cellPx * 0.22
		switch p.Kind {
		case world.PropStart:
			rl.DrawCircleV(rl.NewVector2(cx, cy), r, mapStartColor)
		case world.PropExit:
			rl.DrawCircleV(rl.NewVector2(cx, cy), r, mapExitColor)
		case world.PropRock:
			// White rotating diamond (4-gon).
			rl.DrawPoly(rl.NewVector2(cx, cy), 4, r, rockAngle, mapRockColor)
		case world.PropLogo:
			// White static square (axis-aligned 4-gon).
			rl.DrawPoly(rl.NewVector2(cx, cy), 4, r*0.85, 45, mapLogoColor)
		}
	}

	// Rat agent (orange dot when present).
	// World cell center (cx*cs, cy*cs) → map (origin + (cx+0.5)*cellPx).
	if rat, ok := w.Rat(); ok {
		cellSize := w.CellSize()
		if cellSize <= 0 {
			cellSize = 2
		}
		rx := originX + (rat.WorldPos.X/cellSize+0.5)*cellPx
		ry := originY + (rat.WorldPos.Z/cellSize+0.5)*cellPx
		rl.DrawCircleV(rl.NewVector2(rx, ry), cellPx*0.18, mapRatColor)
	}

	// Player: blue triangle pointing along yaw.
	// Yaw 0 faces +Z (South) = +Y on map; forward = (sin yaw, cos yaw) in map (x,y).
	snap := w.Player()
	cellSize := w.CellSize()
	if cellSize <= 0 {
		cellSize = 2
	}
	px := originX + (snap.WorldPos.X/cellSize+0.5)*cellPx
	py := originY + (snap.WorldPos.Z/cellSize+0.5)*cellPx
	drawPlayerTriangle(px, py, snap.Yaw, cellPx*0.42, mapPlayerColor)
}

// wallEndpoints returns cell-corner coords for an undirected wall edge.
func wallEndpoints(e WallEdge) (x0, y0, x1, y1 float32) {
	x, y := float32(e.X), float32(e.Y)
	switch e.Dir {
	case maze.North:
		return x, y, x + 1, y
	case maze.West:
		return x, y, x, y + 1
	case maze.East:
		return x + 1, y, x + 1, y + 1
	case maze.South:
		return x, y + 1, x + 1, y + 1
	default:
		return x, y, x, y
	}
}

// drawPlayerTriangle draws a filled isosceles triangle at (cx,cy) pointing along yaw.
//
// Vertices are submitted counter-clockwise (tip → left → right) so the triangle
// is not culled by raylib's default GL_CULL_FACE after EndMode3D.
func drawPlayerTriangle(cx, cy, yaw, size float32, col rl.Color) {
	// Forward in map space (matches agent/render: +X East, +Z South → map +Y).
	fx := float32(math.Sin(float64(yaw)))
	fy := float32(math.Cos(float64(yaw)))
	// Player-right perpendicular: (fx,fy) rotated +90° in map space.
	rx, ry := -fy, fx

	tip := rl.NewVector2(cx+fx*size, cy+fy*size)
	// Base: left = −rightPerp, right = +rightPerp (names match player sides).
	left := rl.NewVector2(cx-fx*size*0.55-rx*size*0.45, cy-fy*size*0.55-ry*size*0.45)
	right := rl.NewVector2(cx-fx*size*0.55+rx*size*0.45, cy-fy*size*0.55+ry*size*0.45)
	rl.DrawTriangle(tip, left, right, col)
}
