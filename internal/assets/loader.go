//go:build raylib

// Package assets loads GPU textures for the maze app (raylib only).
//
// Requires an active OpenGL context (InitWindow) before Load.
//
// # Texture sources
//
//  1. Optional override directory passed to Load (e.g. "assets/textures" or
//     a future config.TextureSet path) — preferred for local art iteration.
//  2. Embedded recreated PNGs from internal/assets/textures/ (//go:embed).
//     Editing those files requires a rebuild; they ship inside the binary.
//  3. Procedural GenImage* stand-ins if both of the above fail for a name.
//
// The design-layout tree assets/textures/ at the repo root is not loaded
// unless that path is passed to Load. Keep it byte-identical to
// internal/assets/textures/ (see textures_sync_test.go).
package assets

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// classicNames is the full set Load attempts. Order and names must match
// ClassicTextureNames (see names.go); enforced in init.
var classicNames = []struct {
	name     string
	tileable bool
	gen      func() rl.Texture2D
	set      func(*Resources, rl.Texture2D)
}{
	{NameWall, true, genWall, func(r *Resources, t rl.Texture2D) { r.Wall = t }},
	{NameFloor, true, genFloor, func(r *Resources, t rl.Texture2D) { r.Floor = t }},
	{NameCeiling, true, genCeiling, func(r *Resources, t rl.Texture2D) { r.Ceiling = t }},
	{NameWallGlobe, true, genWallGlobe, func(r *Resources, t rl.Texture2D) { r.WallGlobe = t }},
	{NameStart, false, genStart, func(r *Resources, t rl.Texture2D) { r.Start = t }},
	{NameExit, false, genExit, func(r *Resources, t rl.Texture2D) { r.Exit = t }},
	{NameRat, false, genRat, func(r *Resources, t rl.Texture2D) { r.Rat = t }},
	{NameOpenGLLogo, false, genOpenGLLogo, func(r *Resources, t rl.Texture2D) { r.OpenGLLogo = t }},
}

func init() {
	if len(classicNames) != len(ClassicTextureNames) {
		panic(fmt.Sprintf("assets: classicNames (%d) != ClassicTextureNames (%d)",
			len(classicNames), len(ClassicTextureNames)))
	}
	for i, e := range classicNames {
		if e.name != ClassicTextureNames[i] {
			panic(fmt.Sprintf("assets: classicNames[%d]=%q != ClassicTextureNames[%d]=%q",
				i, e.name, i, ClassicTextureNames[i]))
		}
	}
}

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
// Returns an error if any texture is still invalid after the full chain
// (typically missing GL context or GPU failure). Partial loads are unloaded
// before the error is returned.
func Load(dir string) (Resources, error) {
	var r Resources
	for _, e := range classicNames {
		t := loadOne(dir, e.name, e.tileable, e.gen)
		if !rl.IsTextureValid(t) {
			r.Unload()
			return Resources{}, fmt.Errorf("assets: failed to load %s after dir/embed/procedural (need InitWindow / GL context?)", e.name)
		}
		e.set(&r, t)
	}
	return r, nil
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
	if !rl.IsTextureValid(t) {
		return t
	}
	if tileable {
		rl.SetTextureWrap(t, rl.WrapRepeat)
	} else {
		// Clamp billboards to avoid edge bleed with bilinear filtering.
		rl.SetTextureWrap(t, rl.WrapClamp)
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
		if img != nil {
			rl.UnloadImage(img)
		}
		return rl.Texture2D{}, false
	}
	defer rl.UnloadImage(img)
	t := rl.LoadTextureFromImage(img)
	if !rl.IsTextureValid(t) {
		return rl.Texture2D{}, false
	}
	return t, true
}

// textureFromImage uploads img to the GPU and unloads the CPU image.
// Returns an invalid Texture2D if img is nil/invalid or upload fails.
func textureFromImage(img *rl.Image) rl.Texture2D {
	if img == nil {
		return rl.Texture2D{}
	}
	if !rl.IsImageValid(img) {
		rl.UnloadImage(img)
		return rl.Texture2D{}
	}
	defer rl.UnloadImage(img)
	t := rl.LoadTextureFromImage(img)
	if !rl.IsTextureValid(t) {
		return rl.Texture2D{}
	}
	return t
}

// --- procedural fallbacks (classic palette approximations) ---

// procSize matches the shipped embed PNG resolution (64² MVP).
// Bump together with assets when moving to design-preferred 256²+.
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
	// Solid blue stand-in for globe decal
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
