//go:build raylib

package assets

import "embed"

// Default recreated PNGs (not Microsoft originals). Used when no override dir
// supplies a given file. Missing embed entries fall back to procedural images.
//
// These files live under internal/assets/textures/ because //go:embed cannot
// use paths outside this package. Keep them byte-identical to the design-layout
// tree assets/textures/ (repo root). textures_sync_test.go enforces that.
//
//go:embed textures/*.png
var textureFS embed.FS
