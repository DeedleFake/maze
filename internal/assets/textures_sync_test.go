package assets_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// classic basenames that must exist in both texture trees.
var textureNames = []string{
	"wall.png",
	"floor.png",
	"ceiling.png",
	"wall_globe.png",
	"start.png",
	"exit.png",
	"rat.png",
	"opengl_logo.png",
}

// TestTextureTreesInSync ensures assets/textures/ (design/shipping layout) and
// internal/assets/textures/ (//go:embed sources) stay byte-identical.
//
// Pure test: no raylib build tag. go test cwd is this package directory.
func TestTextureTreesInSync(t *testing.T) {
	embedDir := "textures"
	shipDir := filepath.Join("..", "..", "assets", "textures")

	for _, name := range textureNames {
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
