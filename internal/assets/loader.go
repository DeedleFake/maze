//go:build raylib

// Package assets loads GPU textures for the maze app (raylib only).
// Requires an active OpenGL context (InitWindow) before Load.
package assets

import (
	"image/color"
	"os"
	"path/filepath"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Texture file basenames (classic set).
const (
	NameWall       = "wall.png"
	NameFloor      = "floor.png"
	NameCeiling    = "ceiling.png"
	NameWallGlobe  = "wall_globe.png"
	NameStart      = "start.png"
	NameExit       = "exit.png"
	NameRat        = "rat.png"
	NameOpenGLLogo = "opengl_logo.png"
)

// Resources holds loaded GPU textures. Call Unload when finished.
type Resources struct {
	Wall       rl.Texture2D
	Floor      rl.Texture2D
	Ceiling    rl.Texture2D
	WallGlobe  rl.Texture2D
	Start      rl.Texture2D
	Exit       rl.Texture2D
	Rat        rl.Texture2D
	OpenGLLogo rl.Texture2D
}

// Load loads the classic texture set.
//
// Resolution order for each name:
//  1. file under dir (if dir is non-empty)
//  2. embedded PNG under textures/
//  3. procedural GenImage* fallback
//
// dir may be empty (embed + procedural only). Requires InitWindow first.
func Load(dir string) Resources {
	return Resources{
		Wall:       loadOne(dir, NameWall, true, genWall),
		Floor:      loadOne(dir, NameFloor, true, genFloor),
		Ceiling:    loadOne(dir, NameCeiling, true, genCeiling),
		WallGlobe:  loadOne(dir, NameWallGlobe, true, genWallGlobe),
		Start:      loadOne(dir, NameStart, false, genStart),
		Exit:       loadOne(dir, NameExit, false, genExit),
		Rat:        loadOne(dir, NameRat, false, genRat),
		OpenGLLogo: loadOne(dir, NameOpenGLLogo, false, genOpenGLLogo),
	}
}

// Unload releases all GPU textures. Safe on zero-value Resources.
func (r *Resources) Unload() {
	unload(r.Wall)
	unload(r.Floor)
	unload(r.Ceiling)
	unload(r.WallGlobe)
	unload(r.Start)
	unload(r.Exit)
	unload(r.Rat)
	unload(r.OpenGLLogo)
	*r = Resources{}
}

func unload(t rl.Texture2D) {
	if rl.IsTextureValid(t) {
		rl.UnloadTexture(t)
	}
}

func loadOne(dir, name string, tileable bool, gen func() rl.Texture2D) rl.Texture2D {
	if dir != "" {
		if t, ok := tryLoadFile(filepath.Join(dir, name)); ok {
			return finish(t, tileable)
		}
	}
	if t, ok := tryLoadEmbed(name); ok {
		return finish(t, tileable)
	}
	return finish(gen(), tileable)
}

func finish(t rl.Texture2D, tileable bool) rl.Texture2D {
	if rl.IsTextureValid(t) && tileable {
		rl.SetTextureWrap(t, rl.WrapRepeat)
	}
	return t
}

func tryLoadFile(path string) (rl.Texture2D, bool) {
	if _, err := os.Stat(path); err != nil {
		return rl.Texture2D{}, false
	}
	t := rl.LoadTexture(path)
	if !rl.IsTextureValid(t) {
		return rl.Texture2D{}, false
	}
	return t, true
}

func tryLoadEmbed(name string) (rl.Texture2D, bool) {
	data, err := textureFS.ReadFile("textures/" + name)
	if err != nil || len(data) == 0 {
		return rl.Texture2D{}, false
	}
	img := rl.LoadImageFromMemory(".png", data, int32(len(data)))
	if img == nil || !rl.IsImageValid(img) {
		return rl.Texture2D{}, false
	}
	defer rl.UnloadImage(img)
	t := rl.LoadTextureFromImage(img)
	if !rl.IsTextureValid(t) {
		return rl.Texture2D{}, false
	}
	return t, true
}

func textureFromImage(img *rl.Image) rl.Texture2D {
	defer rl.UnloadImage(img)
	return rl.LoadTextureFromImage(img)
}

// --- procedural fallbacks (classic palette approximations) ---

const procSize = 64

func genWall() rl.Texture2D {
	// Red brick checker stand-in
	img := rl.GenImageChecked(procSize, procSize, 8, 4,
		color.RGBA{R: 170, G: 50, B: 40, A: 255},
		color.RGBA{R: 140, G: 40, B: 35, A: 255},
	)
	return textureFromImage(img)
}

func genFloor() rl.Texture2D {
	// Brown wood-ish planks
	img := rl.GenImageChecked(procSize, procSize, 4, 16,
		color.RGBA{R: 150, G: 100, B: 50, A: 255},
		color.RGBA{R: 120, G: 80, B: 40, A: 255},
	)
	return textureFromImage(img)
}

func genCeiling() rl.Texture2D {
	// Light asbestos-tile grid
	img := rl.GenImageChecked(procSize, procSize, 8, 8,
		color.RGBA{R: 200, G: 200, B: 195, A: 255},
		color.RGBA{R: 175, G: 175, B: 170, A: 255},
	)
	return textureFromImage(img)
}

func genWallGlobe() rl.Texture2D {
	// Blue noise stand-in for globe decal
	img := rl.GenImageColor(procSize, procSize, color.RGBA{R: 40, G: 80, B: 160, A: 255})
	return textureFromImage(img)
}

func genStart() rl.Texture2D {
	img := rl.GenImageColor(procSize, procSize, color.RGBA{R: 40, G: 180, B: 60, A: 255})
	return textureFromImage(img)
}

func genExit() rl.Texture2D {
	img := rl.GenImageColor(procSize, procSize, color.RGBA{R: 240, G: 210, B: 40, A: 220})
	return textureFromImage(img)
}

func genRat() rl.Texture2D {
	img := rl.GenImageColor(procSize, procSize, color.RGBA{R: 110, G: 80, B: 60, A: 255})
	return textureFromImage(img)
}

func genOpenGLLogo() rl.Texture2D {
	img := rl.GenImageChecked(procSize, procSize, 2, 2,
		color.RGBA{R: 100, G: 180, B: 255, A: 255},
		color.RGBA{R: 255, G: 100, B: 100, A: 255},
	)
	return textureFromImage(img)
}
