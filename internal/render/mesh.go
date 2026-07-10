//go:build raylib

// Package render maps world state and assets to raylib draw calls.
// All files in this package require -tags=raylib.
package render

import (
	"maze/internal/assets"
	"maze/internal/maze"
	"maze/internal/world"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// ModelSet holds static maze geometry built once per maze.
// Walls and Globes are Y-scaled at draw time by World.WallHeight();
// Floor and Ceiling are never scaled.
//
// Partition rule: every undirected wall edge appears in exactly one of
// Walls or Globes (never both — that would Z-fight). Globes may be empty
// until prop placement lands (PR 9).
type ModelSet struct {
	Walls   rl.Model
	Floor   rl.Model
	Ceiling rl.Model
	Globes  rl.Model // MeshCount == 0 when no globe faces

	// CellSize is the world units per cell used at build time.
	CellSize float32
	// MazeSeed is Grid.Seed at build time (rebuild when it changes).
	MazeSeed int64

	// retain keeps custom-mesh CPU arrays alive until Unload (GPU models
	// hold pointers into these slices; C free is skipped by detaching first).
	retain []meshRetain
	// customWalls / customGlobes: true when Walls/Globes use Go-backed meshes.
	customWalls  bool
	customGlobes bool
}

// meshRetain holds Go-backed vertex arrays for a custom Mesh.
type meshRetain struct {
	vertices  []float32
	texcoords []float32
	normals   []float32
}

// Unload releases GPU models. Safe on a zero ModelSet.
// Textures bound as materials are owned by assets.Resources, not unloaded here.
func (m *ModelSet) Unload() {
	if m.customWalls {
		unloadCustomModel(&m.Walls)
	} else if m.Walls.MeshCount > 0 {
		rl.UnloadModel(m.Walls)
	}
	if m.Floor.MeshCount > 0 {
		rl.UnloadModel(m.Floor)
	}
	if m.Ceiling.MeshCount > 0 {
		rl.UnloadModel(m.Ceiling)
	}
	if m.customGlobes {
		unloadCustomModel(&m.Globes)
	} else if m.Globes.MeshCount > 0 {
		rl.UnloadModel(m.Globes)
	}
	m.retain = nil
	*m = ModelSet{}
}

// unloadCustomModel detaches Go-backed CPU arrays so raylib's UnloadModel
// RL_FREE does not free Go memory, then unloads GPU resources (VAO/VBO).
func unloadCustomModel(model *rl.Model) {
	if model == nil || model.MeshCount <= 0 {
		return
	}
	meshes := model.GetMeshes()
	for i := range meshes {
		meshes[i].Vertices = nil
		meshes[i].Texcoords = nil
		meshes[i].Texcoords2 = nil
		meshes[i].Normals = nil
		meshes[i].Tangents = nil
		meshes[i].Colors = nil
		meshes[i].Indices = nil
		meshes[i].BoneWeights = nil
		meshes[i].BoneIndices = nil
		meshes[i].AnimVertices = nil
		meshes[i].AnimNormals = nil
	}
	rl.UnloadModel(*model)
	*model = rl.Model{}
}

// BuildMazeModels builds Walls, Floor, Ceiling, and Globes once for the grid.
// Rebuild only when the maze changes (e.g. seed after exit cycle)—never per frame.
//
// cellSize and wallThickness come from config (defaults 2 and 0.25).
// Each undirected wall edge is emitted once into Walls or Globes.
func BuildMazeModels(g *maze.Grid, globes []world.GlobeFace, res assets.Resources, cellSize, wallThickness float32) ModelSet {
	if cellSize <= 0 {
		cellSize = 2
	}
	if wallThickness <= 0 {
		wallThickness = 0.25
	}

	globeSet := make(map[edgeKey]struct{}, len(globes))
	for _, gf := range globes {
		globeSet[canonicalEdge(gf.CellX, gf.CellY, gf.Dir)] = struct{}{}
	}

	var wallB, globeB meshBuilder
	wallH := cellSize // full wall height in world units

	// Emit undirected edges once: North + West per cell, plus far South/East boundary.
	for y := 0; y < g.Height; y++ {
		for x := 0; x < g.Width; x++ {
			if g.HasWall(x, y, maze.North) {
				emitWall(&wallB, &globeB, globeSet, x, y, maze.North, cellSize, wallThickness, wallH)
			}
			if g.HasWall(x, y, maze.West) {
				emitWall(&wallB, &globeB, globeSet, x, y, maze.West, cellSize, wallThickness, wallH)
			}
		}
	}
	// Eastern boundary
	for y := 0; y < g.Height; y++ {
		x := g.Width - 1
		if g.HasWall(x, y, maze.East) {
			emitWall(&wallB, &globeB, globeSet, x, y, maze.East, cellSize, wallThickness, wallH)
		}
	}
	// Southern boundary
	for x := 0; x < g.Width; x++ {
		y := g.Height - 1
		if g.HasWall(x, y, maze.South) {
			emitWall(&wallB, &globeB, globeSet, x, y, maze.South, cellSize, wallThickness, wallH)
		}
	}

	ms := ModelSet{
		CellSize: cellSize,
		MazeSeed: g.Seed,
	}

	ms.Walls, ms.customWalls = ms.buildTextured(&wallB, res.Wall)
	if globeB.quads > 0 {
		ms.Globes, ms.customGlobes = ms.buildTextured(&globeB, res.WallGlobe)
	}

	// Floor / ceiling: GenMeshPlane centered at origin; we place at maze center.
	// Plane lies in XZ with +Y normal. Size covers all cells.
	fw := float32(g.Width) * cellSize
	fd := float32(g.Height) * cellSize
	// One quad per cell so tileable textures repeat once per cell.
	floorMesh := rl.GenMeshPlane(fw, fd, g.Width, g.Height)
	ceilMesh := rl.GenMeshPlane(fw, fd, g.Width, g.Height)

	// GenMeshPlane is centered at origin; maze cell centers span
	// [0..(W-1)*cs] × [0..(H-1)*cs], so floor center is at mid of that AABB.
	cx := cellSize * float32(g.Width-1) / 2
	cz := cellSize * float32(g.Height-1) / 2
	// Plane spans width fw around center 0 → covers [-fw/2, fw/2].
	// We want cover [-cs/2, (W-1)*cs+cs/2] = [-cs/2, W*cs-cs/2], center (W-1)*cs/2.
	// GenMeshPlane width = W*cs matches. Position at (cx, 0, cz).

	ms.Floor = modelFromGenMesh(floorMesh, res.Floor)
	// Offset floor/ceiling via model transform so Draw at origin works.
	ms.Floor.Transform = rl.MatrixMultiply(
		rl.MatrixTranslate(cx, 0, cz),
		ms.Floor.Transform,
	)

	ms.Ceiling = modelFromGenMesh(ceilMesh, res.Ceiling)
	// Ceiling at y = wallH; flip so texture faces downward into the corridor.
	// GenMeshPlane normals point +Y; for a ceiling seen from below we rotate 180° about X
	// so the textured face points down, then translate to y=wallH.
	ms.Ceiling.Transform = rl.MatrixMultiply(
		rl.MatrixTranslate(cx, wallH, cz),
		rl.MatrixMultiply(rl.MatrixRotateX(rl.Pi), ms.Ceiling.Transform),
	)

	return ms
}

// emitWall appends one wall box for edge (x,y,dir) into Walls or Globes.
func emitWall(walls, globes *meshBuilder, globeSet map[edgeKey]struct{}, x, y int, d maze.Dir, cellSize, thick, wallH float32) {
	key := canonicalEdge(x, y, d)
	dst := walls
	if _, ok := globeSet[key]; ok {
		dst = globes
	}

	// Cell center in XZ; wall sits on the given edge.
	ccx := float32(x) * cellSize
	ccz := float32(y) * cellSize
	half := cellSize * 0.5
	// Extend length by thickness so corner posts fill (avoids gaps).
	length := cellSize + thick

	var cx, cz, sx, sz float32
	switch d {
	case maze.North:
		cx, cz = ccx, ccz-half
		sx, sz = length, thick
	case maze.South:
		cx, cz = ccx, ccz+half
		sx, sz = length, thick
	case maze.West:
		cx, cz = ccx-half, ccz
		sx, sz = thick, length
	case maze.East:
		cx, cz = ccx+half, ccz
		sx, sz = thick, length
	}
	// Box: bottom at y=0, top at y=wallH (Y-scale about floor works).
	dst.addBox(cx, wallH*0.5, cz, sx, wallH, sz, cellSize)
}

// --- edge canonicalization for globe partition ---

type edgeKey struct {
	x, y int
	dir  maze.Dir // North or West only for internal; East/South only on boundary
}

// canonicalEdge maps any directed cell edge to a unique undirected key.
// Uses the lexicographically smaller endpoint (by y, then x) and the dir
// leaving that endpoint so the same wall is one map key from either side.
func canonicalEdge(x, y int, d maze.Dir) edgeKey {
	dx, dy := d.Delta()
	nx, ny := x+dx, y+dy
	if ny < y || (ny == y && nx < x) {
		return edgeKey{x: nx, y: ny, dir: d.Opposite()}
	}
	return edgeKey{x: x, y: y, dir: d}
}

// --- mesh builder (custom combined mesh, bottoms at y=0) ---

type meshBuilder struct {
	vertices  []float32
	texcoords []float32
	normals   []float32
	quads     int
}

// addBox appends a textured axis-aligned box centered at (cx,cy,cz) with full size (sx,sy,sz).
// UVs tile approximately once per cellSize world unit on each face.
func (b *meshBuilder) addBox(cx, cy, cz, sx, sy, sz, cellSize float32) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	// 8 corners
	//    4 ---- 5
	//   /|     /|
	//  7 ---- 6 |
	//  | 0 ---| 1
	//  |/     |/
	//  3 ---- 2
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// UV scales
	ux, uy, uz := sx/cellSize, sy/cellSize, sz/cellSize

	// +Z face (south in maze coords when +Z is south)
	b.addQuad(
		x0, y0, z1, x1, y0, z1, x1, y1, z1, x0, y1, z1,
		0, 0, 1, ux, uy,
	)
	// -Z face
	b.addQuad(
		x1, y0, z0, x0, y0, z0, x0, y1, z0, x1, y1, z0,
		0, 0, -1, ux, uy,
	)
	// +X face
	b.addQuad(
		x1, y0, z1, x1, y0, z0, x1, y1, z0, x1, y1, z1,
		1, 0, 0, uz, uy,
	)
	// -X face
	b.addQuad(
		x0, y0, z0, x0, y0, z1, x0, y1, z1, x0, y1, z0,
		-1, 0, 0, uz, uy,
	)
	// +Y face (top)
	b.addQuad(
		x0, y1, z1, x1, y1, z1, x1, y1, z0, x0, y1, z0,
		0, 1, 0, ux, uz,
	)
	// -Y face (bottom)
	b.addQuad(
		x0, y0, z0, x1, y0, z0, x1, y0, z1, x0, y0, z1,
		0, -1, 0, ux, uz,
	)
}

