// Package world owns simulation state: maze grid, phases, wall height,
// seed stream, and session orientation. Pure Go — no raylib.
package world

import (
	"fmt"
	"math"
	"time"

	"maze/internal/agent"
	"maze/internal/config"
	"maze/internal/input"
	"maze/internal/maze"
)

// Phase is the world lifecycle state machine.
type Phase int

const (
	PhaseGenerating Phase = iota
	PhaseRaisingWalls
	PhaseRunning
	PhaseInverting
	PhaseLoweringWalls
)

// String returns a short name for HUD / debug.
func (p Phase) String() string {
	switch p {
	case PhaseGenerating:
		return "Generating"
	case PhaseRaisingWalls:
		return "RaisingWalls"
	case PhaseRunning:
		return "Running"
	case PhaseInverting:
		return "Inverting"
	case PhaseLoweringWalls:
		return "LoweringWalls"
	default:
		return fmt.Sprintf("Phase(%d)", int(p))
	}
}

// Handedness is the session wall-follow prefer-hand (alias of agent.Handedness).
// Lives on World (not on agent.Pose); survives maze regenerate.
type Handedness = agent.Handedness

const (
	RightHand = agent.RightHand
	LeftHand  = agent.LeftHand
)

// defaultWallAnimSeconds is raise/lower duration (~1–1.5 s in design).
const defaultWallAnimSeconds = 1.2

// World is the single source of truth for maze simulation and session orientation.
type World struct {
	cfg config.Config
	gen maze.Generator

	grid *maze.Grid

	phase      Phase
	wallHeight float32 // 0..1 for wall Y-scale

	// Seed stream: first maze uses sessionBaseSeed; regenerate uses base+mazeIndex.
	sessionBaseSeed int64
	mazeIndex       int64

	// Session orientation — survives regenerate (tied together).
	invert  bool
	hand    Handedness
	invertT float32 // 0..1 during PhaseInverting only (transient)

	// Auto agent (wall-follow). Respawned on each new maze; frozen outside Running.
	player agent.Mover

	// Optional second wall-follow agent (rat). hasRat is false when disabled or
	// no free cell remained after rock/logo placement.
	rat    agent.Mover
	hasRat bool

	// Pure prop placement (Start/Exit/rocks/logos/rat spawn) and globe wall faces.
	props      []Prop
	globeFaces []GlobeFace

	wallAnimSeconds float32
}

// New builds a World from cfg only (no assets / raylib).
//
// cfg must already be valid (e.g. from config.Load / config.Parse). New also
// calls cfg.Validate and panics with "world: invalid config: …" if not, so
// package tests and other direct callers fail loudly instead of at Generate.
//
// Seed 0 becomes time.Now().UnixNano() once for the session base (not per maze).
// Eagerly generates the first maze and enters RaisingWalls at wall height 0.
func New(cfg config.Config) *World {
	if err := cfg.Validate(); err != nil {
		panic(fmt.Sprintf("world: invalid config: %v", err))
	}
	base := cfg.Seed
	if base == 0 {
		base = time.Now().UnixNano()
	}
	w := &World{
		cfg:             cfg,
		gen:             maze.RecursiveBacktracker{},
		phase:           PhaseGenerating,
		wallHeight:      0,
		sessionBaseSeed: base,
		mazeIndex:       0,
		invert:          false,
		hand:            RightHand,
		wallAnimSeconds: defaultWallAnimSeconds,
	}
	w.doGenerate()
	w.respawnPlayer()
	w.respawnRat()
	w.phase = PhaseRaisingWalls
	return w
}

