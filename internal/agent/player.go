package agent

import (
	"math"

	"maze/internal/collision"
	"maze/internal/input"
	"maze/internal/maze"
)

// CollisionRadiusFactor is the play-mode circle radius as a fraction of CellSize
// (design: r = 0.2 × CellSize).
const CollisionRadiusFactor = 0.2

// mouseSensDefault is radians of yaw per pixel of MouseDX (right = look right).
const mouseSensDefault = 0.003

// IsPlayControl reports whether in contains movement or look intent that should
// take over from auto (hybrid) or drive play-mode motion.
// ToggleMap / Quit alone do not count; MouseMoved only counts when mouseLook.
func IsPlayControl(in input.State, mouseLook bool) bool {
	if in.Forward || in.Back || in.Left || in.Right || in.TurnLeft || in.TurnRight {
		return true
	}
	if mouseLook && in.MouseMoved {
		return true
	}
	return false
}

// WorldToCell maps world XZ to the nearest logical cell (round to cell center).
// Cell centers are at (cx*cellSize, cy*cellSize). Used for play-mode triggers.
func WorldToCell(worldX, worldZ, cellSize float32) (cx, cy int) {
	if cellSize <= 0 {
		cellSize = 2
	}
	cx = int(math.Round(float64(worldX / cellSize)))
	cy = int(math.Round(float64(worldZ / cellSize)))
	return cx, cy
}

// YawToDir returns the nearest cardinal facing for yaw (same convention as DirYaw).
func YawToDir(yaw float32) maze.Dir {
	// Normalize to (-π, π].
	y := float64(yaw)
	for y <= -math.Pi {
		y += 2 * math.Pi
	}
	for y > math.Pi {
		y -= 2 * math.Pi
	}
	// South=0, East=+π/2, North=±π, West=−π/2.
	const half = math.Pi / 4
	switch {
	case y >= -half && y < half:
		return maze.South
	case y >= half && y < 3*half:
		return maze.East
	case y >= -3*half && y < -half:
		return maze.West
	default:
		return maze.North
	}
}

// UpdatePlay advances continuous first-person motion for one frame.
//
// - Cancels any discrete auto lerp (Phase → Idle).
// - Yaw from TurnLeft/TurnRight and optional mouse look (MouseDX only; pitch stays 0).
// - Invert is camera-only (World.CameraUp); mouse X still yaws in the maze plane.
// - invertMouseY is reserved (no pitch in v1) and ignored.
// - WASD / arrows: move with slide collision; speed ≈ CellSize/MoveSeconds.
// - Logical CellX/Y from nearest cell center for the same rock/exit triggers as auto.
func (m *Mover) UpdatePlay(dt float32, g *maze.Grid, in input.State, mouseLook, invertMouseY bool) {
	_ = invertMouseY // no pitch; invert handled via camera Up
	if dt < 0 {
		dt = 0
	}
	cs := m.CellSize
	if cs <= 0 {
		cs = 2
	}

	// Continuous mode: no cell-step lerp.
	m.Phase = Idle
	m.Progress = 0
	m.JustFinishedTurn = false

	// Keyboard turn: full 90° in TurnSeconds (same pace as auto).
	turnSec := m.TurnSeconds
	if turnSec <= 0 {
		turnSec = 0.5
	}
	turnRate := float32(math.Pi/2) / turnSec
	if in.TurnLeft {
		m.Yaw += turnRate * dt
	}
	if in.TurnRight {
		m.Yaw -= turnRate * dt
	}
	// Mouse look: positive MouseDX (right) → look right → yaw decreases.
	if mouseLook && in.MouseMoved {
		m.Yaw -= in.MouseDX * mouseSensDefault
	}

	// Move wish in yaw space: forward=(sin,cos), right=(cos,−sin).
	s := float32(math.Sin(float64(m.Yaw)))
	c := float32(math.Cos(float64(m.Yaw)))
	var wx, wz float32
	if in.Forward {
		wx += s
		wz += c
	}
	if in.Back {
		wx -= s
		wz -= c
	}
	if in.Right {
		wx += c
		wz -= s
	}
	if in.Left {
		wx -= c
		wz += s
	}
	if wx != 0 || wz != 0 {
		// Normalize diagonal.
		inv := float32(1 / math.Sqrt(float64(wx*wx+wz*wz)))
		wx *= inv
		wz *= inv
		moveSec := m.MoveSeconds
		if moveSec <= 0 {
			moveSec = 0.5
		}
		speed := cs / moveSec
		delta := collision.Vec2{X: wx * speed * dt, Z: wz * speed * dt}
		pos := collision.Vec2{X: m.WorldPos.X, Z: m.WorldPos.Z}
		radius := CollisionRadiusFactor * cs
		pos = collision.MoveWithCollision(g, cs, pos, delta, radius)
		m.WorldPos.X = pos.X
		m.WorldPos.Z = pos.Z
	}
	m.WorldPos.Y = cs * eyeHeightFactor

	m.CellX, m.CellY = WorldToCell(m.WorldPos.X, m.WorldPos.Z, cs)
	m.Facing = YawToDir(m.Yaw)
}
