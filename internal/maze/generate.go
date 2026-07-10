package maze

import (
	"fmt"
	"image"
	"math/rand/v2"
)

// MaxDim is the hard ceiling for a single maze axis (matches design safety cap).
// Config clamps UX to [8,128]; this package also rejects larger sizes so callers
// cannot overflow width*height or allocate pathological grids.
const MaxDim = 128

// Generator produces a maze grid from dimensions and a seed.
type Generator interface {
	Generate(width, height int, seed int64) (*Grid, error)
}

// RecursiveBacktracker builds perfect mazes via depth-first recursive
// backtracking (stack-based DFS with random neighbor order).
// v1 ships only this generator.
type RecursiveBacktracker struct{}

// Generate creates a width×height perfect maze using seed for all RNG.
// Width and height must be in [1, MaxDim].
func (RecursiveBacktracker) Generate(width, height int, seed int64) (*Grid, error) {
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("maze: invalid dimensions %d×%d (must be positive)", width, height)
	}
	if width > MaxDim || height > MaxDim {
		return nil, fmt.Errorf("maze: dimensions %d×%d exceed max %d", width, height, MaxDim)
	}

	g := &Grid{
		Width:  width,
		Height: height,
		Cells:  make([]Cell, width*height),
		Seed:   seed,
	}
	for i := range g.Cells {
		g.Cells[i].Walls = WallAll
	}

	// Two-stream PCG seed; second stream mixes seed so PCG is well-initialized.
	rng := rand.New(rand.NewPCG(uint64(seed), uint64(seed)^0x9e3779b97f4a7c15))

	visited := make([]bool, width*height)
	type pt struct{ x, y int }

	sx, sy := rng.IntN(width), rng.IntN(height)
	stack := []pt{{sx, sy}}
	visited[sy*width+sx] = true

	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		// Collect unvisited orthogonal neighbors as directions from cur.
		var unvis []Dir
		for d := North; d <= West; d++ {
			nx, ny := cur.x+dirDX[d], cur.y+dirDY[d]
			if g.InBounds(nx, ny) && !visited[ny*width+nx] {
				unvis = append(unvis, d)
			}
		}
		if len(unvis) == 0 {
			stack = stack[:len(stack)-1]
			continue
		}
		d := unvis[rng.IntN(len(unvis))]
		nx, ny := cur.x+dirDX[d], cur.y+dirDY[d]
		g.RemoveWall(cur.x, cur.y, d)
		visited[ny*width+nx] = true
		stack = append(stack, pt{nx, ny})
	}

	g.placeStartExit()
	return g, nil
}

// placeStartExit sets Start and Exit to endpoints of a BFS diameter of
// the maze graph (maximum spanning-tree distance), for longer solves.
// On a single-cell maze both are (0,0).
func (g *Grid) placeStartExit() {
	// First BFS from a fixed origin finds one diameter endpoint.
	a := g.farthestFrom(0, 0)
	// Second BFS from that endpoint finds the other.
	b := g.farthestFrom(a.X, a.Y)
	g.Start = a
	g.Exit = b
}

// farthestFrom returns a cell at maximum graph distance from (x, y)
// following open passages. Ties keep the first farthest found in BFS order.
func (g *Grid) farthestFrom(x, y int) image.Point {
	n := g.Width * g.Height
	dist := make([]int, n)
	for i := range dist {
		dist[i] = -1
	}
	start := y*g.Width + x
	dist[start] = 0
	queue := make([]image.Point, 0, n)
	queue = append(queue, image.Pt(x, y))

	farthest := image.Pt(x, y)
	maxDist := 0

	for qi := 0; qi < len(queue); qi++ {
		p := queue[qi]
		pd := dist[p.Y*g.Width+p.X]
		if pd > maxDist {
			maxDist = pd
			farthest = p
		}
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
	return farthest
}
