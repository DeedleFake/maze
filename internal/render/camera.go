//go:build raylib

package render

import (
	"math"

	"maze/internal/maze"
	"maze/internal/world"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Pose is a first-person view pose in world space.
// Matches the eventual agent.Pose shape (position + yaw) without depending on agent.
//
// Coordinate system (design): +X East, +Z South, +Y up when not inverted.
// Yaw is radians in XZ: forward = (sin(yaw), 0, cos(yaw)) so
// yaw 0 faces +Z (South) and yaw π/2 faces +X (East).
type Pose struct {
	X, Y, Z float32
	Yaw     float32
}

// CameraFromPose maps a view pose and up vector into rl.Camera3D.
// Callers should pass World.CameraUp() for Up (including during invert animation).
func CameraFromPose(pose Pose, upX, upY, upZ, fovy float32) rl.Camera3D {
	if fovy <= 0 {
		fovy = 60
	}
	eye := rl.NewVector3(pose.X, pose.Y, pose.Z)
	s := float32(math.Sin(float64(pose.Yaw)))
	c := float32(math.Cos(float64(pose.Yaw)))
	target := rl.NewVector3(eye.X+s, eye.Y, eye.Z+c)
	up := rl.NewVector3(upX, upY, upZ)
	// Last-resort safety if a caller passes a degenerate up; World.CameraUp
	// keeps ‖Up‖≈1 during invert, so this should not fire in normal play.
	if math.Abs(float64(up.X))+math.Abs(float64(up.Y))+math.Abs(float64(up.Z)) < 1e-6 {
		up = rl.NewVector3(0, 1, 0)
	}
	return rl.NewCamera3D(eye, target, up, fovy, rl.CameraPerspective)
}

// CameraFromWorld builds a Camera3D from world session up and a pose.
func CameraFromWorld(w *world.World, pose Pose, fovy float32) rl.Camera3D {
	ux, uy, uz := w.CameraUp()
	return CameraFromPose(pose, ux, uy, uz, fovy)
}

// eyeHeightFactor is mid-corridor eye height as a fraction of full wall height
// (wall height == cellSize). Design: y ≈ H/2.
const eyeHeightFactor = 0.5

// SpawnPose places the eye in the maze Start cell at mid-height, looking into
// the first open passage (or South if sealed — should not happen in a perfect maze).
// Used until the agent package drives the camera from a live Pose.
func SpawnPose(g *maze.Grid, cellSize float32) Pose {
	if cellSize <= 0 {
		cellSize = 2
	}
	sx, sy := g.Start.X, g.Start.Y
	pose := Pose{
		X:   float32(sx) * cellSize,
		Y:   cellSize * eyeHeightFactor,
		Z:   float32(sy) * cellSize,
		Yaw: 0,
	}
	for _, d := range []maze.Dir{maze.East, maze.South, maze.West, maze.North} {
		if g.Passable(sx, sy, d) {
			pose.Yaw = dirYaw(d)
			return pose
		}
	}
	return pose
}

func dirYaw(d maze.Dir) float32 {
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
