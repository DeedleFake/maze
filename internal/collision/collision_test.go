package collision

import (
	"math"
	"math/rand/v2"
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

// assertClearance checks min distance to any wall segment is ≥ radius − eps.
func assertClearance(t *testing.T, g *maze.Grid, cs float32, p Vec2, radius, eps float32) {
	t.Helper()
	d := MinClearance(g, cs, p)
	if d+eps < radius {
		t.Fatalf("clearance %v < radius %v at pos=%+v (penetration %v)", d, radius, p, radius-d)
	}
}

func TestEndpointSkirtNoPenetration(t *testing.T) {
	// Two cells side by side with the shared vertical wall kept (sealed).
	// Skirting the south endpoint of that wall: axis-only sweep lets X cross
	// the midplane while Z is past the segment, then Z enters long-range with
	// broken X clearance. Depenetration must keep dist ≥ r.
	g := sealedGrid(2, 2)
	// Open a path around the south side of the shared wall so we can approach
	// the endpoint from cell (0,1) without other walls boxing us incorrectly.
	// Shared wall: East of (0,0) / West of (1,0) at x=1, z∈[-1,1].
	// Leave that wall; open south cells for approach room.
	g.RemoveWall(0, 0, maze.South) // (0,0)↔(0,1)
	g.RemoveWall(1, 0, maze.South) // (1,0)↔(1,1)
	g.RemoveWall(0, 1, maze.East)  // open south of shared wall between (0,1)-(1,1)

	const cs, r float32 = 2, 0.4
	// South endpoint of shared wall is (1, 1). Start just south-west of it,
	// still with clearance ≥ r (dist to endpoint and to other walls).
	// Cell centers: (0,0)->(0,0), (0,1)->(0,2). Endpoint (1,1).
	pos := Vec2{X: 0.55, Z: 1.45}
	// dist to endpoint (1,1): hypot(0.45,0.45)≈0.636 > r
	assertClearance(t, g, cs, pos, r, 1e-4)

	// Diagonal: +X across wall plane, −Z toward segment interior.
	got := MoveWithCollision(g, cs, pos, Vec2{X: 0.9, Z: -0.7}, r)
	assertClearance(t, g, cs, got, r, 1e-3)
}

func TestCornerOrbitKeepsRadius(t *testing.T) {
	// Walk around the inside of a sealed cell with many small diagonal steps
	// that skim the NE corner (classic endpoint failure of pure axis clamp).
	g := sealedGrid(1, 1)
	const cs, r float32 = 2, 0.4
	pos := Vec2{X: 0, Z: 0}
	// Series of NE steps that push toward the corner (1,1) midplanes.
	for i := 0; i < 80; i++ {
		pos = MoveWithCollision(g, cs, pos, Vec2{X: 0.08, Z: 0.08}, r)
		assertClearance(t, g, cs, pos, r, 1e-3)
	}
	// Should be parked near the NE corner clearance arc, not at (0.6,0.6) only.
	if pos.X < 0.4 || pos.Z < 0.4 {
		t.Fatalf("expected progress toward NE, got %+v", pos)
	}
}

func TestReviewReproLargeDiagonalNearEndpoint(t *testing.T) {
	// Review evidence sketch: large diagonal near a vertical wall endpoint.
	// West wall of cell(1,10) at x=1, z∈[19,21] (cs=2).
	g := sealedGrid(3, 12)
	// Open a north-south corridor in column 1 for approach room; keep West(1,10).
	for y := 0; y < 11; y++ {
		g.RemoveWall(1, y, maze.South)
	}
	if !g.HasWall(1, 10, maze.West) {
		t.Fatal("expected West wall at (1,10)")
	}
	const cs, r float32 = 2, 0.4
	// before≈(1.96, 21.61) Δ≈(-1.26, -0.80) from review (may start slightly overlapping).
	before := depenetrate(g, cs, Vec2{X: 1.96, Z: 21.61}, r)
	assertClearance(t, g, cs, before, r, 1e-3)
	after := MoveWithCollision(g, cs, before, Vec2{X: -1.26, Z: -0.80}, r)
	assertClearance(t, g, cs, after, r, 1e-3)
}

func TestPlaySizedRandomWalkClearance(t *testing.T) {
	// Stress: play defaults CellSize=2, speed=CellSize/MoveSeconds=4, 60 FPS → Δ≈0.067.
	gen := maze.RecursiveBacktracker{}
	g, err := gen.Generate(16, 16, 1)
	if err != nil {
		t.Fatal(err)
	}
	const cs, r float32 = 2, 0.4
	const step float32 = 4.0 / 60.0 // play-sized
	pos := Vec2{X: float32(g.Start.X) * cs, Z: float32(g.Start.Y) * cs}
	assertClearance(t, g, cs, pos, r, 1e-3)

	rng := rand.New(rand.NewPCG(1, 2))
	// 8-way unit directions (axis + diagonal).
	dirs := []Vec2{
		{1, 0}, {-1, 0}, {0, 1}, {0, -1},
		{1, 1}, {1, -1}, {-1, 1}, {-1, -1},
	}
	const nSteps = 20000
	minClear := float32(math.Inf(1))
	for i := 0; i < nSteps; i++ {
		d := dirs[rng.IntN(len(dirs))]
		// Normalize diagonals.
		if d.X != 0 && d.Z != 0 {
			inv := float32(1 / math.Sqrt2)
			d.X *= inv
			d.Z *= inv
		}
		pos = MoveWithCollision(g, cs, pos, Vec2{X: d.X * step, Z: d.Z * step}, r)
		c := MinClearance(g, cs, pos)
		if c < minClear {
			minClear = c
		}
		if c+1e-3 < r {
			t.Fatalf("step %d: clearance %v < r=%v at %+v", i, c, r, pos)
		}
	}
	if minClear+1e-3 < r {
		t.Fatalf("min clearance over walk %v < r=%v", minClear, r)
	}
	t.Logf("random walk min clearance=%v (r=%v) after %d steps", minClear, r, nSteps)
}

func TestLargeDeltaCornerNoTunnel(t *testing.T) {
	// Optional large-Δ stress: jump diagonally at a sealed-cell corner.
	g := sealedGrid(1, 1)
	const cs, r float32 = 2, 0.4
	pos := Vec2{X: 0, Z: 0}
	got := MoveWithCollision(g, cs, pos, Vec2{X: 3, Z: 3}, r)
	assertClearance(t, g, cs, got, r, 1e-3)
	// Must remain inside the cell clearance box (can't sit beyond midplanes + r on far side).
	if got.X > 1+r || got.Z > 1+r {
		t.Fatalf("large-Δ corner tunnel: %+v", got)
	}
	if got.X < -1-r || got.Z < -1-r {
		t.Fatalf("large-Δ corner tunnel negative: %+v", got)
	}
}
