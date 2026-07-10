package world

import (
	"math/rand/v2"

	"maze/internal/agent"
	"maze/internal/maze"
)

// PropKind identifies a decorative or interactive prop.
type PropKind int

const (
	PropStart PropKind = iota
	PropExit
	PropRock     // invert polyhedron
	PropLogo     // PR 9
	PropRatSpawn // PR 9 — initial cell only; living rat is an agent
)

// Rock polyhedron type indices (match render.Rock* constants).
const (
	RockTetra = iota
	RockOcta
	RockIcosa
	RockDodeca
	NumRockTypes
)

// String returns a short name for debug / tests.
func (k PropKind) String() string {
	switch k {
	case PropStart:
		return "Start"
	case PropExit:
		return "Exit"
	case PropRock:
		return "Rock"
	case PropLogo:
		return "Logo"
	case PropRatSpawn:
		return "RatSpawn"
	default:
		return "PropKind(?)"
	}
}

// Prop is pure placement data for render and cell triggers.
type Prop struct {
	Kind         PropKind
	CellX, CellY int
	Yaw          float32 // unused for camera-facing billboards; reserved for future
	Alive        bool    // false after rock consumed; exit stays until phase change
	RockType     int     // polyhedron variant if Kind == PropRock (0..NumRockTypes-1)
}

// Props returns the current prop list (may be empty before first generate).
// The slice is a copy so callers cannot mutate world state.
func (w *World) Props() []Prop {
	if len(w.props) == 0 {
		return nil
	}
	out := make([]Prop, len(w.props))
	copy(out, w.props)
	return out
}

// placeProps builds the deterministic prop list for the current maze.
// Exit + Start always; rocks when RocksEnabled (design prop placement).
// Logos, rat, and globes land in PR 9.
func (w *World) placeProps() {
	g := w.grid
	if g == nil {
		w.props = nil
		return
	}

	props := make([]Prop, 0, 8)

	// Exit smiley occupies the Exit cell (cell trigger target).
	props = append(props, Prop{
		Kind:  PropExit,
		CellX: g.Exit.X,
		CellY: g.Exit.Y,
		Alive: true,
	})

	// Start billboard: cell ahead of Start along the same open passage used by Spawn.
	var startBillX, startBillY int
	hasStartBill := false
	if sx, sy, ok := startBillboardCell(g); ok {
		startBillX, startBillY = sx, sy
		hasStartBill = true
		props = append(props, Prop{
			Kind:  PropStart,
			CellX: sx,
			CellY: sy,
			Yaw:   agent.DirYaw(spawnFacing(g)),
			Alive: true,
		})
	}

	if w.cfg.RocksEnabled {
		props = append(props, placeRocks(g, hasStartBill, startBillX, startBillY)...)
	}

	w.props = props
}

// placeRocks returns deterministic rock props for g (design: PCG from grid.Seed).
// Candidates exclude Start, Exit, and the Start billboard cell.
// nRocks = max(1, width*height/40); reduced if candidates are short.
func placeRocks(g *maze.Grid, hasStartBill bool, startBillX, startBillY int) []Prop {
	type cell struct{ x, y int }
	cands := make([]cell, 0, g.Width*g.Height)
	for y := 0; y < g.Height; y++ {
		for x := 0; x < g.Width; x++ {
			if x == g.Start.X && y == g.Start.Y {
				continue
			}
			if x == g.Exit.X && y == g.Exit.Y {
				continue
			}
			if hasStartBill && x == startBillX && y == startBillY {
				continue
			}
			cands = append(cands, cell{x, y})
		}
	}
	if len(cands) == 0 {
		return nil
	}

	rng := rand.New(rand.NewPCG(uint64(g.Seed), uint64(g.Seed)^0x9e3779b97f4a7c15))
	// Fisher–Yates shuffle.
	for i := len(cands) - 1; i > 0; i-- {
		j := rng.IntN(i + 1)
		cands[i], cands[j] = cands[j], cands[i]
	}

	nRocks := g.Width * g.Height / 40
	if nRocks < 1 {
		nRocks = 1
	}
	if nRocks > len(cands) {
		nRocks = len(cands)
	}

	out := make([]Prop, 0, nRocks)
	for i := 0; i < nRocks; i++ {
		out = append(out, Prop{
			Kind:     PropRock,
			CellX:    cands[i].x,
			CellY:    cands[i].y,
			Alive:    true,
			RockType: rng.IntN(NumRockTypes),
		})
	}
	return out
}

// spawnFacing returns the first open passage from Start (E,S,W,N — matches agent.Spawn).
func spawnFacing(g *maze.Grid) maze.Dir {
	sx, sy := g.Start.X, g.Start.Y
	for _, d := range []maze.Dir{maze.East, maze.South, maze.West, maze.North} {
		if g.Passable(sx, sy, d) {
			return d
		}
	}
	return maze.South
}

// startBillboardCell is the in-bounds neighbor of Start in the spawn facing
// direction when that passage is open. False when Start is sealed or edge-blocked.
func startBillboardCell(g *maze.Grid) (x, y int, ok bool) {
	d := spawnFacing(g)
	sx, sy := g.Start.X, g.Start.Y
	if !g.Passable(sx, sy, d) {
		return 0, 0, false
	}
	dx, dy := d.Delta()
	nx, ny := sx+dx, sy+dy
	if !g.InBounds(nx, ny) {
		return 0, 0, false
	}
	return nx, ny, true
}
