// Package agent implements pure kinematic movers and wall-follow decisions.
// It never imports raylib or any graphics/CGO package.
package agent

import (
	"math"

	"maze/internal/maze"
)

// Vec3 is a world-space position (pure; no raylib).
type Vec3 struct {
	X, Y, Z float32
}

// Handedness is the wall-follow prefer-hand.
// Session invert ties this: upright → RightHand, inverted → LeftHand.
// Owned by World; agents receive it as a decision argument.
type Handedness int

const (
	RightHand Handedness = iota
	LeftHand
)

// MovePhase is the discrete motion state of a Mover.
type MovePhase int

const (
	Idle MovePhase = iota
	Moving
	Turning
)

// Pose is kinematic only. Invert/Hand live on World (session), not here.
//
// Coordinate system matches design/render: +X East, +Z South, +Y up.
// Yaw is radians in XZ: forward = (sin(yaw), 0, cos(yaw)) so
// yaw 0 faces +Z (South) and yaw π/2 faces +X (East).
type Pose struct {
	CellX, CellY int
	Facing       maze.Dir
	WorldPos     Vec3
	Yaw          float32
}

// Mover is a cell-graph agent with continuous move/turn interpolation.
type Mover struct {
	Pose
	Phase            MovePhase
	Progress         float32 // 0..1 during Moving/Turning
	JustFinishedTurn bool

	// Interpolation endpoints.
	FromX, FromY int
	ToX, ToY     int
	FromYaw      float32
	ToYaw        float32

	// turnTarget is the discrete facing applied when a turn completes.
	turnTarget maze.Dir

	MoveSeconds float32
	TurnSeconds float32
	CellSize    float32
}

// Snapshot is a read-only view for render/HUD (built by World).
// Invert/Hand are denormalized copies of session orientation — not owned by the agent.
type Snapshot struct {
	Pose
	Invert bool
	Hand   Handedness
}

// eyeHeightFactor is mid-corridor eye height as a fraction of full wall height.
const eyeHeightFactor = 0.5

// DirYaw returns the yaw (radians) for a cardinal facing.
// Matches render.SpawnPose / CameraFromPose convention.
func DirYaw(d maze.Dir) float32 {
	switch d {
	case maze.East:
		return float32(math.Pi / 2)
	case maze.South:
		return 0
	case maze.West:
		return float32(-math.Pi / 2)
	case maze.North:
		return float32(math.Pi)
	default:
		return 0
	}
}

// CellCenter returns the world-space center of cell (cx, cy) at eye height.
func CellCenter(cx, cy int, cellSize float32) Vec3 {
	if cellSize <= 0 {
		cellSize = 2
	}
	return Vec3{
		X: float32(cx) * cellSize,
		Y: cellSize * eyeHeightFactor,
		Z: float32(cy) * cellSize,
	}
}

// Spawn places a Mover at the maze Start cell facing the first open passage
// (East, South, West, North order — same as render.SpawnPose).
func Spawn(g *maze.Grid, cellSize, moveSec, turnSec float32) Mover {
	return SpawnAt(g, g.Start.X, g.Start.Y, cellSize, moveSec, turnSec)
}

// SpawnAt places a Mover at (cx, cy) facing the first open passage
// (East, South, West, North). Used for the rat and any non-Start spawn.
func SpawnAt(g *maze.Grid, cx, cy int, cellSize, moveSec, turnSec float32) Mover {
	if cellSize <= 0 {
		cellSize = 2
	}
	if moveSec <= 0 {
		moveSec = 0.5
	}
	if turnSec <= 0 {
		turnSec = 0.5
	}
	facing := maze.South
	if g != nil && g.InBounds(cx, cy) {
		for _, d := range []maze.Dir{maze.East, maze.South, maze.West, maze.North} {
			if g.Passable(cx, cy, d) {
				facing = d
				break
			}
		}
	}
	return Mover{
		Pose: Pose{
			CellX:    cx,
			CellY:    cy,
			Facing:   facing,
			WorldPos: CellCenter(cx, cy, cellSize),
			Yaw:      DirYaw(facing),
		},
		Phase:       Idle,
		MoveSeconds: moveSec,
		TurnSeconds: turnSec,
		CellSize:    cellSize,
	}
}

// Snap cancels any in-progress lerp and locks pose to the logical cell center
// and discrete facing yaw. Used by rock/exit triggers (later PRs).
func (m *Mover) Snap() {
	m.Phase = Idle
	m.Progress = 0
	m.JustFinishedTurn = false
	m.WorldPos = CellCenter(m.CellX, m.CellY, m.CellSize)
	m.Yaw = DirYaw(m.Facing)
	m.FromX, m.FromY = m.CellX, m.CellY
	m.ToX, m.ToY = m.CellX, m.CellY
	m.FromYaw, m.ToYaw = m.Yaw, m.Yaw
}

