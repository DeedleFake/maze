package audio_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"maze/internal/audio"
)

// TestSoundTreesInSync ensures assets/sounds/ (design/shipping layout) and
// internal/audio/sounds/ (//go:embed sources) stay byte-identical for every
// name in audio.ClassicSoundNames.
//
// Pure test: no raylib build tag. go test cwd is this package directory.
func TestSoundTreesInSync(t *testing.T) {
	embedDir := "sounds"
	shipDir := filepath.Join("..", "..", "assets", "sounds")

	for _, name := range audio.ClassicSoundNames {
		embedPath := filepath.Join(embedDir, name)
		shipPath := filepath.Join(shipDir, name)

		embedData, err := os.ReadFile(embedPath)
		if err != nil {
			t.Errorf("embed tree missing %s: %v", embedPath, err)
			continue
		}
		shipData, err := os.ReadFile(shipPath)
		if err != nil {
			t.Errorf("shipping tree missing %s: %v", shipPath, err)
			continue
		}
		if !bytes.Equal(embedData, shipData) {
			t.Errorf("%s differs between %s and %s (%d vs %d bytes)",
				name, embedPath, shipPath, len(embedData), len(shipData))
		}
	}
}
