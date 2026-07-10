// Package collision provides pure XZ-plane circle vs maze-wall resolution.
// It never imports raylib or any graphics/CGO package.
package collision

import (
	"maze/internal/maze"
)

// Vec2 is a point or delta on the XZ plane (Y is up in world space).
type Vec2 struct {
	X, Z float32
}

// MoveWithCollision moves a circle of the given radius through the maze.
//
// cellSize is world units per maze cell; cell centers sit at
// (cx*cellSize, cy*cellSize). Walls are zero-thickness axis-aligned segments
// on cell boundaries (same dual-cell topology as maze.HasWall). The circle
// radius provides clearance from those midplanes.
//
// Resolution is classic FPS separation: apply delta.X with sweep-clamp against
// vertical walls, then delta.Z with sweep-clamp against horizontal walls
// (slide along walls). Large deltas cannot tunnel through thin walls.
// Nil grid or non-positive cellSize applies the full delta unclipped.
func MoveWithCollision(g *maze.Grid, cellSize float32, pos, delta Vec2, radius float32) Vec2 {
	if g == nil || cellSize <= 0 {
		return Vec2{X: pos.X + delta.X, Z: pos.Z + delta.Z}
	}
	if radius < 0 {
		radius = 0
	}
	out := pos
	out.X = sweepAxisX(g, cellSize, out.X, out.Z, out.X+delta.X, radius)
	out.Z = sweepAxisZ(g, cellSize, out.X, out.Z, out.Z+delta.Z, radius)
	return out
}

// sweepAxisX moves from x0→x1 at fixed z, clamping against vertical wall segments.
func sweepAxisX(g *maze.Grid, cellSize, x0, z, x1, radius float32) float32 {
	if x1 == x0 {
		return x1
	}
	half := cellSize * 0.5
	// Expand segment Z by radius so corners block correctly.
	for y := 0; y < g.Height; y++ {
		for x := 0; x < g.Width; x++ {
			// West walls of every cell.
			if g.HasWall(x, y, maze.West) {
				wx := float32(x)*cellSize - half
				z0 := float32(y)*cellSize - half
				z1 := float32(y)*cellSize + half
				x1 = clampAgainstVertical(x0, x1, z, wx, z0, z1, radius)
			}
		}
		// East boundary walls.
		x := g.Width - 1
		if g.HasWall(x, y, maze.East) {
			wx := float32(x)*cellSize + half
			z0 := float32(y)*cellSize - half
			z1 := float32(y)*cellSize + half
			x1 = clampAgainstVertical(x0, x1, z, wx, z0, z1, radius)
		}
	}
	return x1
}

// sweepAxisZ moves from z0→z1 at fixed x, clamping against horizontal wall segments.
func sweepAxisZ(g *maze.Grid, cellSize, x, z0, z1, radius float32) float32 {
	if z1 == z0 {
		return z1
	}
	half := cellSize * 0.5
	for y := 0; y < g.Height; y++ {
		for xCell := 0; xCell < g.Width; xCell++ {
			if g.HasWall(xCell, y, maze.North) {
				wz := float32(y)*cellSize - half
				x0s := float32(xCell)*cellSize - half
				x1s := float32(xCell)*cellSize + half
				z1 = clampAgainstHorizontal(z0, z1, x, wz, x0s, x1s, radius)
			}
		}
	}
	// South boundary walls.
	y := g.Height - 1
	for xCell := 0; xCell < g.Width; xCell++ {
		if g.HasWall(xCell, y, maze.South) {
			wz := float32(y)*cellSize + half
			x0s := float32(xCell)*cellSize - half
			x1s := float32(xCell)*cellSize + half
			z1 = clampAgainstHorizontal(z0, z1, x, wz, x0s, x1s, radius)
		}
	}
	return z1
}

// clampAgainstVertical blocks motion across a vertical wall at wx spanning z∈[z0,z1].
func clampAgainstVertical(x0, x1, z, wx, z0, z1, radius float32) float32 {
	// Z must be near the segment (with radius for endpoint/corner hits).
	if z < z0-radius || z > z1+radius {
		return x1
	}
	if x1 > x0 {
		// Moving +X: blocked by wall face at wx − radius if path crosses it.
		limit := wx - radius
		if x0 <= limit && x1 > limit {
			return limit
		}
	} else if x1 < x0 {
		// Moving −X: blocked by wall face at wx + radius.
		limit := wx + radius
		if x0 >= limit && x1 < limit {
			return limit
		}
	}
	return x1
}

// clampAgainstHorizontal blocks motion across a horizontal wall at wz spanning x∈[x0,x1].
func clampAgainstHorizontal(z0, z1, x, wz, x0, x1, radius float32) float32 {
	if x < x0-radius || x > x1+radius {
		return z1
	}
	if z1 > z0 {
		limit := wz - radius
		if z0 <= limit && z1 > limit {
			return limit
		}
	} else if z1 < z0 {
		limit := wz + radius
		if z0 >= limit && z1 < limit {
			return limit
		}
	}
	return z1
}