// Update advances phase animations and the auto agent by dt seconds.
// Input is accepted for API shape; player control lands in a later PR.
func (w *World) Update(dt float32, in input.State) {
	_ = in
	if dt < 0 {
		dt = 0
	}
	switch w.phase {
	case PhaseGenerating:
		// Safety path: normal exit cycle generates inside stepLower before
		// RaisingWalls (same as New). This branch only runs if phase is set
		// to Generating without a matching grid (e.g. future callers).
		if w.grid == nil || w.grid.Seed != w.currentSeed() {
			w.doGenerate()
			w.respawnPlayer()
			w.respawnRat()
		}
		w.wallHeight = 0
		w.phase = PhaseRaisingWalls
	case PhaseRaisingWalls:
		w.stepRaise(dt)
	case PhaseRunning:
		w.stepRunning(dt)
	case PhaseInverting:
		// Motion frozen for all agents during invert (design).
		w.stepInvert(dt)
	case PhaseLoweringWalls:
		w.stepLower(dt)
	}
}

// stepRunning checks cell triggers around the wall-follow step.
//
// Design: fire when logical cell matches and agent is Idle — including already
// Idle in that cell. Pre-Update check runs before decide() so wall-follow cannot
// walk off Exit before the trigger; post-Update catches move/turn completion
// that becomes Idle on a prop this tick.
//
// The rat is a second wall-follow agent (faster ticks); it does not fire props.
func (w *World) stepRunning(dt float32) {
	if w.player.Phase == agent.Idle {
		w.checkTriggers()
		if w.phase != PhaseRunning {
			return
		}
	}
	w.player.Update(dt, w.grid, w.hand)
	w.checkTriggers() // arrival: became Idle on prop this tick
	if w.hasRat {
		// Same session hand as the player; ~2× decision rate via shorter move/turn.
		w.rat.Update(dt, w.grid, w.hand)
	}
}

// respawnPlayer places the auto agent at maze Start facing an open passage.
func (w *World) respawnPlayer() {
	w.player = agent.Spawn(w.grid, w.cfg.CellSize, w.cfg.MoveSeconds, w.cfg.TurnSeconds)
}

// ratSpeedMul is the design ~2× decision rate for the rat (half move/turn seconds).
const ratSpeedMul = 2

// respawnRat places the rat agent on PropRatSpawn if one was placed this maze.
func (w *World) respawnRat() {
	w.hasRat = false
	var rx, ry int
	found := false
	for i := range w.props {
		if w.props[i].Kind == PropRatSpawn && w.props[i].Alive {
			rx, ry = w.props[i].CellX, w.props[i].CellY
			found = true
			break
		}
	}
	if !found || w.grid == nil {
		return
	}
	move := w.cfg.MoveSeconds / ratSpeedMul
	turn := w.cfg.TurnSeconds / ratSpeedMul
	if move <= 0 {
		move = w.cfg.MoveSeconds
	}
	if turn <= 0 {
		turn = w.cfg.TurnSeconds
	}
	w.rat = agent.SpawnAt(w.grid, rx, ry, w.cfg.CellSize, move, turn)
	w.hasRat = true
}

// Maze returns the current grid (never nil after New).
func (w *World) Maze() *maze.Grid { return w.grid }

// GlobeFace marks one undirected wall edge that should use the globe texture
// instead of brick (mesh partition: Walls XOR Globes).
type GlobeFace struct {
	CellX, CellY int
	Dir          maze.Dir
}

// GlobeFaces returns wall edges textured with the globe decal.
// The slice is a defensive copy so callers cannot mutate world state.
func (w *World) GlobeFaces() []GlobeFace {
	if len(w.globeFaces) == 0 {
		return nil
	}
	out := make([]GlobeFace, len(w.globeFaces))
	copy(out, w.globeFaces)
	return out
}

// Phase returns the current lifecycle phase.
func (w *World) Phase() Phase { return w.phase }

// WallHeight returns the wall Y-scale factor in [0, 1].
func (w *World) WallHeight() float32 { return w.wallHeight }

// CellSize returns the configured world units per maze cell.
func (w *World) CellSize() float32 { return w.cfg.CellSize }

// Invert is the settled session upside-down flag (true after invert anim completes when upside-down).
func (w *World) Invert() bool { return w.invert }

// Hand is the session wall-follow hand (RightHand when not inverted).
func (w *World) Hand() Handedness { return w.hand }