// addQuad appends two triangles (6 verts) for corners p0→p1→p2→p3 (CCW when looking along normal).
// UV: p0=(0,0), p1=(uScale,0), p2=(uScale,vScale), p3=(0,vScale).
func (b *meshBuilder) addQuad(
	x0, y0, z0, x1, y1, z1, x2, y2, z2, x3, y3, z3 float32,
	nx, ny, nz, uScale, vScale float32,
) {
	// tri 0,1,2 and 0,2,3
	b.vert(x0, y0, z0, 0, 0, nx, ny, nz)
	b.vert(x1, y1, z1, uScale, 0, nx, ny, nz)
	b.vert(x2, y2, z2, uScale, vScale, nx, ny, nz)

	b.vert(x0, y0, z0, 0, 0, nx, ny, nz)
	b.vert(x2, y2, z2, uScale, vScale, nx, ny, nz)
	b.vert(x3, y3, z3, 0, vScale, nx, ny, nz)
	b.quads++
}

func (b *meshBuilder) vert(x, y, z, u, v, nx, ny, nz float32) {
	b.vertices = append(b.vertices, x, y, z)
	b.texcoords = append(b.texcoords, u, v)
	b.normals = append(b.normals, nx, ny, nz)
}

// buildTextured returns a model and whether it uses Go-backed custom mesh data.
func (ms *ModelSet) buildTextured(b *meshBuilder, tex rl.Texture2D) (rl.Model, bool) {
	if b.quads == 0 {
		return rl.Model{}, false
	}
	return ms.modelFromCustomMesh(b, tex), true
}

