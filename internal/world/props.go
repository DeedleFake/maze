package world

import (
	"maze/internal/agent"
	"maze/internal/maze"
)

// PropKind identifies a decorative or interactive prop.
type PropKind int

const (
	PropStart PropKind = iota
	PropExit
	PropRock     // PR 9/10
	PropLogo     // PR 9
	PropRatSpawn // PR 9 — initial cell only; living rat is an agent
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
// Rocks/logos/rat placement lands in later PRs; PR 8 places Start + Exit only.
type Prop struct {
	Kind         PropKind
	CellX, CellY int
	Yaw          float32 // unused for camera-facing billboards; reserved for future
	Alive        bool    // false after rock consumed; exit stays until phase change
	RockType     int     // polyhedron variant if Kind == PropRock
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
// PR 8: Exit at Exit cell + Start billboard in the spawn-facing cell (if open).
// Rocks, logos, rat, and globes land in PR 9+.
func (w *World) placeProps() {
	g := w.grid
	if g == nil {
		w.props = nil
		return
	}

	props := make([]Prop, 0, 2)

	// Exit smiley occupies the Exit cell (cell trigger target).
	props = append(props, Prop{
		Kind:  PropExit,
		CellX: g.Exit.X,
		CellY: g.Exit.Y,
		Alive: true,
	})

	// Start billboard: cell ahead of Start along the same open passage used by Spawn.
	if sx, sy, ok := startBillboardCell(g); ok {
		props = append(props, Prop{
			Kind:  PropStart,
			CellX: sx,
			CellY: sy,
			Yaw:   agent.DirYaw(spawnFacing(g)),
			Alive: true,
		})
	}

	w.props = props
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