// Player returns a snapshot of the auto agent pose plus session orientation.
// Invert/Hand on the snapshot are denormalized copies for HUD convenience.
func (w *World) Player() agent.Snapshot {
	return agent.Snapshot{
		Pose:   w.player.Pose,
		Invert: w.invert,
		Hand:   w.hand,
	}
}

// Rat returns a snapshot of the rat agent when one is active this maze.
// ok is false when the rat is disabled or no spawn cell was available.
func (w *World) Rat() (snap agent.Snapshot, ok bool) {
	if !w.hasRat {
		return agent.Snapshot{}, false
	}
	return agent.Snapshot{
		Pose:   w.rat.Pose,
		Invert: w.invert,
		Hand:   w.hand,
	}, true
}

// HasRat reports whether a living rat agent exists for the current maze.
func (w *World) HasRat() bool { return w.hasRat }

// InvertT is 0..1 during Inverting; otherwise 0 or 1 matching settled Invert.
func (w *World) InvertT() float32 {
	if w.phase == PhaseInverting {
		return w.invertT
	}
	if w.invert {
		return 1
	}
	return 0
}

// CameraUp returns the camera up vector for render.
// Settled: (0,±1,0) from Invert. During Inverting: unit intermediate up.
//
// Invert path rotates (0,startY,0) → (0,−startY,0) about Z so ‖Up‖ stays 1
// (avoids the zero vector at invertT=0.5 that a linear Y lerp produces).
// Progress uses smoothstep(invertT) so the roll eases in/out over InvertSeconds.
// Endpoints stay (0,±1,0); textures stay bound to geometric planes (camera-only).
func (w *World) CameraUp() (x, y, z float32) {
	startY := float32(1)
	if w.invert {
		startY = -1
	}
	if w.phase == PhaseInverting {
		t := smoothstep01(w.invertT)
		θ := math.Pi * float64(t)
		s, c := float32(math.Sin(θ)), float32(math.Cos(θ))
		// (0, startY) rotated about Z by θ → (−startY·sinθ, startY·cosθ).
		return -startY * s, startY * c, 0
	}
	return 0, startY, 0
}

// smoothstep01 is Hermite smoothstep 3t²−2t³ clamped to [0,1].
func smoothstep01(t float32) float32 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	return t * t * (3 - 2*t)
}

// SessionBaseSeed returns the fixed process seed used for the stream.
func (w *World) SessionBaseSeed() int64 { return w.sessionBaseSeed }

// MazeIndex is 0 for the first maze, incremented on each regenerate.
func (w *World) MazeIndex() int64 { return w.mazeIndex }

// BeginExit starts the exit cycle (LoweringWalls → generate → raise).
// No-op unless phase is Running. Used by tests and later by exit triggers.
func (w *World) BeginExit() {
	if w.phase != PhaseRunning {
		return
	}
	w.phase = PhaseLoweringWalls
}

// BeginInvert starts the invert animation. No-op unless phase is Running.
// Used by tests and later by rock triggers.
func (w *World) BeginInvert() {
	if w.phase != PhaseRunning {
		return
	}
	w.phase = PhaseInverting
	w.invertT = 0
}

// SetSessionOrientation forces settled invert/hand (for tests).
// When inverted, Hand is LeftHand; otherwise RightHand.
func (w *World) SetSessionOrientation(invert bool) {
	w.invert = invert
	if invert {
		w.hand = LeftHand
	} else {
		w.hand = RightHand
	}
	w.invertT = 0
	if invert {
		w.invertT = 1
	}
}

func (w *World) currentSeed() int64 {
	return w.sessionBaseSeed + w.mazeIndex
}

func (w *World) doGenerate() {
	g, err := w.gen.Generate(w.cfg.Width, w.cfg.Height, w.currentSeed())
	if err != nil {
		// Config validation already clamps size; unexpected failure is a bug.
		panic(fmt.Sprintf("world: generate: %v", err))
	}
	w.grid = g
	w.placeProps()
}
