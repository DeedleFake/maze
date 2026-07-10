// Package world owns simulation state: maze grid, phases, wall height,
// seed stream, and session orientation. Pure Go — no raylib.
package world

import (
	"fmt"
	"math"
	"strings"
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

	// Player agent (wall-follow and/or continuous play). Respawned on each new maze;
	// frozen outside Running.
	player agent.Mover

	// playing is true when human control is active: mode play from the start, or
	// hybrid after the first movement/look input. Survives maze regenerate.
	// mode auto stays false for the whole session.
	playing bool

	// Pure prop placement (Start/Exit in PR 8; rocks/logos/rat in later PRs).
	props []Prop

	wallAnimSeconds float32

	// events are one-shot signals from the last Update (audio / UI).
	// Cleared at the start of each Update.
	events FrameEvents
}

// FrameEvents are one-shot signals from the last World.Update for audio/UI.
// Zero value means nothing happened this frame.
type FrameEvents struct {
	MoveStarted bool // auto step started, or play mode entered a new cell
	TurnStarted bool // auto turn started, or play facing snapped to a new cardinal
	ExitReached bool // exit prop trigger fired (begin lower/regenerate cycle)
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
		playing:         strings.EqualFold(cfg.ControlMode, config.ModePlay),
		wallAnimSeconds: defaultWallAnimSeconds,
	}
	w.doGenerate()
	w.respawnPlayer()
	w.phase = PhaseRaisingWalls
	return w
}

// Update advances phase animations and the player agent by dt seconds.
// in drives play/hybrid control; auto mode ignores movement keys.
// FrameEvents are reset each call; read via Events() after Update.
func (w *World) Update(dt float32, in input.State) {
	w.events = FrameEvents{}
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
		}
		w.wallHeight = 0
		w.phase = PhaseRaisingWalls
	case PhaseRaisingWalls:
		w.stepRaise(dt)
	case PhaseRunning:
		w.stepRunning(dt, in)
	case PhaseInverting:
		// Motion frozen for all agents during invert (design).
		w.stepInvert(dt)
	case PhaseLoweringWalls:
		w.stepLower(dt)
	}
}

// stepRunning advances auto wall-follow or continuous play and checks cell triggers.
//
// Auto: fire when logical cell matches and agent is Idle — including already
// Idle in that cell. Pre-Update check runs before decide() so wall-follow cannot
// walk off Exit before the trigger; post-Update catches move/turn completion
// that becomes Idle on a prop this tick.
//
// Play: continuous motion keeps Phase Idle; CellX/Y track nearest cell center
// so the same rock/exit triggers fire on occupancy.
//
// Hybrid: stays auto until movement/look input, then play for the rest of the session.
func (w *World) stepRunning(dt float32, in input.State) {
	// Hybrid takeover: first play-control input cancels auto lerp and switches mode.
	if !w.playing && strings.EqualFold(w.cfg.ControlMode, config.ModeHybrid) {
		if agent.IsPlayControl(in, w.cfg.MouseLook) {
			w.playing = true
			w.player.Snap()
		}
	}

	if w.playing {
		w.stepPlay(dt, in)
		return
	}

	if w.player.Phase == agent.Idle {
		w.checkTriggers()
		if w.phase != PhaseRunning {
			return
		}
	}
	prevPhase := w.player.Phase
	w.player.Update(dt, w.grid, w.hand)
	// SFX hooks: fire when wall-follow begins a move or turn from Idle.
	if prevPhase == agent.Idle {
		switch w.player.Phase {
		case agent.Moving:
			w.events.MoveStarted = true
		case agent.Turning:
			w.events.TurnStarted = true
		}
	}
	w.checkTriggers() // arrival: became Idle on prop this tick
}

// stepPlay runs continuous human control with collision and cell triggers.
func (w *World) stepPlay(dt float32, in input.State) {
	// Occupancy before move (already standing on a prop).
	w.checkTriggers()
	if w.phase != PhaseRunning {
		return
	}
	prevCX, prevCY := w.player.CellX, w.player.CellY
	prevFacing := w.player.Facing
	w.player.UpdatePlay(dt, w.grid, in, w.cfg.MouseLook, w.cfg.InvertMouseY)
	if w.player.CellX != prevCX || w.player.CellY != prevCY {
		w.events.MoveStarted = true
	}
	// Cardinal facing change while using turn keys (not free mouse look).
	if w.player.Facing != prevFacing && (in.TurnLeft || in.TurnRight) {
		w.events.TurnStarted = true
	}
	w.checkTriggers()
}

// Events returns one-shot signals from the last Update (move/turn/exit).
func (w *World) Events() FrameEvents { return w.events }

// respawnPlayer places the auto agent at maze Start facing an open passage.
func (w *World) respawnPlayer() {
	w.player = agent.Spawn(w.grid, w.cfg.CellSize, w.cfg.MoveSeconds, w.cfg.TurnSeconds)
}

// Maze returns the current grid (never nil after New).
func (w *World) Maze() *maze.Grid { return w.grid }

// GlobeFace marks one undirected wall edge that should use the globe texture
// instead of brick (mesh partition: Walls XOR Globes). Placement lands in PR 9.
type GlobeFace struct {
	CellX, CellY int
	Dir          maze.Dir
}

// GlobeFaces returns wall edges textured with the globe decal.
// Empty until deterministic prop/globe placement lands (PR 9).
func (w *World) GlobeFaces() []GlobeFace { return nil }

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

// Player returns a snapshot of the player pose plus session orientation.
// Invert/Hand on the snapshot are denormalized copies for HUD convenience.
func (w *World) Player() agent.Snapshot {
	return agent.Snapshot{
		Pose:   w.player.Pose,
		Invert: w.invert,
		Hand:   w.hand,
	}
}

// Playing reports whether human control is active (play mode, or hybrid after takeover).
func (w *World) Playing() bool { return w.playing }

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

// Rat is a stub when the independent rat agent is not on this branch tip.
// Full rat agent lands via PR 9 merge; map overlay tolerates ok=false.
func (w *World) Rat() (agent.Snapshot, bool) {
	return agent.Snapshot{}, false
}
