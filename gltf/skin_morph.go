package gltf

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"

	"github.com/gogpu/g3d"
	"github.com/gogpu/g3d/internal/geom"
)

// pendingSkin holds a mesh that needs bind-pose skinning after the node tree exists.
type pendingSkin struct {
	geom    *g3d.BufferGeometry
	meshNode *g3d.Node
	skinIdx int
	joints  *elems
	weights *elems
}

// morphTarget is one morph target's attribute accessors (sparse map).
type morphTarget map[string]int

func parseMorphTargets(raw json.RawMessage) ([]morphTarget, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var targets []morphTarget
	if err := json.Unmarshal(raw, &targets); err != nil {
		return nil, fmt.Errorf("morph targets: %w", err)
	}
	return targets, nil
}

// applyMorphDeltas adds weighted target deltas onto base POSITION/NORMAL/TANGENT accessors
// by rewriting a.pos/a.norm/a.tangent into dense float buffers. COLOR and other attrs are untouched.
func (l *loader) applyMorphDeltas(a *attrs, p *primitive, weights []float64) error {
	targets, err := parseMorphTargets(p.Targets)
	if err != nil {
		l.warnf("morph targets are ignored: %v", err)
		return nil
	}
	if len(targets) == 0 {
		return nil
	}
	// Default weights are zero; mesh.weights may shorten/lengthen relative to targets.
	w := make([]float64, len(targets))
	copy(w, weights)
	any := false
	for _, v := range w {
		if v != 0 {
			any = true
			break
		}
	}
	if !any {
		// Still "supported": rest pose is the base mesh. No warning.
		return nil
	}

	n := a.pos.count
	pos := densifyVec3(a.pos, n)
	var norm []float32
	if a.norm != nil {
		norm = densifyVec3(a.norm, n)
	}
	var tan []float32
	if a.tangent != nil {
		tan = densifyVec4(a.tangent, n)
	}

	for ti, t := range targets {
		wt := w[ti]
		if wt == 0 {
			continue
		}
		if idx, ok := t["POSITION"]; ok {
			delta, err := l.accessor(idx)
			if err != nil {
				return fmt.Errorf("morph POSITION: %w", err)
			}
			if delta.ncomp != 3 || delta.count != n {
				return fmt.Errorf("morph POSITION must be VEC3 with %d elements", n)
			}
			for i := 0; i < n; i++ {
				pos[i*3+0] += float32(wt) * delta.float(i, 0)
				pos[i*3+1] += float32(wt) * delta.float(i, 1)
				pos[i*3+2] += float32(wt) * delta.float(i, 2)
			}
		}
		if idx, ok := t["NORMAL"]; ok && norm != nil {
			delta, err := l.accessor(idx)
			if err != nil {
				return fmt.Errorf("morph NORMAL: %w", err)
			}
			if delta.ncomp != 3 || delta.count != n {
				return fmt.Errorf("morph NORMAL must be VEC3 with %d elements", n)
			}
			for i := 0; i < n; i++ {
				norm[i*3+0] += float32(wt) * delta.float(i, 0)
				norm[i*3+1] += float32(wt) * delta.float(i, 1)
				norm[i*3+2] += float32(wt) * delta.float(i, 2)
			}
		}
		if idx, ok := t["TANGENT"]; ok && tan != nil {
			delta, err := l.accessor(idx)
			if err != nil {
				return fmt.Errorf("morph TANGENT: %w", err)
			}
			// Morph tangents are VEC3 deltas on xyz; w stays.
			if (delta.ncomp != 3 && delta.ncomp != 4) || delta.count != n {
				return fmt.Errorf("morph TANGENT must be VEC3/VEC4 with %d elements", n)
			}
			for i := 0; i < n; i++ {
				tan[i*4+0] += float32(wt) * delta.float(i, 0)
				tan[i*4+1] += float32(wt) * delta.float(i, 1)
				tan[i*4+2] += float32(wt) * delta.float(i, 2)
			}
		}
	}
	if norm != nil {
		for i := 0; i < n; i++ {
			nx, ny, nz := norm[i*3], norm[i*3+1], norm[i*3+2]
			lenN := float32(math.Sqrt(float64(nx*nx + ny*ny + nz*nz)))
			if lenN > 1e-8 {
				norm[i*3], norm[i*3+1], norm[i*3+2] = nx/lenN, ny/lenN, nz/lenN
			}
		}
	}
	a.pos = floatElems(pos, 3)
	if norm != nil {
		a.norm = floatElems(norm, 3)
	}
	if tan != nil {
		a.tangent = floatElems(tan, 4)
	}
	return nil
}

