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

	quitOnInput := cfg.EffectiveQuitOnInput()

	for !rl.WindowShouldClose() {
		dt := rl.GetFrameTime()
		in := rlinput.Sample()

		// Quit: ESC always; classic screensaver quit-on-input when effective
		// (default: auto+fullscreen only — off in play / hybrid-after-takeover
		// is enforced by EffectiveQuitOnInput for mode play; hybrid still uses
		// mode string hybrid so quit-on-input stays off unless auto+fullscreen).
		if in.Quit {
			break
		}
		if quitOnInput && (in.AnyKey || in.MouseMoved) {
			break
		}

		prevSeed := w.Maze().Seed
		w.Update(dt, in)

		if w.Maze().Seed != prevSeed {
			models.Unload()
			models = render.BuildMazeModels(w.Maze(), w.GlobeFaces(), res, cfg.CellSize, cfg.WallThickness)
		}

		// Camera follows the player pose; Up from session orientation
		// (CameraUp eases during Inverting; textures stay on geometric planes).
		// Invert-aware mouse look is camera-only: same yaw in maze plane.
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

		// Debug HUD (phase / wall height) until ui package lands.
		mode := cfg.ControlMode
		if w.Playing() {
			mode = mode + "/play"
		}
		line := fmt.Sprintf("phase=%s  wall=%.2f  seed=%d  invert=%v  cell=%d,%d  %s",
			w.Phase(), w.WallHeight(), w.Maze().Seed, w.Invert(),
			snap.CellX, snap.CellY, mode)
		rl.DrawText(line, 16, 16, 20, rl.RayWhite)
		if cfg.ShowFPS {
			rl.DrawFPS(int32(cfg.WindowW)-100, 16)
		}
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
