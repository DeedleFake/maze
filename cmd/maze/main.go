//go:build raylib

package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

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

	// GPU textures need an active OpenGL context (after InitWindow).
	// texture_set / -texture-set: "classic" prefers assets/textures when present,
	// else embed + procedural; any other value is a validated override directory.
	res, err := assets.Load(textureDir(cfg))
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

// textureDir resolves the assets.Load override directory from cfg.TextureSet.
// "classic" uses assets/textures when that cwd-relative dir exists, else ""
// (embed + procedural). Custom paths are used as-is (already validated/cleaned).
func textureDir(cfg config.Config) string {
	if !strings.EqualFold(cfg.TextureSet, "classic") {
		return cfg.TextureSet
	}
	const dir = "assets/textures"
	st, err := os.Stat(dir)
	if err == nil && st.IsDir() {
		return dir
	}
	return ""
}
