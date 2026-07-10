package collision

import (
	"math"
	"testing"

	"maze/internal/maze"
)

// sealedGrid is a w×h maze with every wall present (like agent tests).
func sealedGrid(w, h int) *maze.Grid {
	g := &maze.Grid{
		Width:  w,
		Height: h,
		Cells:  make([]maze.Cell, w*h),
	}
	for i := range g.Cells {
		g.Cells[i].Walls = maze.WallAll
	}
	return g
}

// openCorridor opens a single east-west passage through row midY of a sealed grid.
func openCorridor(g *maze.Grid, midY int) {
	for x := 0; x < g.Width-1; x++ {
		g.RemoveWall(x, midY, maze.East)
	}
}

func TestMoveWithCollisionNilGridAppliesDelta(t *testing.T) {
	pos := Vec2{X: 1, Z: 2}
	got := MoveWithCollision(nil, 2, pos, Vec2{X: 3, Z: -1}, 0.4)
	if got.X != 4 || got.Z != 1 {
		t.Fatalf("got %+v want {4,1}", got)
	}
}

func TestMoveWithCollisionFreeSpace(t *testing.T) {
	// 3×3 with only center open as a plus: remove walls from center to four dirs.
	g := sealedGrid(3, 3)
	for _, d := range []maze.Dir{maze.North, maze.East, maze.South, maze.West} {
		g.RemoveWall(1, 1, d)
	}
	const cs, r float32 = 2, 0.4
	// Center of cell (1,1) at (2,2).
	pos := Vec2{X: 2, Z: 2}
	// Small move east stays free.
	got := MoveWithCollision(g, cs, pos, Vec2{X: 0.2, Z: 0}, r)
	if math.Abs(float64(got.X-2.2)) > 1e-4 || math.Abs(float64(got.Z-2)) > 1e-4 {
		t.Fatalf("free move got %+v want ~{2.2,2}", got)
	}
}

func TestMoveWithCollisionStopsAtWall(t *testing.T) {
	// Single cell fully sealed: walls on all four sides at ±half cellSize from center.
	g := sealedGrid(1, 1)
	const cs, r float32 = 2, 0.4
	// Cell center (0,0). North wall at z=-1; East at x=1; South z=1; West x=-1.
	pos := Vec2{X: 0, Z: 0}
	// Try to walk through the east wall.
	got := MoveWithCollision(g, cs, pos, Vec2{X: 5, Z: 0}, r)
	// Max X ≈ east midplane − radius = 1 − 0.4 = 0.6
	if got.X > 0.61 {
		t.Fatalf("penetrated east wall: X=%v want ≤0.6", got.X)
	}
	if got.X < 0.55 {
		t.Fatalf("stopped too early: X=%v want ~0.6", got.X)
	}
	if math.Abs(float64(got.Z)) > 1e-4 {
		t.Fatalf("Z drifted: %v", got.Z)
	}
}

func TestMoveWithCollisionSlideAlongWall(t *testing.T) {
	// Corridor along X in row 0 of 3×1: open E between cells, sealed N/S.
	g := sealedGrid(3, 1)
	openCorridor(g, 0)
	const cs, r float32 = 2, 0.4
	// Center of cell (1,0) at (2,0).
	pos := Vec2{X: 2, Z: 0}
	// Diagonal into north wall (+Z is south; north is −Z). Push into north while moving east.
	// North wall at z = -1. From z=0, delta Z = -5 hits north; delta X = 1 should slide.
	got := MoveWithCollision(g, cs, pos, Vec2{X: 1, Z: -5}, r)
	// Z should stop at north midplane + radius = -1 + 0.4 = -0.6
	if got.Z < -0.65 || got.Z > -0.55 {
		t.Fatalf("slide Z=%v want ~-0.6 (against north wall)", got.Z)
	}
	// X should still advance (slide along wall).
	if got.X < 2.5 {
		t.Fatalf("expected X slide progress, got X=%v (start 2)", got.X)
	}
}

func TestMoveWithCollisionNoTunnelThroughThinWall(t *testing.T) {
	// Two cells side by side with shared wall still present (sealed).
	g := sealedGrid(2, 1)
	// Do NOT open East of (0,0) — solid wall between cells.
	const cs, r float32 = 2, 0.4
	// Start in cell (0,0) center (0,0), jump far past the wall into cell (1,0).
	pos := Vec2{X: 0, Z: 0}
	got := MoveWithCollision(g, cs, pos, Vec2{X: 4, Z: 0}, r)
	// East wall of cell 0 at x = +1; stop at 1 − r = 0.6.
	if got.X > 0.65 {
		t.Fatalf("tunneled through wall: X=%v want ≤0.6", got.X)
	}
}

func TestMoveWithCollisionCorner(t *testing.T) {
	// Single sealed cell: try to move into the NE corner.
	g := sealedGrid(1, 1)
	const cs, r float32 = 2, 0.4
	pos := Vec2{X: 0, Z: 0}
	got := MoveWithCollision(g, cs, pos, Vec2{X: 5, Z: 5}, r)
	// Both axes should clamp to ~0.6
	if got.X > 0.65 || got.Z > 0.65 {
		t.Fatalf("corner penetrate: got %+v want X,Z ≤0.6", got)
	}
	if got.X < 0.5 || got.Z < 0.5 {
		t.Fatalf("corner over-clamped: got %+v", got)
	}
}

func TestMoveWithCollisionZeroRadiusStopsAtPlane(t *testing.T) {
	// r=0 still sweep-clamps to the wall midplane (no clearance inset).
	g := sealedGrid(1, 1)
	const cs float32 = 2
	pos := Vec2{X: 0, Z: 0}
	got := MoveWithCollision(g, cs, pos, Vec2{X: 5, Z: 0}, 0)
	// East wall at x=1.
	if got.X > 1.01 || got.X < 0.99 {
		t.Fatalf("zero-radius stop: X=%v want ~1 (wall plane)", got.X)
	}
}
