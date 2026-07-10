// Package assets loads GPU textures for the maze app (raylib).
//
// Production sources are tagged //go:build raylib and need an OpenGL context.
// Pure builds still include this package so texture-tree sync tests can run
// under plain go test ./... without CGO.
package assets
