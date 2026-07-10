//go:build raylib

package render

import (
	"maze/internal/assets"
	"maze/internal/world"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Draw renders the opaque 3D maze pass (and later alpha props).
//
// Draw order (design):
//  1. Opaque: walls (Y-scaled), floor, ceiling, globe walls — depth write ON
//  2. Alpha / billboards (props) — later PRs
//  3. 2D overlay after EndMode3D — UI package
//
// Wall / globe models are drawn with scale (1, WallHeight, 1) about the floor
// (mesh bottoms at y=0). Floor and ceiling are never Y-scaled; their textures
// stay bound to geometric planes across invert (camera Up only).
//
// cam should be built with CameraFromWorld / CameraFromPose using w.CameraUp().
// pose is used only if callers rebuild cam each frame; Draw itself uses cam as given.
//
// res is reserved for billboards / props in later PRs.
func Draw(w *world.World, res assets.Resources, models ModelSet, cam rl.Camera3D) {
	_ = res

	rl.BeginMode3D(cam)

	// --- 1) Opaque maze ---
	h := w.WallHeight()
	// Avoid a fully degenerate scale (some drivers dislike zero scale).
	if h < 1e-4 {
		h = 1e-4
	}
	wallScale := rl.NewVector3(1, h, 1)
	origin := rl.NewVector3(0, 0, 0)
	axisY := rl.NewVector3(0, 1, 0)

	if models.Walls.MeshCount > 0 {
		// Y-scale only: bottoms stay on the floor (mesh built with y∈[0, wallH]).
		rl.DrawModelEx(models.Walls, origin, axisY, 0, wallScale, rl.White)
	}
	if models.Floor.MeshCount > 0 {
		rl.DrawModel(models.Floor, origin, 1, rl.White)
	}
	if models.Ceiling.MeshCount > 0 {
		rl.DrawModel(models.Ceiling, origin, 1, rl.White)
	}
	if models.Globes.MeshCount > 0 {
		rl.DrawModelEx(models.Globes, origin, axisY, 0, wallScale, rl.White)
	}

	// Polyhedra rocks (opaque) — later PR.

	// --- 2) Alpha / billboard pass — later PRs (start, logos, rat, exit) ---
	// rl.BeginBlendMode(rl.BlendAlpha)
	// ...
	// rl.EndBlendMode()

	rl.EndMode3D()
}
