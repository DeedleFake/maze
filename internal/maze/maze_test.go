package maze

import (
	"fmt"
	"image"
	"testing"
)

func TestDirOpposite(t *testing.T) {
	if North.Opposite() != South || South.Opposite() != North {
		t.Fatalf("North/South opposite failed")
	}
	if East.Opposite() != West || West.Opposite() != East {
		t.Fatalf("East/West opposite failed")
	}
}

func TestRemoveWallDualUpdate(t *testing.T) {
	g := &Grid{
		Width:  2,
		Height: 2,
		Cells:  make([]Cell, 4),
	}
	for i := range g.Cells {
		g.Cells[i].Walls = WallAll
	}

	// Horizontal dual update: East of (0,0) ↔ West of (1,0).
	g.RemoveWall(0, 0, East)
	if g.HasWall(0, 0, East) {
		t.Fatal("expected East wall cleared on (0,0)")
	}
	if g.HasWall(1, 0, West) {
		t.Fatal("expected West wall cleared on neighbor (1,0)")
	}
	// Unrelated edges on (0,0) stay.
	if !g.HasWall(0, 0, North) || !g.HasWall(0, 0, South) || !g.HasWall(0, 0, West) {
		t.Fatal("unexpected wall cleared on (0,0)")
	}
	// Unrelated cell stays fully walled.
	if g.At(1, 1).Walls != WallAll {
		t.Fatalf("unrelated cell (1,1) changed: got %b want WallAll", g.At(1, 1).Walls)
	}

	// Vertical dual update: South of (0,0) ↔ North of (0,1).
	g.RemoveWall(0, 0, South)
	if g.HasWall(0, 0, South) {
		t.Fatal("expected South wall cleared on (0,0)")
	}
	if g.HasWall(0, 1, North) {
		t.Fatal("expected North wall cleared on neighbor (0,1)")
	}
	// Other bits on (0,1) stay.
	if !g.HasWall(0, 1, East) || !g.HasWall(0, 1, South) || !g.HasWall(0, 1, West) {
		t.Fatal("unexpected wall cleared on (0,1)")
	}

	// Boundary no-op: outer walls stay.
	g.RemoveWall(0, 0, North)
	if !g.HasWall(0, 0, North) {
		t.Fatal("boundary North wall must remain")
	}
	g.RemoveWall(0, 0, West)
	if !g.HasWall(0, 0, West) {
		t.Fatal("boundary West wall must remain")
	}

	// OOB origin is a no-op (does not panic).
	g.RemoveWall(-1, 0, East)
	g.RemoveWall(0, -1, South)
	g.RemoveWall(99, 99, North)
}

func TestGenerateInvalidDimensions(t *testing.T) {
	var rb RecursiveBacktracker
	for _, tc := range []struct{ w, h int }{
		{0, 8}, {-1, 8}, {8, 0}, {8, -2}, {0, 0},
		{MaxDim + 1, 8}, {8, MaxDim + 1}, {MaxDim + 1, MaxDim + 1},
	} {
		if _, err := rb.Generate(tc.w, tc.h, 1); err == nil {
			t.Fatalf("Generate(%d,%d) expected error", tc.w, tc.h)
		}
	}
	// MaxDim is accepted.
	if _, err := rb.Generate(MaxDim, MaxDim, 1); err != nil {
		t.Fatalf("Generate(%d,%d) should succeed: %v", MaxDim, MaxDim, err)
	}
}

func TestPerfectMazeInvariants(t *testing.T) {
	var rb RecursiveBacktracker
	sizes := []image.Point{
		{1, 1},
		{2, 2},
		{3, 5},
		{8, 8},
		{16, 16},
		{7, 11},
	}
	seeds := []int64{0, 1, 42, 123456789}

	for _, sz := range sizes {
		for _, seed := range seeds {
			t.Run(fmt.Sprintf("%dx%d/seed=%d", sz.X, sz.Y, seed), func(t *testing.T) {
				g, err := rb.Generate(sz.X, sz.Y, seed)
				if err != nil {
					t.Fatalf("Generate: %v", err)
				}
				if g.Width != sz.X || g.Height != sz.Y {
					t.Fatalf("size mismatch: got %dx%d want %dx%d", g.Width, g.Height, sz.X, sz.Y)
				}
				if g.Seed != seed {
					t.Fatalf("seed: got %d want %d", g.Seed, seed)
				}
				assertConnectivity(t, g)
				assertPassageCount(t, g)
				assertWallSymmetry(t, g)
				assertBoundaryWalls(t, g)
				assertStartExitInBounds(t, g)
			})
		}
	}
}

