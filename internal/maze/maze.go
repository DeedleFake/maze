// Package maze provides a pure grid model and perfect-maze generation.
// It never imports raylib or any graphics/CGO package.
package maze

import (
	"image"
)

// Dir is a cardinal direction on the maze grid.
type Dir int

const (
	North Dir = iota
	East
	South
	West
)

// Opposite returns the reverse direction (N↔S, E↔W).
func (d Dir) Opposite() Dir { return (d + 2) % 4 }

// Delta returns the grid step (dx, dy) for d.
// +X is East, +Y is South (row-major index = y*Width + x).
func (d Dir) Delta() (dx, dy int) {
	return dirDX[d], dirDY[d]
}

var (
	dirDX = [4]int{0, 1, 0, -1}
	dirDY = [4]int{-1, 0, 1, 0}
)

// Walls is a bitset of wall presence on a cell's four edges.
// A set bit means a wall is present on that edge.
type Walls uint8

const (
	WallN Walls = 1 << iota
	WallE
	WallS
	WallW
)

// WallAll is all four wall bits set.
const WallAll Walls = WallN | WallE | WallS | WallW

// WallBit returns the Walls flag for direction d.
func WallBit(d Dir) Walls { return 1 << d }

// Cell is one maze cell with dual-stored wall bits.
type Cell struct {
	Walls Walls
}

// Grid is a rectangular maze of cells in row-major order.
type Grid struct {
	Width, Height int
	Cells         []Cell // index = y*Width + x
	Start         image.Point
	Exit          image.Point
	Seed          int64
}

// At returns a pointer to the cell at (x, y).
// Caller must ensure InBounds(x, y); out-of-bounds panics.
func (g *Grid) At(x, y int) *Cell {
	return &g.Cells[y*g.Width+x]
}

// InBounds reports whether (x, y) lies inside the grid.
func (g *Grid) InBounds(x, y int) bool {
	return x >= 0 && y >= 0 && x < g.Width && y < g.Height
}

// HasWall reports whether the cell at (x, y) has a wall on edge d.
// Caller must ensure InBounds(x, y).
//
// Wall bits are stored redundantly on both cells of an internal edge and must
// stay symmetric (always mutate via RemoveWall). HasWall reads only this cell.
func (g *Grid) HasWall(x, y int, d Dir) bool {
	return g.At(x, y).Walls&WallBit(d) != 0
}

// Passable reports whether movement from (fromX, fromY) in direction d
// crosses no wall into an in-bounds neighbor.
// Caller must ensure InBounds(fromX, fromY).
//
// Reads only the origin cell's wall bit (design: dual storage + symmetry).
// One-sided manual wall edits would make the graph directed; keep bits
// symmetric by using RemoveWall for all mutations.
func (g *Grid) Passable(fromX, fromY int, d Dir) bool {
	if g.HasWall(fromX, fromY, d) {
		return false
	}
	nx, ny := fromX+dirDX[d], fromY+dirDY[d]
	return g.InBounds(nx, ny)
}

// Neighbors returns the four-connected in-bounds cells adjacent to (x, y),
// ignoring walls. Caller should pass InBounds(x, y); OOB origin yields only
// those neighbors that themselves lie in bounds (may be empty).
func (g *Grid) Neighbors(x, y int) []image.Point {
	out := make([]image.Point, 0, 4)
	for d := North; d <= West; d++ {
		nx, ny := x+dirDX[d], y+dirDY[d]
		if g.InBounds(nx, ny) {
			out = append(out, image.Pt(nx, ny))
		}
	}
	return out
}

// RemoveWall clears the shared edge between (x, y) and its neighbor in
// direction d. Updates BOTH cells (dual-cell bookkeeping). No-op if the
// origin or neighbor is out of bounds so outer boundary walls stay sealed
// and OOB origins never panic.
func (g *Grid) RemoveWall(x, y int, d Dir) {
	if !g.InBounds(x, y) {
		return
	}
	nx, ny := x+dirDX[d], y+dirDY[d]
	if !g.InBounds(nx, ny) {
		return
	}
	g.At(x, y).Walls &^= WallBit(d)
	g.At(nx, ny).Walls &^= WallBit(d.Opposite())
}
