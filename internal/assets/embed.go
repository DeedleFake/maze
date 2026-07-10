//go:build raylib

package assets

import "embed"

// Default recreated PNGs (not Microsoft originals). Used when no override dir
// supplies a given file. Missing embed entries fall back to procedural images.
//
//go:embed textures/*.png
var textureFS embed.FS
