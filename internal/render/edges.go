// Package render maps world state and assets to raylib draw calls.
//
// Pure helpers (this file) have no raylib dependency so they can be unit-tested
// with CGO_ENABLED=0 go test. GPU mesh/draw/camera files use //go:build raylib.
package render

import "maze/internal/maze"

// WallEdge is one undirected wall edge in canonical form (emission identity).
// Dir is the direction leaving (X,Y) toward the other side of the wall.
type WallEdge struct {
	X, Y int
	Dir  maze.Dir
}

// CanonicalEdge maps any directed cell edge to a unique undirected key.
// Uses the lexicographically smaller endpoint (by y, then x) and the dir
// leaving that endpoint so the same wall is one map key from either side.
func CanonicalEdge(x, y int, d maze.Dir) WallEdge {
	dx, dy := d.Delta()
	nx, ny := x+dx, y+dy
	if ny < y || (ny == y && nx < x) {
		return WallEdge{X: nx, Y: ny, Dir: d.Opposite()}
	}
	return WallEdge{X: x, Y: y, Dir: d}
}

// UndirectedWallEdges lists each present wall once, in the same order as mesh
// emission: North+West per cell, then East on the eastern boundary, then South
// on the southern boundary.
func UndirectedWallEdges(g *maze.Grid) []WallEdge {
	if g == nil {
		return nil
	}
	out := make([]WallEdge, 0, g.Width*g.Height*2)
	for y := 0; y < g.Height; y++ {
		for x := 0; x < g.Width; x++ {
			if g.HasWall(x, y, maze.North) {
				out = append(out, WallEdge{X: x, Y: y, Dir: maze.North})
			}
			if g.HasWall(x, y, maze.West) {
				out = append(out, WallEdge{X: x, Y: y, Dir: maze.West})
			}
		}
	}
	for y := 0; y < g.Height; y++ {
		x := g.Width - 1
		if g.HasWall(x, y, maze.East) {
			out = append(out, WallEdge{X: x, Y: y, Dir: maze.East})
		}
	}
	for x := 0; x < g.Width; x++ {
		y := g.Height - 1
		if g.HasWall(x, y, maze.South) {
			out = append(out, WallEdge{X: x, Y: y, Dir: maze.South})
		}
	}
	return out
}

// PartitionWallsGlobes splits undirected wall edges into brick vs globe sets.
// Every edge appears in exactly one of the two results (Walls XOR Globes).
// globes may list edges from either endpoint; matching uses CanonicalEdge.
func PartitionWallsGlobes(edges []WallEdge, globes []WallEdge) (walls, globeWalls []WallEdge) {
	globeSet := make(map[WallEdge]struct{}, len(globes))
	for _, g := range globes {
		globeSet[CanonicalEdge(g.X, g.Y, g.Dir)] = struct{}{}
	}
	walls = make([]WallEdge, 0, len(edges))
	globeWalls = make([]WallEdge, 0, len(globes))
	for _, e := range edges {
		key := CanonicalEdge(e.X, e.Y, e.Dir)
		if _, ok := globeSet[key]; ok {
			globeWalls = append(globeWalls, e)
		} else {
			walls = append(walls, e)
		}
	}
	return walls, globeWalls
}