func (ms *ModelSet) modelFromCustomMesh(b *meshBuilder, tex rl.Texture2D) rl.Model {
	// Copy into stable slices retained on ModelSet for the model lifetime.
	verts := append([]float32(nil), b.vertices...)
	uvs := append([]float32(nil), b.texcoords...)
	norms := append([]float32(nil), b.normals...)
	ms.retain = append(ms.retain, meshRetain{vertices: verts, texcoords: uvs, normals: norms})

	nVerts := int32(len(verts) / 3)
	mesh := rl.Mesh{
		VertexCount:   nVerts,
		TriangleCount: nVerts / 3,
		Vertices:      &verts[0],
		Texcoords:     &uvs[0],
		Normals:       &norms[0],
	}
	rl.UploadMesh(&mesh, false)
	model := rl.LoadModelFromMesh(mesh)
	setDiffuse(&model, tex)
	return model
}

func modelFromGenMesh(mesh rl.Mesh, tex rl.Texture2D) rl.Model {
	// GenMesh* already UploadMesh'd.
	model := rl.LoadModelFromMesh(mesh)
	setDiffuse(&model, tex)
	return model
}

func setDiffuse(model *rl.Model, tex rl.Texture2D) {
	if model.MaterialCount <= 0 {
		return
	}
	mats := model.GetMaterials()
	rl.SetMaterialTexture(&mats[0], rl.MapDiffuse, tex)
}