func densifyVec3(e *elems, n int) []float32 {
	out := make([]float32, n*3)
	for i := 0; i < n; i++ {
		out[i*3+0] = e.float(i, 0)
		out[i*3+1] = e.float(i, 1)
		out[i*3+2] = e.float(i, 2)
	}
	return out
}

func densifyVec4(e *elems, n int) []float32 {
	out := make([]float32, n*4)
	for i := 0; i < n; i++ {
		out[i*4+0] = e.float(i, 0)
		out[i*4+1] = e.float(i, 1)
		out[i*4+2] = e.float(i, 2)
		out[i*4+3] = e.float(i, 3)
	}
	return out
}

func floatElems(data []float32, ncomp int) *elems {
	buf := make([]byte, len(data)*4)
	for i, v := range data {
		u := math.Float32bits(v)
		buf[i*4+0] = byte(u)
		buf[i*4+1] = byte(u >> 8)
		buf[i*4+2] = byte(u >> 16)
		buf[i*4+3] = byte(u >> 24)
	}
	return &elems{
		data:   buf,
		stride: ncomp * 4,
		count:  len(data) / ncomp,
		ncomp:  ncomp,
		ctype:  ctFloat,
	}
}

// applyPendingSkins bakes each skinned mesh into its current joint pose (usually the
// file's rest pose). Runtime animation is not applied — this is a static first slice.
func (l *loader) applyPendingSkins() {
	for _, p := range l.pendingSkins {
		if err := l.bakeSkin(p); err != nil {
			l.warnf("skin %d could not be applied: %v (mesh kept in authored rest pose)", p.skinIdx, err)
		}
	}
	l.pendingSkins = nil
}

