package geom

import "math"

// GenerateTangents fills the tangent slot of interleaved vertices using a Lengyel-style
// accumulation from triangle edges and UVs, then orthonormalizes against the normal.
// Handedness is stored in tangent.w (±1), matching glTF / MikkTSpace.
//
// Vertices with a non-zero tangent length are left unchanged (e.g. authored glTF TANGENT).
// Degenerate UVs fall back to an arbitrary tangent orthogonal to the normal.
func GenerateTangents(verts []float32, indices []uint32) {
	n := len(verts) / FloatsPerVertex
	if n == 0 {
		return
	}
	// Skip rewrite when every vertex already carries a tangent (authored asset).
	allSet := true
	for i := 0; i < n; i++ {
		base := i*FloatsPerVertex + OffsetTangent
		if verts[base]*verts[base]+verts[base+1]*verts[base+1]+verts[base+2]*verts[base+2] < 1e-12 {
			allSet = false
			break
		}
	}
	if allSet {
		return
	}

	tan1 := make([][3]float32, n)
	tan2 := make([][3]float32, n)

	tris := indices
	if len(tris) == 0 {
		tris = make([]uint32, n)
		for i := range tris {
			tris[i] = uint32(i)
		}
	}
	for t := 0; t+2 < len(tris); t += 3 {
		i0, i1, i2 := int(tris[t]), int(tris[t+1]), int(tris[t+2])
		if i0 >= n || i1 >= n || i2 >= n {
			continue
		}
		b0 := i0 * FloatsPerVertex
		b1 := i1 * FloatsPerVertex
		b2 := i2 * FloatsPerVertex

		x1 := verts[b1+OffsetPosition] - verts[b0+OffsetPosition]
		x2 := verts[b2+OffsetPosition] - verts[b0+OffsetPosition]
		y1 := verts[b1+OffsetPosition+1] - verts[b0+OffsetPosition+1]
		y2 := verts[b2+OffsetPosition+1] - verts[b0+OffsetPosition+1]
		z1 := verts[b1+OffsetPosition+2] - verts[b0+OffsetPosition+2]
		z2 := verts[b2+OffsetPosition+2] - verts[b0+OffsetPosition+2]

		s1 := verts[b1+OffsetUV] - verts[b0+OffsetUV]
		s2 := verts[b2+OffsetUV] - verts[b0+OffsetUV]
		t1 := verts[b1+OffsetUV+1] - verts[b0+OffsetUV+1]
		t2 := verts[b2+OffsetUV+1] - verts[b0+OffsetUV+1]

		det := s1*t2 - s2*t1
		var tx, ty, tz, bx, by, bz float32
		if abs32(det) > 1e-12 {
			r := 1 / det
			tx = (t2*x1 - t1*x2) * r
			ty = (t2*y1 - t1*y2) * r
			tz = (t2*z1 - t1*z2) * r
			bx = (s1*x2 - s2*x1) * r
			by = (s1*y2 - s2*y1) * r
			bz = (s1*z2 - s2*z1) * r
		} else {
			continue
		}
		for _, i := range []int{i0, i1, i2} {
			tan1[i][0] += tx
			tan1[i][1] += ty
			tan1[i][2] += tz
			tan2[i][0] += bx
			tan2[i][1] += by
			tan2[i][2] += bz
		}
	}

	for i := 0; i < n; i++ {
		base := i * FloatsPerVertex
		tb := base + OffsetTangent
		if verts[tb]*verts[tb]+verts[tb+1]*verts[tb+1]+verts[tb+2]*verts[tb+2] >= 1e-12 {
			continue
		}
		nx, ny, nz := verts[base+OffsetNormal], verts[base+OffsetNormal+1], verts[base+OffsetNormal+2]
		tx, ty, tz := tan1[i][0], tan1[i][1], tan1[i][2]
		// Gram-Schmidt against N.
		ndott := nx*tx + ny*ty + nz*tz
		tx -= nx * ndott
		ty -= ny * ndott
		tz -= nz * ndott
		lenT := float32(math.Sqrt(float64(tx*tx + ty*ty + tz*tz)))
		if lenT < 1e-8 {
			tx, ty, tz = orthoTangent(nx, ny, nz)
			lenT = 1
		}
		inv := 1 / lenT
		tx, ty, tz = tx*inv, ty*inv, tz*inv
		// Handedness for OpenGL/glTF normal maps with top-left UV origin (v grows
		// downward in image space): +G should follow image-up (−v), so the shaded
		// bitangent is opposite the UV +v basis accumulated in tan2. Authored glTF
		// TANGENT attributes keep their own w and skip this path.
		cx := ny*tz - nz*ty
		cy := nz*tx - nx*tz
		cz := nx*ty - ny*tx
		w := float32(-1)
		if cx*tan2[i][0]+cy*tan2[i][1]+cz*tan2[i][2] < 0 {
			w = 1
		}
		verts[tb], verts[tb+1], verts[tb+2], verts[tb+3] = tx, ty, tz, w
	}
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// orthoTangent returns any unit vector orthogonal to N.
func orthoTangent(nx, ny, nz float32) (float32, float32, float32) {
	var ax, ay, az float32 = 1, 0, 0
	if abs32(nx) > 0.9 {
		ax, ay, az = 0, 1, 0
	}
	tx := ay*nz - az*ny
	ty := az*nx - ax*nz
	tz := ax*ny - ay*nx
	l := float32(math.Sqrt(float64(tx*tx + ty*ty + tz*tz)))
	if l < 1e-8 {
		return 1, 0, 0
	}
	return tx / l, ty / l, tz / l
}