func TestGenerateDeterministic(t *testing.T) {
	var rb RecursiveBacktracker
	const w, h = 12, 10
	const seed int64 = 99

	a, err := rb.Generate(w, h, seed)
	if err != nil {
		t.Fatal(err)
	}
	b, err := rb.Generate(w, h, seed)
	if err != nil {
		t.Fatal(err)
	}
	if a.Start != b.Start || a.Exit != b.Exit {
		t.Fatalf("start/exit differ: a=%v/%v b=%v/%v", a.Start, a.Exit, b.Start, b.Exit)
	}
	if len(a.Cells) != len(b.Cells) {
		t.Fatal("cell count mismatch")
	}
	for i := range a.Cells {
		if a.Cells[i].Walls != b.Cells[i].Walls {
			t.Fatalf("cell %d walls differ: %b vs %b", i, a.Cells[i].Walls, b.Cells[i].Walls)
		}
	}
}

func TestStartExitPreferDiameter(t *testing.T) {
	// On non-trivial mazes Start and Exit should be a full BFS diameter pair.
	var rb RecursiveBacktracker
	g, err := rb.Generate(16, 16, 7)
	if err != nil {
		t.Fatal(err)
	}
	if g.Start == g.Exit {
		t.Fatalf("expected distinct start/exit on 16x16, both %v", g.Start)
	}
	// Exit is farthest from Start.
	distStart := bfsDistances(g, g.Start)
	maxFromStart := maxDist(distStart)
	if distStart[g.Exit.Y*g.Width+g.Exit.X] != maxFromStart {
		t.Fatalf("Exit not farthest from Start: dist=%d max=%d",
			distStart[g.Exit.Y*g.Width+g.Exit.X], maxFromStart)
	}
	// Start is farthest from Exit (full diameter endpoints).
	distExit := bfsDistances(g, g.Exit)
	maxFromExit := maxDist(distExit)
	if distExit[g.Start.Y*g.Width+g.Start.X] != maxFromExit {
		t.Fatalf("Start not farthest from Exit: dist=%d max=%d",
			distExit[g.Start.Y*g.Width+g.Start.X], maxFromExit)
	}
}

func TestPassableAndNeighbors(t *testing.T) {
	// Hand-made 3×3 fully walled: Neighbors ignores walls; Passable all false.
	g := &Grid{
		Width:  3,
		Height: 3,
		Cells:  make([]Cell, 9),
	}
	for i := range g.Cells {
		g.Cells[i].Walls = WallAll
	}

	// Exact neighbor sets (4-connected geometry only).
	assertPointSet(t, "corner (0,0)", g.Neighbors(0, 0),
		image.Pt(1, 0), image.Pt(0, 1))
	assertPointSet(t, "corner (2,2)", g.Neighbors(2, 2),
		image.Pt(2, 1), image.Pt(1, 2))
	assertPointSet(t, "edge (1,0)", g.Neighbors(1, 0),
		image.Pt(0, 0), image.Pt(2, 0), image.Pt(1, 1))
	assertPointSet(t, "interior (1,1)", g.Neighbors(1, 1),
		image.Pt(1, 0), image.Pt(2, 1), image.Pt(1, 2), image.Pt(0, 1))

	// Fully walled: no passable edges.
	for y := 0; y < g.Height; y++ {
		for x := 0; x < g.Width; x++ {
			for d := North; d <= West; d++ {
				if g.Passable(x, y, d) {
					t.Fatalf("Passable(%d,%d,%v) true on fully walled grid", x, y, d)
				}
			}
		}
	}

	// Open one internal edge and check Passable both ways (dual storage).
	g.RemoveWall(1, 1, East) // opens (1,1)↔(2,1)
	if !g.Passable(1, 1, East) {
		t.Fatal("expected Passable east after RemoveWall")
	}
	if !g.Passable(2, 1, West) {
		t.Fatal("expected Passable west on neighbor after dual update")
	}
	if g.Passable(1, 1, North) || g.Passable(1, 1, South) || g.Passable(1, 1, West) {
		t.Fatal("unexpected passable direction after single carve")
	}
	// Neighbors still ignores walls (interior still has 4 geometric neighbors).
	assertPointSet(t, "interior after carve", g.Neighbors(1, 1),
		image.Pt(1, 0), image.Pt(2, 1), image.Pt(1, 2), image.Pt(0, 1))

	// Generated maze: Passable matches !HasWall && InBounds.
	var rb RecursiveBacktracker
	gen, err := rb.Generate(4, 4, 3)
	if err != nil {
		t.Fatal(err)
	}
	for y := 0; y < gen.Height; y++ {
		for x := 0; x < gen.Width; x++ {
			for d := North; d <= West; d++ {
				nx, ny := x+dirDX[d], y+dirDY[d]
				want := !gen.HasWall(x, y, d) && gen.InBounds(nx, ny)
				if gen.Passable(x, y, d) != want {
					t.Fatalf("Passable(%d,%d,%v): got %v want %v", x, y, d, gen.Passable(x, y, d), want)
				}
			}
		}
	}
}

