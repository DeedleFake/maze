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
	PropRock
	PropLogo
	PropRatSpawn // initial cell only; living rat is an agent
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
// Rocks are placed here; invert trigger / polyhedra draw land in PR 10.
// Logos are cosmetic billboards. Rat spawn seeds the independent rat agent.
type Prop struct {
	Kind         PropKind
	CellX, CellY int
	Yaw          float32 // unused for camera-facing billboards; reserved for future
	Alive        bool    // false after rock consumed; exit stays until phase change
	RockType     int     // polyhedron variant if Kind == PropRock (0..NumRockTypes-1)
}

// NumRockTypes is the number of polyhedron variants (tetra/octa/icosa/dodeca-style).
// PR 10 maps these to meshes; placement only picks an index.
const NumRockTypes = 4

// pGlobe is the per-undirected-internal-wall probability of a globe decal.
const pGlobe = 0.08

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

// placeProps builds the deterministic prop list and globe faces for the current maze.
//
// Order (design): Exit + Start billboard → shuffle free cells → rocks → logos →
// rat spawn → undirected internal wall globe rolls.
func (w *World) placeProps() {
	g := w.grid
	if g == nil {
		w.props = nil
		w.globeFaces = nil
		return
	}

	// Same two-stream PCG construction as maze generation, but a fresh stream
	// (placement does not share consumption with the generator).
	rng := rand.New(rand.NewPCG(uint64(g.Seed), uint64(g.Seed)^0x9e3779b97f4a7c15))

	props := make([]Prop, 0, 16)

	// Exit smiley occupies the Exit cell (cell trigger target).
	props = append(props, Prop{
		Kind:  PropExit,
		CellX: g.Exit.X,
		CellY: g.Exit.Y,
		Alive: true,
	})

	// Start billboard: cell ahead of Start along the same open passage used by Spawn.
	var startBX, startBY int
	startBillboardOK := false
	if sx, sy, ok := startBillboardCell(g); ok {
		startBX, startBY = sx, sy
		startBillboardOK = true
		props = append(props, Prop{
			Kind:  PropStart,
			CellX: sx,
			CellY: sy,
			Yaw:   agent.DirYaw(spawnFacing(g)),
			Alive: true,
		})
	}

	// Candidates: every cell except Start, Exit, and the Start billboard cell.
	type cell struct{ x, y int }
	candidates := make([]cell, 0, g.Width*g.Height)
	for y := 0; y < g.Height; y++ {
		for x := 0; x < g.Width; x++ {
			if x == g.Start.X && y == g.Start.Y {
				continue
			}
			if x == g.Exit.X && y == g.Exit.Y {
				continue
			}
			if startBillboardOK && x == startBX && y == startBY {
				continue
			}
			candidates = append(candidates, cell{x, y})
		}
	}
	rng.Shuffle(len(candidates), func(i, j int) {
		candidates[i], candidates[j] = candidates[j], candidates[i]
	})

	nRocks, nLogos, nRat := propCounts(g.Width, g.Height, w.cfg.RocksEnabled, w.cfg.LogosEnabled, w.cfg.RatEnabled)
	nRocks, nLogos, nRat = fitPropCounts(nRocks, nLogos, nRat, len(candidates))

	idx := 0
	for i := 0; i < nRocks && idx < len(candidates); i++ {
		c := candidates[idx]
		idx++
		props = append(props, Prop{
			Kind:     PropRock,
			CellX:    c.x,
			CellY:    c.y,
			Alive:    true,
			RockType: rng.IntN(NumRockTypes),
		})
	}
	for i := 0; i < nLogos && idx < len(candidates); i++ {
		c := candidates[idx]
		idx++
		props = append(props, Prop{
			Kind:  PropLogo,
			CellX: c.x,
			CellY: c.y,
			Alive: true,
		})
	}
	if nRat > 0 && idx < len(candidates) {
		c := candidates[idx]
		// idx++ not needed past this assignment
		props = append(props, Prop{
			Kind:  PropRatSpawn,
			CellX: c.x,
			CellY: c.y,
			Alive: true,
		})
	}

	w.props = props
	w.globeFaces = placeGlobeFaces(g, rng)
}

// propCounts returns desired rock/logo/rat counts from maze size and config flags.
//
//	nRocks = max(1, width*height/40) when rocks enabled else 0
//	nLogos = clamp(width*height/80, 1, 3) when logos enabled else 0
//	nRat   = 1 when rat enabled else 0
func propCounts(width, height int, rocks, logos, rat bool) (nRocks, nLogos, nRat int) {
	area := width * height
	if rocks {
		nRocks = max(1, area/40)
	}
	if logos {
		nLogos = clampInt(area/80, 1, 3)
	}
	if rat {
		nRat = 1
	}
	return nRocks, nLogos, nRat
}

// fitPropCounts reduces counts when candidates are scarce: logos first, then rocks,
// then rat (design: reduce logos first, then rocks; disable rat if no cell left).
func fitPropCounts(nRocks, nLogos, nRat, available int) (int, int, int) {
	if available < 0 {
		available = 0
	}
	need := nRocks + nLogos + nRat
	if need <= available {
		return nRocks, nLogos, nRat
	}
	excess := need - available
	if excess > 0 {
		cut := min(nLogos, excess)
		nLogos -= cut
		excess -= cut
	}
	if excess > 0 {
		cut := min(nRocks, excess)
		nRocks -= cut
		excess -= cut
	}
	if excess > 0 {
		nRat = 0
	}
	return nRocks, nLogos, nRat
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// placeGlobeFaces rolls each undirected **internal** wall once at pGlobe.
// Boundary perimeter walls are skipped. At most one GlobeFace per undirected edge
// (North/West emission from the higher/east-er endpoint covers each edge once).
func placeGlobeFaces(g *maze.Grid, rng *rand.Rand) []GlobeFace {
	if g == nil {
		return nil
	}
	faces := make([]GlobeFace, 0, 8)
	for y := 0; y < g.Height; y++ {
		for x := 0; x < g.Width; x++ {
			// Internal North wall: neighbor (x, y-1) exists when y > 0.
			if y > 0 && g.HasWall(x, y, maze.North) && rng.Float64() < pGlobe {
				faces = append(faces, GlobeFace{CellX: x, CellY: y, Dir: maze.North})
			}
			// Internal West wall: neighbor (x-1, y) exists when x > 0.
			if x > 0 && g.HasWall(x, y, maze.West) && rng.Float64() < pGlobe {
				faces = append(faces, GlobeFace{CellX: x, CellY: y, Dir: maze.West})
			}
		}
	}
	if len(faces) == 0 {
		return nil
	}
	return faces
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
