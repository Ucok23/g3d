package gltf

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"

	"github.com/gogpu/g3d"
)

// pendingSkin holds a mesh that needs bind-pose skinning after the node tree exists.
type pendingSkin struct {
	geom     *g3d.BufferGeometry
	meshNode *g3d.Node
	skinIdx  int
	joints   *elems
	weights  *elems
}

// pendingMorph is recorded while building geometry so runtime weight animation works.
type pendingMorph struct {
	geom     *g3d.BufferGeometry
	meshNode *g3d.Node
	base     []float32
	deltas   []morphDelta
	weights  []float64
}

// morphTarget is one morph target's attribute accessors (sparse map).
type morphTarget map[string]int

func (l *loader) loadMorphDeltas(a attrs, targets []morphTarget) ([]morphDelta, error) {
	n := a.pos.count
	out := make([]morphDelta, len(targets))
	for ti, t := range targets {
		var d morphDelta
		if idx, ok := t["POSITION"]; ok {
			delta, err := l.accessor(idx)
			if err != nil {
				return nil, fmt.Errorf("morph POSITION: %w", err)
			}
			if delta.ncomp != 3 || delta.count != n {
				return nil, fmt.Errorf("morph POSITION must be VEC3 with %d elements", n)
			}
			d.pos = densifyVec3(delta, n)
		}
		if idx, ok := t["NORMAL"]; ok && a.norm != nil {
			delta, err := l.accessor(idx)
			if err != nil {
				return nil, fmt.Errorf("morph NORMAL: %w", err)
			}
			if delta.ncomp != 3 || delta.count != n {
				return nil, fmt.Errorf("morph NORMAL must be VEC3 with %d elements", n)
			}
			d.nrm = densifyVec3(delta, n)
		}
		if idx, ok := t["TANGENT"]; ok && a.tangent != nil {
			delta, err := l.accessor(idx)
			if err != nil {
				return nil, fmt.Errorf("morph TANGENT: %w", err)
			}
			if (delta.ncomp != 3 && delta.ncomp != 4) || delta.count != n {
				return nil, fmt.Errorf("morph TANGENT must be VEC3/VEC4 with %d elements", n)
			}
			d.tan = make([]float32, n*3)
			for i := 0; i < n; i++ {
				d.tan[i*3+0] = delta.float(i, 0)
				d.tan[i*3+1] = delta.float(i, 1)
				d.tan[i*3+2] = delta.float(i, 2)
			}
		}
		out[ti] = d
	}
	return out, nil
}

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

func (l *loader) applyPendingMorphs(m *Model) {
	for _, p := range l.pendingMorphs {
		rm := &runtimeMorph{
			meshNode: p.meshNode,
			geom:     p.geom,
			base:     p.base,
			deltas:   p.deltas,
			weights:  append([]float64(nil), p.weights...),
		}
		m.morphs = append(m.morphs, rm)
	}
	l.pendingMorphs = nil
}

// applyPendingSkins registers CPU runtime skins (rest-pose apply + per-frame Advance).
func (l *loader) applyPendingSkins(m *Model) {
	for _, p := range l.pendingSkins {
		if err := l.registerRuntimeSkin(p, m); err != nil {
			l.warnf("skin %d could not be applied: %v (mesh kept in authored rest pose)", p.skinIdx, err)
			continue
		}
		// Link morph → skin when they share geometry so Advance morphs then skins.
		skin := m.skins[len(m.skins)-1]
		for _, morph := range m.morphs {
			if morph.geom == p.geom {
				morph.skinned = skin
				morph.geom = nil
				skin.morph = morph
				skin.rest = append([]float32(nil), morph.base...)
				skin.apply()
				break
			}
		}
	}
	l.pendingSkins = nil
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