func (l *loader) bakeSkin(p pendingSkin) error {
	if p.skinIdx < 0 || p.skinIdx >= len(l.doc.Skins) {
		return fmt.Errorf("skin index %d out of range", p.skinIdx)
	}
	sk := &l.doc.Skins[p.skinIdx]
	if len(sk.Joints) == 0 {
		return fmt.Errorf("skin has no joints")
	}
	if p.joints == nil || p.weights == nil {
		return fmt.Errorf("missing JOINTS_0 or WEIGHTS_0")
	}
	n := p.geom.VertexCount()
	if p.joints.count != n || p.weights.count != n {
		return fmt.Errorf("joint/weight count mismatch")
	}
	if p.joints.ncomp < 4 || p.weights.ncomp < 4 {
		return fmt.Errorf("JOINTS_0/WEIGHTS_0 must be VEC4")
	}

	ibm := make([]mat4, len(sk.Joints))
	for i := range ibm {
		ibm[i] = identity()
	}
	if sk.InverseBindMatrices != nil {
		e, err := l.accessor(*sk.InverseBindMatrices)
		if err != nil {
			return err
		}
		if e.ncomp != 16 || e.count < len(sk.Joints) {
			return fmt.Errorf("inverseBindMatrices must be MAT4 with at least %d elements", len(sk.Joints))
		}
		for i := range sk.Joints {
			for c := 0; c < 16; c++ {
				ibm[i][c] = float64(e.float(i, c))
			}
		}
	}

	// Joint matrices in mesh-local space: inv(meshWorld) * jointWorld * IBM.
	meshWorld := nodeWorld(p.meshNode)
	invMesh, ok := invertMat4(meshWorld)
	if !ok {
		return fmt.Errorf("mesh world matrix is singular")
	}
	jointMats := make([]mat4, len(sk.Joints))
	for i, ji := range sk.Joints {
		if ji < 0 || ji >= len(l.gNodes) || l.gNodes[ji] == nil {
			return fmt.Errorf("joint node %d missing", ji)
		}
		jw := nodeWorld(l.gNodes[ji])
		jointMats[i] = invMesh.mul(jw).mul(ibm[i])
	}

	verts := p.geom.Vertices()
	fpv := geom.FloatsPerVertex
	for i := 0; i < n; i++ {
		base := i * fpv
		px, py, pz := float64(verts[base]), float64(verts[base+1]), float64(verts[base+2])
		nx, ny, nz := float64(verts[base+3]), float64(verts[base+4]), float64(verts[base+5])
		tx, ty, tz := float64(verts[base+8]), float64(verts[base+9]), float64(verts[base+10])

		var sp, sn, st [3]float64
		var tw float64
		for k := 0; k < 4; k++ {
			ji := int(p.joints.uintComp(i, k))
			w := float64(p.weights.float(i, k))
			if w == 0 || ji < 0 || ji >= len(jointMats) {
				continue
			}
			tw += w
			m := jointMats[ji]
			sp[0] += w * (m[0]*px + m[4]*py + m[8]*pz + m[12])
			sp[1] += w * (m[1]*px + m[5]*py + m[9]*pz + m[13])
			sp[2] += w * (m[2]*px + m[6]*py + m[10]*pz + m[14])
			sn[0] += w * (m[0]*nx + m[4]*ny + m[8]*nz)
			sn[1] += w * (m[1]*nx + m[5]*ny + m[9]*nz)
			sn[2] += w * (m[2]*nx + m[6]*ny + m[10]*nz)
			st[0] += w * (m[0]*tx + m[4]*ty + m[8]*tz)
			st[1] += w * (m[1]*tx + m[5]*ty + m[9]*tz)
			st[2] += w * (m[2]*tx + m[6]*ty + m[10]*tz)
		}
		if tw > 1e-8 {
			verts[base+0] = float32(sp[0])
			verts[base+1] = float32(sp[1])
			verts[base+2] = float32(sp[2])
			nl := math.Sqrt(sn[0]*sn[0] + sn[1]*sn[1] + sn[2]*sn[2])
			if nl > 1e-8 {
				verts[base+3] = float32(sn[0] / nl)
				verts[base+4] = float32(sn[1] / nl)
				verts[base+5] = float32(sn[2] / nl)
			}
			tl := math.Sqrt(st[0]*st[0] + st[1]*st[1] + st[2]*st[2])
			if tl > 1e-8 {
				verts[base+8] = float32(st[0] / tl)
				verts[base+9] = float32(st[1] / tl)
				verts[base+10] = float32(st[2] / tl)
			}
		}
	}
	return nil
}

// uintComp returns component c of element i for integer joint indices.
func (e *elems) uintComp(i, c int) uint32 {
	if e.data == nil {
		return 0
	}
	p := e.offset + i*e.stride + c*componentSize(e.ctype)
	switch e.ctype {
	case ctUByte:
		return uint32(e.data[p])
	case ctByte:
		return uint32(e.data[p])
	case ctUShort:
		return uint32(binaryU16(e.data[p:]))
	case ctShort:
		return uint32(binaryU16(e.data[p:]))
	case ctUInt:
		return binaryU32(e.data[p:])
	}
	return uint32(e.float(i, c))
}

func binaryU16(b []byte) uint16 { return binary.LittleEndian.Uint16(b) }
func binaryU32(b []byte) uint32 { return binary.LittleEndian.Uint32(b) }

func nodeWorld(n *g3d.Node) mat4 {
	m := n.WorldMatrix()
	var out mat4
	for i := 0; i < 16; i++ {
		out[i] = float64(m[i])
	}
	return out
}

func invertMat4(m mat4) (mat4, bool) {
	// Convert to g3d.Mat4 for the existing Inverse helper.
	var g g3d.Mat4
	for i := 0; i < 16; i++ {
		g[i] = float32(m[i])
	}
	if g.Determinant() == 0 {
		return mat4{}, false
	}
	inv := g.Inverse()
	var out mat4
	for i := 0; i < 16; i++ {
		out[i] = float64(inv[i])
	}
	return out, true
}
