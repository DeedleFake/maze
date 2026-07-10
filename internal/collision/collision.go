// Package collision provides pure XZ-plane circle vs maze-wall resolution.
// It never imports raylib or any graphics/CGO package.
package collision

import (
	"math"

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
// radius provides clearance from those midplanes, including endpoints.
//
// Resolution:
//  1. Substep large deltas so each slice is at most ~radius (anti-tunnel).
//  2. Per slice: sweep-clamp X (face hits), depenetrate; then Z, depenetrate.
//     Depenetration pushes the center out to distance ≥ radius from every
//     wall segment (correct circle–endpoint/corner clearance).
//
// Nil grid or non-positive cellSize applies the full delta unclipped.
func MoveWithCollision(g *maze.Grid, cellSize float32, pos, delta Vec2, radius float32) Vec2 {
	if g == nil || cellSize <= 0 {
		return Vec2{X: pos.X + delta.X, Z: pos.Z + delta.Z}
	}
	if radius < 0 {
		radius = 0
	}

	dist := hypot2(delta.X, delta.Z)
	if dist < 1e-12 {
		// Still depenetrate in case we spawned overlapping.
		return depenetrate(g, cellSize, pos, radius)
	}

	// Substep size: ≤ radius so a slice cannot jump past the contact shell.
	// When r=0, fall back to a fraction of cellSize (face sweep still runs).
	maxStep := radius
	if maxStep < 1e-4 {
		maxStep = cellSize * 0.25
		if maxStep < 1e-4 {
			maxStep = 1e-4
		}
	}
	n := int(math.Ceil(float64(dist / maxStep)))
	if n < 1 {
		n = 1
	}
	if n > 256 {
		n = 256
	}
	sub := Vec2{X: delta.X / float32(n), Z: delta.Z / float32(n)}
	out := pos
	for range n {
		out = moveOnce(g, cellSize, out, sub, radius)
	}
	return out
}

// moveOnce applies one substep: X sweep + depenetrate, then Z sweep + depenetrate.
func moveOnce(g *maze.Grid, cellSize float32, pos, delta Vec2, radius float32) Vec2 {
	out := pos
	out.X = sweepAxisX(g, cellSize, out.X, out.Z, out.X+delta.X, radius)
	out = depenetrate(g, cellSize, out, radius)
	out.Z = sweepAxisZ(g, cellSize, out.X, out.Z, out.Z+delta.Z, radius)
	out = depenetrate(g, cellSize, out, radius)
	return out
}

// depenetrate pushes p out of any overlapping wall segments (circle vs segment).
// Multiple iterations resolve corners where two segments overlap the disc.
func depenetrate(g *maze.Grid, cellSize float32, p Vec2, radius float32) Vec2 {
	if radius <= 0 {
		return p
	}
	for range 6 {
		moved := false
		forEachWallSegment(g, cellSize, func(ax, az, bx, bz float32) {
			np, hit := pushCircleSegment(p, radius, ax, az, bx, bz)
			if hit {
				p = np
				moved = true
			}
		})
		if !moved {
			break
		}
	}
	return p
}

// MinClearance returns the distance from p to the nearest wall segment,
// or +Inf if there are no walls. Used by tests to assert the radius invariant.
func MinClearance(g *maze.Grid, cellSize float32, p Vec2) float32 {
	if g == nil || cellSize <= 0 {
		return float32(math.Inf(1))
	}
	min := float32(math.Inf(1))
	forEachWallSegment(g, cellSize, func(ax, az, bx, bz float32) {
		d := distToSegment(p, ax, az, bx, bz)
		if d < min {
			min = d
		}
	})
	return min
}

func distToSegment(p Vec2, ax, az, bx, bz float32) float32 {
	abx, abz := bx-ax, bz-az
	apx, apz := p.X-ax, p.Z-az
	ab2 := abx*abx + abz*abz
	var t float32
	if ab2 > 1e-12 {
		t = (apx*abx + apz*abz) / ab2
		if t < 0 {
			t = 0
		} else if t > 1 {
			t = 1
		}
	}
	qx := ax + t*abx
	qz := az + t*abz
	return hypot2(p.X-qx, p.Z-qz)
}

// pushCircleSegment pushes p out of a segment if the circle of radius r overlaps it.
func pushCircleSegment(p Vec2, r, ax, az, bx, bz float32) (Vec2, bool) {
	abx, abz := bx-ax, bz-az
	apx, apz := p.X-ax, p.Z-az
	ab2 := abx*abx + abz*abz
	var t float32
	if ab2 > 1e-12 {
		t = (apx*abx + apz*abz) / ab2
		if t < 0 {
			t = 0
		} else if t > 1 {
			t = 1
		}
	}
	qx := ax + t*abx
	qz := az + t*abz
	dx := p.X - qx
	dz := p.Z - qz
	dist2 := dx*dx + dz*dz
	if dist2 >= r*r {
		return p, false
	}
	dist := float32(math.Sqrt(float64(dist2)))
	if dist < 1e-7 {
		// Center on the segment: push along the dominant segment normal.
		if math.Abs(float64(abx)) >= math.Abs(float64(abz)) {
			// Horizontal wall → normal is ±Z.
			if p.Z >= qz {
				p.Z = qz + r
			} else {
				p.Z = qz - r
			}
		} else {
			// Vertical wall → normal is ±X.
			if p.X >= qx {
				p.X = qx + r
			} else {
				p.X = qx - r
			}
		}
		return p, true
	}
	scale := r / dist
	p.X = qx + dx*scale
	p.Z = qz + dz*scale
	return p, true
}

// forEachWallSegment emits each undirected wall once as an axis-aligned segment
// on the cell-boundary midplane (North+West per cell, plus East/South outer edges).
func forEachWallSegment(g *maze.Grid, cellSize float32, fn func(ax, az, bx, bz float32)) {
	half := cellSize * 0.5
	for y := 0; y < g.Height; y++ {
		for x := 0; x < g.Width; x++ {
			cx := float32(x) * cellSize
			cz := float32(y) * cellSize
			if g.HasWall(x, y, maze.North) {
				fn(cx-half, cz-half, cx+half, cz-half)
			}
			if g.HasWall(x, y, maze.West) {
				fn(cx-half, cz-half, cx-half, cz+half)
			}
		}
	}
	for y := 0; y < g.Height; y++ {
		x := g.Width - 1
		if g.HasWall(x, y, maze.East) {
			cx := float32(x) * cellSize
			cz := float32(y) * cellSize
			fn(cx+half, cz-half, cx+half, cz+half)
		}
	}
	for x := 0; x < g.Width; x++ {
		y := g.Height - 1
		if g.HasWall(x, y, maze.South) {
			cx := float32(x) * cellSize
			cz := float32(y) * cellSize
			fn(cx-half, cz+half, cx+half, cz+half)
		}
	}
}

// sweepAxisX moves from x0→x1 at fixed z, clamping against vertical wall faces.
// Face hits only when z lies on the segment; endpoint clearance is depenetrate.
func sweepAxisX(g *maze.Grid, cellSize, x0, z, x1, radius float32) float32 {
	if x1 == x0 {
		return x1
	}
	half := cellSize * 0.5
	for y := 0; y < g.Height; y++ {
		for x := 0; x < g.Width; x++ {
			if g.HasWall(x, y, maze.West) {
				wx := float32(x)*cellSize - half
				z0 := float32(y)*cellSize - half
				z1 := float32(y)*cellSize + half
				x1 = clampAgainstVertical(x0, x1, z, wx, z0, z1, radius)
			}
		}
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

// sweepAxisZ moves from z0→z1 at fixed x, clamping against horizontal wall faces.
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

// clampAgainstVertical blocks motion across a vertical wall face at wx spanning z∈[z0,z1].
// Only when the fixed Z projects onto the segment (endpoints → depenetrate).
func clampAgainstVertical(x0, x1, z, wx, z0, z1, radius float32) float32 {
	if z < z0 || z > z1 {
		return x1
	}
	if x1 > x0 {
		// Moving +X: stop at wx − radius.
		limit := wx - radius
		if x0 <= limit && x1 > limit {
			return limit
		}
	} else if x1 < x0 {
		// Moving −X: stop at wx + radius.
		limit := wx + radius
		if x0 >= limit && x1 < limit {
			return limit
		}
	}
	return x1
}

// clampAgainstHorizontal blocks motion across a horizontal wall face at wz spanning x∈[x0,x1].
func clampAgainstHorizontal(z0, z1, x, wz, x0, x1, radius float32) float32 {
	if x < x0 || x > x1 {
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

func hypot2(a, b float32) float32 {
	return float32(math.Hypot(float64(a), float64(b)))
}