// AtCell reports whether the logical cell equals (x, y).
func (m *Mover) AtCell(x, y int) bool {
	return m.CellX == x && m.CellY == y
}

// Update advances motion by dt seconds and, when Idle, starts the next
// wall-follow action using hand. dt < 0 is treated as 0.
func (m *Mover) Update(dt float32, g *maze.Grid, hand Handedness) {
	if dt < 0 {
		dt = 0
	}
	switch m.Phase {
	case Moving:
		m.advanceMove(dt)
	case Turning:
		m.advanceTurn(dt)
	case Idle:
		m.decide(g, hand)
	}
}

func (m *Mover) decide(g *maze.Grid, hand Handedness) {
	act := NextAction(g, m.CellX, m.CellY, m.Facing, hand, m.JustFinishedTurn)
	switch act.Kind {
	case ActionMove:
		m.startMove(act.Dir)
	case ActionTurn:
		m.startTurn(act.Dir)
	case ActionNone:
		// Sealed cell — nothing to do.
	}
}

func (m *Mover) startMove(dir maze.Dir) {
	dx, dy := dir.Delta()
	m.Phase = Moving
	m.Progress = 0
	m.JustFinishedTurn = false
	m.FromX, m.FromY = m.CellX, m.CellY
	m.ToX, m.ToY = m.CellX+dx, m.CellY+dy
	m.Facing = dir
	// Keep yaw aligned with facing while moving.
	m.Yaw = DirYaw(dir)
	m.FromYaw, m.ToYaw = m.Yaw, m.Yaw
}

func (m *Mover) startTurn(newFacing maze.Dir) {
	m.Phase = Turning
	m.Progress = 0
	m.JustFinishedTurn = false
	m.FromYaw = m.Yaw
	// Continuous ±90° along the short arc under the South=0 yaw convention:
	// maze-right decreases yaw, maze-left increases yaw (see signedTurnSteps).
	delta := signedTurnSteps(m.Facing, newFacing)
	m.ToYaw = m.FromYaw + float32(delta)*float32(math.Pi/2)
	m.turnTarget = newFacing
}

func (m *Mover) advanceMove(dt float32) {
	sec := m.MoveSeconds
	if sec <= 0 {
		sec = 0.5
	}
	m.Progress += dt / sec
	t := m.Progress
	if t >= 1 {
		m.CellX, m.CellY = m.ToX, m.ToY
		m.WorldPos = CellCenter(m.CellX, m.CellY, m.CellSize)
		m.Yaw = DirYaw(m.Facing)
		m.Phase = Idle
		m.Progress = 0
		m.JustFinishedTurn = false
		return
	}
	if t < 0 {
		t = 0
	}
	e := easeInOut(t)
	from := CellCenter(m.FromX, m.FromY, m.CellSize)
	to := CellCenter(m.ToX, m.ToY, m.CellSize)
	m.WorldPos = Vec3{
		X: from.X + (to.X-from.X)*e,
		Y: from.Y, // constant eye height
		Z: from.Z + (to.Z-from.Z)*e,
	}
}

func (m *Mover) advanceTurn(dt float32) {
	sec := m.TurnSeconds
	if sec <= 0 {
		sec = 0.5
	}
	m.Progress += dt / sec
	t := m.Progress
	if t >= 1 {
		m.Facing = m.turnTarget
		m.Yaw = DirYaw(m.Facing)
		m.Phase = Idle
		m.Progress = 0
		m.JustFinishedTurn = true
		return
	}
	if t < 0 {
		t = 0
	}
	e := easeInOut(t)
	m.Yaw = m.FromYaw + (m.ToYaw-m.FromYaw)*e
}

// signedTurnSteps returns the signed number of 90° yaw steps from → to.
//
// Yaw convention (forward = (sin yaw, 0, cos yaw)): South=0, East=+π/2,
// North=π, West=−π/2. Maze Dir order North→East→South→West is +1 for a right
// turn on the grid, but that right turn *decreases* yaw (North π → East π/2):
//
//	maze-right  → −1  (yaw −π/2)
//	maze-left   → +1  (yaw +π/2)
//	180°        → −2  (via right; wall-follow only issues ±90°)
func signedTurnSteps(from, to maze.Dir) int {
	d := (int(to) - int(from) + 4) % 4
	switch d {
	case 0:
		return 0
	case 1:
		return -1 // right 90°: yaw decreases
	case 2:
		return -2 // 180° via right
	case 3:
		return 1 // left 90°: yaw increases
	default:
		return 0
	}
}

// easeInOut is smoothstep: 3t² − 2t³ on [0,1].
func easeInOut(t float32) float32 {
	return t * t * (3 - 2*t)
}
