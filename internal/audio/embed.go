//go:build raylib

package audio

import "embed"

// Default minimal SFX WAVs (original-inspired recreations, not Microsoft assets).
// Used when no override dir supplies a given file.
//
// These files live under internal/audio/sounds/ because //go:embed cannot use
// paths outside this package. Keep them byte-identical to the design-layout
// tree assets/sounds/ (repo root). sounds_sync_test.go enforces that.
//
//go:embed sounds/*.wav
var soundFS embed.FS
