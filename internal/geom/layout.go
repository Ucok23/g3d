// Package geom implements geometry generation algorithms for g3d.
//
// This package operates on raw []float32 and []uint32 slices to avoid
// circular dependencies with the g3d root package. Vertex data is
// interleaved in standard layout:
// position(vec3) + normal(vec3) + uv(vec2) + tangent(vec4) + color(vec4).
package geom

// StandardVertexStride is the byte size of one interleaved vertex.
// Layout: position(12) + normal(12) + uv(8) + tangent(16) + color(16) = 64 bytes.
const StandardVertexStride = 64

// FloatsPerVertex is the number of float32 values per vertex.
// position(3) + normal(3) + uv(2) + tangent(4) + color(4) = 16 floats.
const FloatsPerVertex = 16

// Vertex attribute offsets in float32 units within a single vertex.
const (
	// OffsetPosition is the float32 offset of the position attribute (X, Y, Z).
	OffsetPosition = 0
	// OffsetNormal is the float32 offset of the normal attribute (X, Y, Z).
	OffsetNormal = 3
	// OffsetUV is the float32 offset of the UV attribute (U, V).
	OffsetUV = 6
	// OffsetTangent is the float32 offset of the tangent attribute (X, Y, Z, W).
	// W is the bitangent handedness (glTF / MikkTSpace convention: +1 or -1).
	OffsetTangent = 8
	// OffsetColor is the float32 offset of the vertex color attribute (R, G, B, A).
	// Default is opaque white (1,1,1,1); glTF COLOR_0 modulates material base color.
	OffsetColor = 12
)

// appendVertex appends a single interleaved vertex. Tangent is left zero; color is
// opaque white. Call GenerateTangents (or supply glTF TANGENT) before upload when
// normal maps are used.
func appendVertex(verts []float32, px, py, pz, nx, ny, nz, u, v float32) []float32 {
	return append(verts, px, py, pz, nx, ny, nz, u, v, 0, 0, 0, 0, 1, 1, 1, 1)
}

// appendVertexTangent appends a vertex that already has a tangent (xyz), handedness (w),
// and opaque white vertex color.
func appendVertexTangent(verts []float32, px, py, pz, nx, ny, nz, u, v, tx, ty, tz, tw float32) []float32 {
	return append(verts, px, py, pz, nx, ny, nz, u, v, tx, ty, tz, tw, 1, 1, 1, 1)
}

// appendVertexFull appends a vertex with tangent and vertex color.
func appendVertexFull(verts []float32, px, py, pz, nx, ny, nz, u, v, tx, ty, tz, tw, cr, cg, cb, ca float32) []float32 {
	return append(verts, px, py, pz, nx, ny, nz, u, v, tx, ty, tz, tw, cr, cg, cb, ca)
}
