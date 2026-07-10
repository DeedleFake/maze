//go:build raylib

package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"maze/internal/assets"
	"maze/internal/config"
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
	rl.SetTargetFPS(60)

	res, err := assets.Load(textureDir())
	if err != nil {
		fmt.Fprintf(os.Stderr, "maze: assets: %v\n", err)
		os.Exit(1)
	}
	defer res.Unload()

	w := world.New(cfg)

	// Build static maze meshes once; rebuild only when maze seed changes.
	models := render.BuildMazeModels(w.Maze(), w.GlobeFaces(), res, cfg.CellSize, cfg.WallThickness)
	defer models.Unload()

	// Rock polyhedra: process lifetime (not per maze).
	poly := render.LoadPolyhedra()
	defer poly.Unload()

	// Runtime overlay toggles (initialized from config; M flips map).
	showMap := cfg.ShowMap
	showCompass := cfg.ShowCompass
	hudOpts := ui.Options{
		ShowCompass: showCompass,
		ShowFPS:     cfg.ShowFPS,
		ShowDebug:   true,
	}

	// WindowShouldClose is true on the window close button and on ESC
	// (raylib default exit key). Later PRs may SetExitKey(0) and route
	// quit through input.State.Quit / shouldQuit instead.
	for !rl.WindowShouldClose() {
		dt := rl.GetFrameTime()
		in := rlinput.Sample()
		if in.ToggleMap {
			showMap = !showMap
		}

		prevSeed := w.Maze().Seed
		w.Update(dt, in)

		if w.Maze().Seed != prevSeed {
			models.Unload()
			models = render.BuildMazeModels(w.Maze(), w.GlobeFaces(), res, cfg.CellSize, cfg.WallThickness)
		}

		// Camera follows the auto agent pose; Up from session orientation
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
		hudOpts.ShowCompass = showCompass
		ui.Draw(w, cfg, hudOpts)

		rl.EndDrawing()
	}
}

func textureDir() string {
	const dir = "assets/textures"
	st, err := os.Stat(dir)
	if err == nil && st.IsDir() {
		return dir
	}
	return ""
}
