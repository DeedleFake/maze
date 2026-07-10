package assets

// Texture file basenames (classic set). Pure — no raylib.
// Used by Load (raylib build) and dual-tree sync tests.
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

// ClassicTextureNames is the ordered classic set for both trees and Load.
// Load's classicNames table must match this list (same names, same order);
// that is checked in init under -tags=raylib.
var ClassicTextureNames = []string{
	NameWall,
	NameFloor,
	NameCeiling,
	NameWallGlobe,
	NameStart,
	NameExit,
	NameRat,
	NameOpenGLLogo,
}
