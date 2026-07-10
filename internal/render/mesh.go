//go:build raylib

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
}

// meshRetain holds Go-backed vertex arrays for a custom Mesh.
type meshRetain struct {
	vertices  []float32
	texcoords []float32
	normals   []float32
}

// Unload releases GPU models. Safe on a zero ModelSet.
// Textures bound as materials are owned by assets.Resources, not unloaded here.
// All models here use Go-backed custom meshes; detach before C UnloadModel.
func (m *ModelSet) Unload() {
	unloadCustomModel(&m.Walls)
	unloadCustomModel(&m.Floor)
	unloadCustomModel(&m.Ceiling)
	unloadCustomModel(&m.Globes)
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

	globeEdges := make([]WallEdge, len(globes))
	for i, gf := range globes {
		globeEdges[i] = WallEdge{X: gf.CellX, Y: gf.CellY, Dir: gf.Dir}
	}
	edges := UndirectedWallEdges(g)
	brick, globeOnly := PartitionWallsGlobes(edges, globeEdges)

	wallH := cellSize // full wall height in world units
	var wallB, globeB meshBuilder
	for _, e := range brick {
		appendWallBox(&wallB, e, cellSize, wallThickness, wallH)
	}
	for _, e := range globeOnly {
		appendWallBox(&globeB, e, cellSize, wallThickness, wallH)
	}

	ms := ModelSet{
		CellSize: cellSize,
		MazeSeed: g.Seed,
	}
	if wallB.quads > 0 {
		ms.Walls = ms.modelFromCustomMesh(&wallB, res.Wall)
	}
	if globeB.quads > 0 {
		ms.Globes = ms.modelFromCustomMesh(&globeB, res.WallGlobe)
	}

	// Floor / ceiling: custom planes in world space with UVs that tile once
	// per cell (u ∈ [0,W], v ∈ [0,H]). Wrap REPEAT on the textures then shows
	// one wood/tile repeat per cell — GenMeshPlane only spans UV 0..1 overall.
	half := cellSize * 0.5
	x0 := -half
	z0 := -half
	x1 := float32(g.Width)*cellSize - half
	z1 := float32(g.Height)*cellSize - half
	uTiles := float32(g.Width)
	vTiles := float32(g.Height)

	var floorB, ceilB meshBuilder
	// Floor: +Y normal, slight y bias below wall bottoms to avoid depth fighting
	// if a driver still rasterizes coplanar fragments (wall bottoms are omitted).
	const floorY = float32(-0.001)
	floorB.addHPlane(x0, z0, x1, z1, floorY, +1, uTiles, vTiles)
	// Ceiling: −Y normal (faces corridor), y=wallH.
	ceilB.addHPlane(x0, z0, x1, z1, wallH, -1, uTiles, vTiles)
	ms.Floor = ms.modelFromCustomMesh(&floorB, res.Floor)
	ms.Ceiling = ms.modelFromCustomMesh(&ceilB, res.Ceiling)

	return ms
}

// appendWallBox emits one wall box for edge e into b.
func appendWallBox(b *meshBuilder, e WallEdge, cellSize, thick, wallH float32) {
	ccx := float32(e.X) * cellSize
	ccz := float32(e.Y) * cellSize
	half := cellSize * 0.5
	// Extend length by thickness so corner posts fill (avoids gaps).
	length := cellSize + thick

	var cx, cz, sx, sz float32
	switch e.Dir {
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
	b.addBox(cx, wallH*0.5, cz, sx, wallH, sz, cellSize)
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
// Bottom (−Y) faces are omitted to avoid z-fighting with the floor plane.
func (b *meshBuilder) addBox(cx, cy, cz, sx, sy, sz, cellSize float32) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	ux, uy, uz := sx/cellSize, sy/cellSize, sz/cellSize

	// +Z face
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
	// +Y face (top) — no −Y bottom (coplanar with floor)
	b.addQuad(
		x0, y1, z1, x1, y1, z1, x1, y1, z0, x0, y1, z0,
		0, 1, 0, ux, uz,
	)
}

// addHPlane adds one horizontal quad covering [x0,x1]×[z0,z1] at y.
// normalY > 0 → +Y (floor); normalY < 0 → −Y (ceiling facing down).
// UVs span (0,0)→(uTiles,vTiles) so wrap-REPEAT textures tile once per unit UV.
func (b *meshBuilder) addHPlane(x0, z0, x1, z1, y, normalY, uTiles, vTiles float32) {
	if normalY >= 0 {
		// CCW when viewed from above (normal +Y toward camera).
		b.addQuad(
			x0, y, z0, x1, y, z0, x1, y, z1, x0, y, z1,
			0, 1, 0, uTiles, vTiles,
		)
		return
	}
	// CCW when viewed from below (normal −Y toward camera in corridor).
	b.addQuad(
		x0, y, z0, x0, y, z1, x1, y, z1, x1, y, z0,
		0, -1, 0, uTiles, vTiles,
	)
}

// addQuad appends two triangles (6 verts) for corners p0→p1→p2→p3 (CCW when looking along normal).
// UV: p0=(0,0), p1=(uScale,0), p2=(uScale,vScale), p3=(0,vScale).
func (b *meshBuilder) addQuad(
	x0, y0, z0, x1, y1, z1, x2, y2, z2, x3, y3, z3 float32,
	nx, ny, nz, uScale, vScale float32,
) {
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

func setDiffuse(model *rl.Model, tex rl.Texture2D) {
	if model.MaterialCount <= 0 {
		return
	}
	mats := model.GetMaterials()
	rl.SetMaterialTexture(&mats[0], rl.MapDiffuse, tex)
}
