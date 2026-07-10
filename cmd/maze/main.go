//go:build raylib

package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"maze/internal/assets"
	"maze/internal/audio"
	"maze/internal/config"
	"maze/internal/input"
	"maze/internal/platform/rlinput"
	"maze/internal/render"
	"maze/internal/ui"
	"maze/internal/world"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		// -h / -help already printed usage to stderr.
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		fmt.Fprintf(os.Stderr, "maze: %v\n", err)
		os.Exit(2)
	}

	var flags uint32
	if cfg.VSync {
		flags |= uint32(rl.FlagVsyncHint)
	}
	if cfg.Fullscreen {
		flags |= uint32(rl.FlagFullscreenMode)
	}
	if flags != 0 {
		rl.SetConfigFlags(flags)
	}

	rl.InitWindow(int32(cfg.WindowW), int32(cfg.WindowH), "Maze")
	defer rl.CloseWindow()
	// Route ESC through input.State.Quit / shouldQuit (not raylib default exit).
	rl.SetExitKey(0)
	rl.SetTargetFPS(60)

	// Mouse look: capture cursor when enabled (play or hybrid can use look).
	if cfg.MouseLook {
		rl.DisableCursor()
	}

	res, err := assets.Load(textureDir(cfg))
	if err != nil {
		fmt.Fprintf(os.Stderr, "maze: assets: %v\n", err)
		os.Exit(1)
	}
	defer res.Unload()

	sfx := audio.Load(cfg.Sound, soundDir())
	defer sfx.Unload()

	w := world.New(cfg)

	// Build static maze meshes once; rebuild only when maze seed changes.
	models := render.BuildMazeModels(w.Maze(), w.GlobeFaces(), res, cfg.CellSize, cfg.WallThickness)
	defer models.Unload()

	// Rock polyhedra: process lifetime (not per maze).
	poly := render.LoadPolyhedra()
	defer poly.Unload()

	// Quit-on-input default: auto+fullscreen only (EffectiveQuitOnInput).
	// Play / hybrid defaults off; ESC and window close always quit.
	quitOnInput := cfg.EffectiveQuitOnInput()
	showMap := cfg.ShowMap
	hudOpts := ui.OptionsFromConfig(cfg)

	for !rl.WindowShouldClose() {
		dt := rl.GetFrameTime()
		in := rlinput.Sample()

		if shouldQuit(quitOnInput, in) {
			break
		}
		if in.ToggleMap {
			showMap = !showMap
		}

		prevSeed := w.Maze().Seed
		w.Update(dt, in)

		// Minimal SFX: footstep / turn / exit (no-op when muted or missing).
		ev := w.Events()
		if ev.MoveStarted {
			sfx.PlayMove()
		}
		if ev.TurnStarted {
			sfx.PlayTurn()
		}
		if ev.ExitReached {
			sfx.PlayExit()
		}

		if w.Maze().Seed != prevSeed {
			models.Unload()
			models = render.BuildMazeModels(w.Maze(), w.GlobeFaces(), res, cfg.CellSize, cfg.WallThickness)
		}

		// Camera follows the player pose; Up from session orientation
		// (CameraUp eases during Inverting; textures stay on geometric planes).
		snap := w.Player()
		pose := render.Pose{
			X:   snap.WorldPos.X,
			Y:   snap.WorldPos.Y,
			Z:   snap.WorldPos.Z,
			Yaw: snap.Yaw,
		}
		cam := render.CameraFromWorld(w, pose, cfg.FOV)

		rl.BeginDrawing()
		rl.ClearBackground(rl.Black)
		render.Draw(w, res, models, poly, cam)

		// 2D overlays after EndMode3D (map + HUD/compass).
		if showMap {
			render.DrawMapOverlay(w, 0) // 0 → default ~200px top-right
		}
		// Show play/hybrid mode in debug when applicable.
		hudOpts.ShowDebug = true
		ui.Draw(w, cfg, hudOpts)

		rl.EndDrawing()
	}
}

// shouldQuit implements the screensaver quit policy:
//   - ESC (in.Quit) always quits
//   - When quitOnInput (default: auto+fullscreen): any key or mouse move quits
//   - Play mode leaves quitOnInput false by default so look/move do not exit
func shouldQuit(quitOnInput bool, in input.State) bool {
	if in.Quit {
		return true
	}
	if quitOnInput && (in.AnyKey || in.MouseMoved) {
		return true
	}
	return false
}

func textureDir(cfg config.Config) string {
	// Prefer explicit TextureSet directory when not "classic".
	if cfg.TextureSet != "" && cfg.TextureSet != "classic" {
		if st, err := os.Stat(cfg.TextureSet); err == nil && st.IsDir() {
			return cfg.TextureSet
		}
	}
	const dir = "assets/textures"
	st, err := os.Stat(dir)
	if err == nil && st.IsDir() {
		return dir
	}
	return ""
}

func soundDir() string {
	const dir = "assets/sounds"
	st, err := os.Stat(dir)
	if err == nil && st.IsDir() {
		return dir
	}
	return ""
}
