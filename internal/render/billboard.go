//go:build raylib

package render

import (
	"maze/internal/assets"
	"maze/internal/world"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Billboard draw policy (design):
//
//   - Camera-facing via DrawBillboard so sprites stay readable when session
//     Invert is true (no extra 180° flip; not double-flipped relative to view).
//   - World-space height y ≈ CellSize/2 (mid-corridor) even when inverted.
//   - Opaque maze first (depth write ON); alpha billboards after.
//   - Depth TEST stays on so walls correctly occlude props.
//   - Depth MASK off during the alpha pass so translucent exit smiley does not
//     leave opaque-square fringes in the depth buffer for later sprites.
//   - Draw order within alpha: start, logos, rat, exit last (most translucent).
//     Rocks are opaque polyhedra, not billboards (PR 10).
//
// Tint: Start/logos/rat fully opaque white; Exit uses a soft alpha tint for the
// classic translucent smiley look (texture alpha + tint.A).

// billboardScale is world size of a square billboard relative to cell size.
const billboardScale = 0.85

// ratBillboardScale is slightly smaller than logos/start so the rat reads as a floor creature.
const ratBillboardScale = 0.55

// exitTint is white with partial alpha for the translucent smiley.
var exitTint = rl.NewColor(255, 255, 255, 200)

// DrawBillboards draws start/logos/rat/exit in the alpha pass.
// Call after opaque maze geometry, still inside BeginMode3D.
//
// cam must match the active Mode3D camera (CameraFromWorld).
func DrawBillboards(w *world.World, res assets.Resources, cam rl.Camera3D) {
	g := w.Maze()
	if g == nil {
		return
	}
	cellSize := w.CellSize()
	if cellSize <= 0 {
		cellSize = 2
	}
	scale := cellSize * billboardScale
	ratScale := cellSize * ratBillboardScale
	// Mid-corridor height (design eyeHeightFactor / wall mid).
	y := cellSize * 0.5
	// Rat slightly lower so it sits near the floor.
	ratY := cellSize * 0.35

	// Collect draw lists: non-exit first, exit last.
	var starts, logos, exits []world.Prop
	for _, p := range w.Props() {
		if !p.Alive {
			continue
		}
		switch p.Kind {
		case world.PropStart:
			starts = append(starts, p)
		case world.PropLogo:
			logos = append(logos, p)
		case world.PropExit:
			exits = append(exits, p)
		}
	}

	// Alpha blend + depth test ON, depth write OFF (see package comment).
	rl.BeginBlendMode(rl.BlendAlpha)
	rl.DisableDepthMask()
	defer func() {
		rl.EnableDepthMask()
		rl.EndBlendMode()
	}()

	for _, p := range starts {
		tex := res.Start
		if !rl.IsTextureValid(tex) {
			continue
		}
		pos := rl.NewVector3(float32(p.CellX)*cellSize, y, float32(p.CellY)*cellSize)
		rl.DrawBillboard(cam, tex, pos, scale, rl.White)
	}

	for _, p := range logos {
		tex := res.OpenGLLogo
		if !rl.IsTextureValid(tex) {
			continue
		}
		pos := rl.NewVector3(float32(p.CellX)*cellSize, y, float32(p.CellY)*cellSize)
		rl.DrawBillboard(cam, tex, pos, scale, rl.White)
	}

	// Living rat agent (not the static PropRatSpawn cell).
	if snap, ok := w.Rat(); ok {
		tex := res.Rat
		if rl.IsTextureValid(tex) {
			pos := rl.NewVector3(snap.WorldPos.X, ratY, snap.WorldPos.Z)
			rl.DrawBillboard(cam, tex, pos, ratScale, rl.White)
		}
	}

	// Exit last (most translucent).
	for _, p := range exits {
		tex := res.Exit
		if !rl.IsTextureValid(tex) {
			continue
		}
		pos := rl.NewVector3(float32(p.CellX)*cellSize, y, float32(p.CellY)*cellSize)
		rl.DrawBillboard(cam, tex, pos, scale, exitTint)
	}
}