func assertConnectivity(t *testing.T, g *Grid) {
	t.Helper()
	n := g.Width * g.Height
	dist := bfsDistances(g, g.Start)
	visited := 0
	for _, d := range dist {
		if d >= 0 {
			visited++
		}
	}
	if visited != n {
		t.Fatalf("%dx%d seed=%d: connectivity visited %d of %d from Start %v",
			g.Width, g.Height, g.Seed, visited, n, g.Start)
	}
}

func assertPassageCount(t *testing.T, g *Grid) {
	t.Helper()
	// Count undirected open internal edges once (East + South only).
	passages := 0
	for y := 0; y < g.Height; y++ {
		for x := 0; x < g.Width; x++ {
			if x+1 < g.Width && !g.HasWall(x, y, East) {
				passages++
			}
			if y+1 < g.Height && !g.HasWall(x, y, South) {
				passages++
			}
		}
	}
	want := g.Width*g.Height - 1
	if passages != want {
		t.Fatalf("%dx%d seed=%d: open passages=%d want %d (tree)",
			g.Width, g.Height, g.Seed, passages, want)
	}
}

func assertWallSymmetry(t *testing.T, g *Grid) {
	t.Helper()
	for y := 0; y < g.Height; y++ {
		for x := 0; x < g.Width; x++ {
			for d := North; d <= West; d++ {
				nx, ny := x+dirDX[d], y+dirDY[d]
				if !g.InBounds(nx, ny) {
					continue
				}
				a := g.HasWall(x, y, d)
				b := g.HasWall(nx, ny, d.Opposite())
				if a != b {
					t.Fatalf("symmetry break at (%d,%d) %v vs (%d,%d) %v: %v != %v",
						x, y, d, nx, ny, d.Opposite(), a, b)
				}
			}
		}
	}
}

func assertBoundaryWalls(t *testing.T, g *Grid) {
	t.Helper()
	for x := 0; x < g.Width; x++ {
		if !g.HasWall(x, 0, North) {
			t.Fatalf("missing North boundary at (%d,0)", x)
		}
		if !g.HasWall(x, g.Height-1, South) {
			t.Fatalf("missing South boundary at (%d,%d)", x, g.Height-1)
		}
	}
	for y := 0; y < g.Height; y++ {
		if !g.HasWall(0, y, West) {
			t.Fatalf("missing West boundary at (0,%d)", y)
		}
		if !g.HasWall(g.Width-1, y, East) {
			t.Fatalf("missing East boundary at (%d,%d)", g.Width-1, y)
		}
	}
}

func assertStartExitInBounds(t *testing.T, g *Grid) {
	t.Helper()
	if !g.InBounds(g.Start.X, g.Start.Y) {
		t.Fatalf("Start out of bounds: %v", g.Start)
	}
	if !g.InBounds(g.Exit.X, g.Exit.Y) {
		t.Fatalf("Exit out of bounds: %v", g.Exit)
	}
	// Multi-cell perfect mazes have a positive-length diameter.
	if g.Width*g.Height > 1 && g.Start == g.Exit {
		t.Fatalf("Start and Exit must differ when n>1; both %v", g.Start)
	}
}

// assertPointSet checks that got contains exactly the want points (order ignored).
func assertPointSet(t *testing.T, label string, got []image.Point, want ...image.Point) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: neighbors len=%d want %d; got %v want %v", label, len(got), len(want), got, want)
	}
	seen := make(map[image.Point]bool, len(got))
	for _, p := range got {
		seen[p] = true
	}
	for _, p := range want {
		if !seen[p] {
			t.Fatalf("%s: missing neighbor %v in got %v", label, p, got)
		}
	}
}

func maxDist(dist []int) int {
	m := 0
	for _, d := range dist {
		if d > m {
			m = d
		}
	}
	return m
}

// bfsDistances returns graph distance from origin along open passages;
// unvisited cells remain -1.
func bfsDistances(g *Grid, origin image.Point) []int {
	n := g.Width * g.Height
	dist := make([]int, n)
	for i := range dist {
		dist[i] = -1
	}
	start := origin.Y*g.Width + origin.X
	dist[start] = 0
	queue := make([]image.Point, 0, n)
	queue = append(queue, origin)
	for qi := 0; qi < len(queue); qi++ {
		p := queue[qi]
		pd := dist[p.Y*g.Width+p.X]
		for d := North; d <= West; d++ {
			if !g.Passable(p.X, p.Y, d) {
				continue
			}
			nx, ny := p.X+dirDX[d], p.Y+dirDY[d]
			ni := ny*g.Width + nx
			if dist[ni] >= 0 {
				continue
			}
			dist[ni] = pd + 1
			queue = append(queue, image.Pt(nx, ny))
		}
	}
	return dist
}
