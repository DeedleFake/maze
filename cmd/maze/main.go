//go:build raylib

package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"os"

	"maze/internal/assets"
	"maze/internal/config"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func main() {
	if err := run(); err != nil {
		// Config help exits 0; other errors exit non-zero after defers in run.
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		log.Print(err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		// -h / -help already printed usage to stderr.
		if errors.Is(err, flag.ErrHelp) {
			return err
		}
		return fmt.Errorf("maze: %w", err)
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

	// Prefer design-layout dir when present (local art iteration from repo root).
	// Embed + procedural still cover missing files / packaged binary runs.
	// GPU textures need an active OpenGL context (after InitWindow).
	// TextureSet override lands fully in PR 13; for now prefer classic dir when present.
	res, err := assets.Load(textureDir())
	if err != nil {
		// Return so deferred CloseWindow runs; main exits non-zero.
		// Do not log.Fatal here — os.Exit skips defers.
		return err
	}
	defer res.Unload()

	// WindowShouldClose is true on the window close button and on ESC
	// (raylib default exit key). Later PRs may SetExitKey(0) and route
	// quit through input.State.Quit / shouldQuit instead.
	for !rl.WindowShouldClose() {
		rl.BeginDrawing()
		rl.ClearBackground(rl.Black)
		rl.EndDrawing()
	}
	return nil
}

// textureDir returns "assets/textures" when that directory exists (cwd-relative),
// otherwise "" so Load uses embed + procedural only.
func textureDir() string {
	const dir = "assets/textures"
	st, err := os.Stat(dir)
	if err == nil && st.IsDir() {
		return dir
	}
	return ""
}
