package render

import (
	"testing"

	"maze/internal/maze"
)

func TestCanonicalEdgeSymmetric(t *testing.T) {
	// Internal east-west edge between (1,2) East and (2,2) West.
	a := CanonicalEdge(1, 2, maze.East)
	b := CanonicalEdge(2, 2, maze.West)
	if a != b {
		t.Fatalf("CanonicalEdge asymmetric: %v vs %v", a, b)
	}
	// Internal north-south between (3,4) South and (3,5) North.
	c := CanonicalEdge(3, 4, maze.South)
	d := CanonicalEdge(3, 5, maze.North)
	if c != d {
		t.Fatalf("CanonicalEdge N/S asymmetric: %v vs %v", c, d)
	}
}

func TestUndirectedWallEdgesOncePerWall(t *testing.T) {
	g, err := maze.RecursiveBacktracker{}.Generate(12, 10, 99)
	if err != nil {
		t.Fatal(err)
	}
	edges := UndirectedWallEdges(g)

	// Every emitted edge must be unique under CanonicalEdge.
	seen := make(map[WallEdge]int, len(edges))
	for _, e := range edges {
		key := CanonicalEdge(e.X, e.Y, e.Dir)
		seen[key]++
	}
	for k, n := range seen {
		if n != 1 {
			t.Fatalf("edge %v emitted %d times want 1", k, n)
		}
	}

	// Count undirected walls by scanning all directed HasWall bits and
	// collapsing with CanonicalEdge — must match emit list length.
	all := make(map[WallEdge]struct{})
	for y := 0; y < g.Height; y++ {
		for x := 0; x < g.Width; x++ {
			for d := maze.North; d <= maze.West; d++ {
				if g.HasWall(x, y, d) {
					all[CanonicalEdge(x, y, d)] = struct{}{}
				}
			}
		}
	}
	if len(edges) != len(all) {
		t.Fatalf("emit count %d != unique undirected walls %d", len(edges), len(all))
	}
}

func TestPartitionWallsGlobesXOR(t *testing.T) {
	g, err := maze.RecursiveBacktracker{}.Generate(8, 8, 7)
	if err != nil {
		t.Fatal(err)
	}
	edges := UndirectedWallEdges(g)
	if len(edges) < 4 {
		t.Fatalf("expected walls, got %d", len(edges))
	}

	// Mark a few edges as globes, including the reverse endpoint form.
	pick := []WallEdge{edges[0], edges[1], edges[len(edges)/2]}
	// Also add the opposite-cell form for pick[0] when internal.
	var globes []WallEdge
	for _, e := range pick {
		globes = append(globes, e)
		dx, dy := e.Dir.Delta()
		nx, ny := e.X+dx, e.Y+dy
		if g.InBounds(nx, ny) {
			globes = append(globes, WallEdge{X: nx, Y: ny, Dir: e.Dir.Opposite()})
		}
	}

	walls, globeWalls := PartitionWallsGlobes(edges, globes)
	if len(walls)+len(globeWalls) != len(edges) {
		t.Fatalf("partition sizes %d+%d != %d", len(walls), len(globeWalls), len(edges))
	}

	wallSet := make(map[WallEdge]struct{}, len(walls))
	for _, e := range walls {
		k := CanonicalEdge(e.X, e.Y, e.Dir)
		if _, dup := wallSet[k]; dup {
			t.Fatalf("duplicate wall partition entry %v", k)
		}
		wallSet[k] = struct{}{}
	}
	globeSet := make(map[WallEdge]struct{}, len(globeWalls))
	for _, e := range globeWalls {
		k := CanonicalEdge(e.X, e.Y, e.Dir)
		if _, inWalls := wallSet[k]; inWalls {
			t.Fatalf("edge %v in both Walls and Globes", k)
		}
		if _, dup := globeSet[k]; dup {
			t.Fatalf("duplicate globe partition entry %v", k)
		}
		globeSet[k] = struct{}{}
	}

	// Each pick must land in Globes, not Walls.
	for _, e := range pick {
		k := CanonicalEdge(e.X, e.Y, e.Dir)
		if _, ok := globeSet[k]; !ok {
			t.Fatalf("picked globe edge %v missing from globe partition", k)
		}
	}
}

func TestPartitionEmptyGlobesAllWalls(t *testing.T) {
	g, err := maze.RecursiveBacktracker{}.Generate(8, 8, 1)
	if err != nil {
		t.Fatal(err)
	}
	edges := UndirectedWallEdges(g)
	walls, globeWalls := PartitionWallsGlobes(edges, nil)
	if len(globeWalls) != 0 {
		t.Fatalf("empty globes: got %d globe edges", len(globeWalls))
	}
	if len(walls) != len(edges) {
		t.Fatalf("empty globes: walls %d want %d", len(walls), len(edges))
	}
}
