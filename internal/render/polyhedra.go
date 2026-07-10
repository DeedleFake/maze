//go:build raylib

package render

import (
	"math"
	"sort"

	"maze/internal/world"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Rock polyhedron type indices — keep in sync with world.Rock*.
const (
	RockTetra    = world.RockTetra
	RockOcta     = world.RockOcta
	RockIcosa    = world.RockIcosa
	RockDodeca   = world.RockDodeca
	NumRockTypes = world.NumRockTypes
)

// PolyhedraSet holds process-lifetime rock meshes (built once, not per maze).
// Face colors are successive gray shades (vertex colors).
type PolyhedraSet struct {
	Models [NumRockTypes]rl.Model

	// retain keeps custom-mesh CPU arrays alive until Unload.
	retain []polyRetain
}

type polyRetain struct {
	vertices []float32
	normals  []float32
	colors   []uint8
}

// LoadPolyhedra builds tetra / octa / icosa / dodeca rock models.
// Call once after the GL context exists; Unload before CloseWindow.
func LoadPolyhedra() PolyhedraSet {
	var ps PolyhedraSet
	builders := [NumRockTypes]func() polyMesh{
		buildTetrahedron,
		buildOctahedron,
		buildIcosahedron,
		buildDodecahedron,
	}
	for i, build := range builders {
		m := build()
		ps.Models[i] = ps.modelFromPoly(m)
	}
	return ps
}

// Unload releases GPU models. Safe on a zero PolyhedraSet.
func (ps *PolyhedraSet) Unload() {
	for i := range ps.Models {
		unloadPolyModel(&ps.Models[i])
	}
	ps.retain = nil
	*ps = PolyhedraSet{}
}

func unloadPolyModel(model *rl.Model) {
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

// rockSpinDegPerSec is continuous in-place rotation for rocks.
const rockSpinDegPerSec = 45.0

// DrawRocks draws alive PropRock polyhedra in the opaque pass (design draw order).
// Call inside BeginMode3D after walls/floor/ceiling/globes.
func DrawRocks(w *world.World, poly PolyhedraSet) {
	cellSize := w.CellSize()
	if cellSize <= 0 {
		cellSize = 2
	}
	// Rock sits mid-corridor, slightly smaller than a full cell.
	scale := cellSize * 0.28
	y := cellSize * 0.35
	angle := float32(rl.GetTime() * rockSpinDegPerSec)
	axis := rl.NewVector3(0.3, 1, 0.2)
	s := rl.NewVector3(scale, scale, scale)

	for _, p := range w.Props() {
		if !p.Alive || p.Kind != world.PropRock {
			continue
		}
		rt := p.RockType
		if rt < 0 || rt >= NumRockTypes {
			rt = RockTetra
		}
		m := poly.Models[rt]
		if m.MeshCount <= 0 {
			continue
		}
		pos := rl.NewVector3(float32(p.CellX)*cellSize, y, float32(p.CellY)*cellSize)
		// White tint: face shading comes from per-vertex gray colors.
		rl.DrawModelEx(m, pos, axis, angle, s, rl.White)
	}
}

// --- mesh construction (unit radius, origin-centered) ---

type polyMesh struct {
	vertices []float32
	normals  []float32
	colors   []uint8
	tris     int
}

type vec3 struct{ x, y, z float32 }

func (ps *PolyhedraSet) modelFromPoly(m polyMesh) rl.Model {
	verts := append([]float32(nil), m.vertices...)
	norms := append([]float32(nil), m.normals...)
	cols := append([]uint8(nil), m.colors...)
	ps.retain = append(ps.retain, polyRetain{vertices: verts, normals: norms, colors: cols})

	nVerts := int32(len(verts) / 3)
	mesh := rl.Mesh{
		VertexCount:   nVerts,
		TriangleCount: int32(m.tris),
		Vertices:      &verts[0],
		Normals:       &norms[0],
		Colors:        &cols[0],
	}
	rl.UploadMesh(&mesh, false)
	return rl.LoadModelFromMesh(mesh)
}

// grayFace returns a successive gray shade for face index i (design: gray shades).
func grayFace(i int) (r, g, b, a uint8) {
	base := 90 + (i*37)%120
	return uint8(base), uint8(base), uint8(base), 255
}

func (m *polyMesh) addTri(a, b, c vec3, face int) {
	ux, uy, uz := b.x-a.x, b.y-a.y, b.z-a.z
	vx, vy, vz := c.x-a.x, c.y-a.y, c.z-a.z
	nx := uy*vz - uz*vy
	ny := uz*vx - ux*vz
	nz := ux*vy - uy*vx
	inv := float32(1)
	if len2 := nx*nx + ny*ny + nz*nz; len2 > 1e-12 {
		inv = 1 / float32(math.Sqrt(float64(len2)))
	}
	nx, ny, nz = nx*inv, ny*inv, nz*inv
	// Flip if normal points toward origin (want outward).
	if nx*a.x+ny*a.y+nz*a.z < 0 {
		nx, ny, nz = -nx, -ny, -nz
		b, c = c, b
	}
	r, g, bl, al := grayFace(face)
	m.vert(a, nx, ny, nz, r, g, bl, al)
	m.vert(b, nx, ny, nz, r, g, bl, al)
	m.vert(c, nx, ny, nz, r, g, bl, al)
	m.tris++
}

func (m *polyMesh) vert(p vec3, nx, ny, nz float32, r, g, b, a uint8) {
	m.vertices = append(m.vertices, p.x, p.y, p.z)
	m.normals = append(m.normals, nx, ny, nz)
	m.colors = append(m.colors, r, g, b, a)
}

func normalize(v vec3) vec3 {
	l := float32(math.Sqrt(float64(v.x*v.x + v.y*v.y + v.z*v.z)))
	if l < 1e-8 {
		return v
	}
	return vec3{v.x / l, v.y / l, v.z / l}
}

func buildTetrahedron() polyMesh {
	v := [4]vec3{
		normalize(vec3{1, 1, 1}),
		normalize(vec3{1, -1, -1}),
		normalize(vec3{-1, 1, -1}),
		normalize(vec3{-1, -1, 1}),
	}
	faces := [4][3]int{
		{0, 2, 1},
		{0, 1, 3},
		{0, 3, 2},
		{1, 2, 3},
	}
	var m polyMesh
	for fi, f := range faces {
		m.addTri(v[f[0]], v[f[1]], v[f[2]], fi)
	}
	return m
}

func buildOctahedron() polyMesh {
	v := [6]vec3{
		{1, 0, 0}, {-1, 0, 0},
		{0, 1, 0}, {0, -1, 0},
		{0, 0, 1}, {0, 0, -1},
	}
	faces := [8][3]int{
		{0, 2, 4}, {0, 4, 3}, {0, 3, 5}, {0, 5, 2},
		{1, 4, 2}, {1, 3, 4}, {1, 5, 3}, {1, 2, 5},
	}
	var m polyMesh
	for fi, f := range faces {
		m.addTri(v[f[0]], v[f[1]], v[f[2]], fi)
	}
	return m
}

func icosaVertsAndFaces() (verts []vec3, faces [][3]int) {
	φ := float32((1 + math.Sqrt(5)) / 2)
	raw := []vec3{
		{-1, φ, 0}, {1, φ, 0}, {-1, -φ, 0}, {1, -φ, 0},
		{0, -1, φ}, {0, 1, φ}, {0, -1, -φ}, {0, 1, -φ},
		{φ, 0, -1}, {φ, 0, 1}, {-φ, 0, -1}, {-φ, 0, 1},
	}
	verts = make([]vec3, len(raw))
	for i, v := range raw {
		verts[i] = normalize(v)
	}
	faces = [][3]int{
		{0, 11, 5}, {0, 5, 1}, {0, 1, 7}, {0, 7, 10}, {0, 10, 11},
		{1, 5, 9}, {5, 11, 4}, {11, 10, 2}, {10, 7, 6}, {7, 1, 8},
		{3, 9, 4}, {3, 4, 2}, {3, 2, 6}, {3, 6, 8}, {3, 8, 9},
		{4, 9, 5}, {2, 4, 11}, {6, 2, 10}, {8, 6, 7}, {9, 8, 1},
	}
	return verts, faces
}

func buildIcosahedron() polyMesh {
	v, faces := icosaVertsAndFaces()
	var m polyMesh
	for fi, f := range faces {
		m.addTri(v[f[0]], v[f[1]], v[f[2]], fi)
	}
	return m
}

// buildDodecahedron builds a regular dodecahedron as the dual of the icosahedron:
// dual verts = normalized face centroids; each icosa vertex yields one pentagon face.
func buildDodecahedron() polyMesh {
	iv, ifaces := icosaVertsAndFaces()
	// Dual vertices: one per icosa face.
	dv := make([]vec3, len(ifaces))
	for i, f := range ifaces {
		c := vec3{
			iv[f[0]].x + iv[f[1]].x + iv[f[2]].x,
			iv[f[0]].y + iv[f[1]].y + iv[f[2]].y,
			iv[f[0]].z + iv[f[1]].z + iv[f[2]].z,
		}
		dv[i] = normalize(c)
	}

	// Faces incident on each icosa vertex (pentagon in dual).
	inc := make([][]int, len(iv))
	for fi, f := range ifaces {
		for _, vi := range f {
			inc[vi] = append(inc[vi], fi)
		}
	}

	var m polyMesh
	faceIdx := 0
	for vi := range iv {
		ring := orderPentagon(dv, inc[vi], iv[vi])
		if len(ring) < 3 {
			continue
		}
		// Fan-triangulate the ordered ring.
		for k := 1; k+1 < len(ring); k++ {
			m.addTri(dv[ring[0]], dv[ring[k]], dv[ring[k+1]], faceIdx)
		}
		faceIdx++
	}
	return m
}

// orderPentagon orders dual face indices around the primal vertex so the
// polygon is convex and CCW when viewed from outside along outward = primal vtx.
func orderPentagon(dv []vec3, faceIDs []int, outward vec3) []int {
	if len(faceIDs) == 0 {
		return nil
	}
	// Orthonormal basis with n = outward.
	n := normalize(outward)
	// Pick a stable tangent not parallel to n.
	a := vec3{1, 0, 0}
	if math.Abs(float64(n.x)) > 0.9 {
		a = vec3{0, 1, 0}
	}
	// t = normalize(a × n), b = n × t
	tx := a.y*n.z - a.z*n.y
	ty := a.z*n.x - a.x*n.z
	tz := a.x*n.y - a.y*n.x
	t := normalize(vec3{tx, ty, tz})
	bx := n.y*t.z - n.z*t.y
	by := n.z*t.x - n.x*t.z
	bz := n.x*t.y - n.y*t.x

	type angID struct {
		ang float64
		id  int
	}
	pts := make([]angID, 0, len(faceIDs))
	for _, id := range faceIDs {
		p := dv[id]
		// Project into tangent plane.
		u := float64(p.x*t.x + p.y*t.y + p.z*t.z)
		v := float64(p.x*bx + p.y*by + p.z*bz)
		pts = append(pts, angID{math.Atan2(v, u), id})
	}
	sort.Slice(pts, func(i, j int) bool { return pts[i].ang < pts[j].ang })
	out := make([]int, len(pts))
	for i, p := range pts {
		out[i] = p.id
	}
	return out
}
