package gltf

import (
	"fmt"
	"math"

	"github.com/gogpu/g3d"
	"github.com/gogpu/g3d/internal/geom"
)

// runtimeSkin keeps bind-pose vertices and joint influences so Model.Advance can
// re-skin on the CPU each frame. GPU path: BufferGeometry.Touch → renderer WriteBuffer.
// True vertex-shader skinning (joint matrix palette in WGSL) is not implemented yet.
type runtimeSkin struct {
	geom     *g3d.BufferGeometry
	meshNode *g3d.Node
	rest     []float32 // bind-pose interleaved verts (pre-skin, post-morph-base)
	joints   [][4]uint16
	weights  [][4]float32
	ibm      []mat4
	jointNs  []*g3d.Node
	morph    *runtimeMorph // optional; applied into rest before skinning
}

// runtimeMorph holds base geometry and per-target deltas for weight animation.
type runtimeMorph struct {
	meshNode *g3d.Node
	geom     *g3d.BufferGeometry // used when there is no skin
	base     []float32           // interleaved base (no morph)
	deltas   []morphDelta        // per target
	weights  []float64
	skinned  *runtimeSkin // if set, morph writes into skin.rest then skin.apply
}

type morphDelta struct {
	pos []float32 // n*3
	nrm []float32 // n*3 or nil
	tan []float32 // n*3 (xyz only) or nil
}

func (l *loader) registerRuntimeSkin(p pendingSkin, m *Model) error {
	if p.skinIdx < 0 || p.skinIdx >= len(l.doc.Skins) {
		return fmt.Errorf("skin index %d out of range", p.skinIdx)
	}
	sk := &l.doc.Skins[p.skinIdx]
	if len(sk.Joints) == 0 {
		return fmt.Errorf("skin has no joints")
	}
	n := p.geom.VertexCount()
	if p.joints == nil || p.weights == nil || p.joints.count != n || p.weights.count != n {
		return fmt.Errorf("JOINTS_0/WEIGHTS_0 mismatch")
	}
	rs := &runtimeSkin{
		geom:     p.geom,
		meshNode: p.meshNode,
		rest:     append([]float32(nil), p.geom.Vertices()...),
		joints:   make([][4]uint16, n),
		weights:  make([][4]float32, n),
		ibm:      make([]mat4, len(sk.Joints)),
		jointNs:  make([]*g3d.Node, len(sk.Joints)),
	}
	for i := range rs.ibm {
		rs.ibm[i] = identity()
	}
	if sk.InverseBindMatrices != nil {
		e, err := l.accessor(*sk.InverseBindMatrices)
		if err != nil {
			return err
		}
		if e.ncomp != 16 || e.count < len(sk.Joints) {
			return fmt.Errorf("inverseBindMatrices size")
		}
		for i := range sk.Joints {
			for c := 0; c < 16; c++ {
				rs.ibm[i][c] = float64(e.float(i, c))
			}
		}
	}
	for i, ji := range sk.Joints {
		if ji < 0 || ji >= len(l.gNodes) || l.gNodes[ji] == nil {
			return fmt.Errorf("joint node %d missing", ji)
		}
		rs.jointNs[i] = l.gNodes[ji]
	}
	for i := 0; i < n; i++ {
		for k := 0; k < 4; k++ {
			rs.joints[i][k] = uint16(p.joints.uintComp(i, k))
			rs.weights[i][k] = p.weights.float(i, k)
		}
	}
	m.skins = append(m.skins, rs)
	rs.apply() // rest-pose bake for initial display
	return nil
}

func (s *runtimeSkin) apply() {
	if s == nil || s.geom == nil {
		return
	}
	src := s.rest
	if s.morph != nil {
		s.morph.writeInto(s.rest)
		src = s.rest
	}
	meshWorld := nodeWorld(s.meshNode)
	invMesh, ok := invertMat4(meshWorld)
	if !ok {
		return
	}
	jointMats := make([]mat4, len(s.jointNs))
	for i, jn := range s.jointNs {
		jointMats[i] = invMesh.mul(nodeWorld(jn)).mul(s.ibm[i])
	}
	dst := s.geom.Vertices()
	fpv := geom.FloatsPerVertex
	n := len(s.joints)
	for i := 0; i < n; i++ {
		base := i * fpv
		px := float64(src[base+0])
		py := float64(src[base+1])
		pz := float64(src[base+2])
		nx := float64(src[base+3])
		ny := float64(src[base+4])
		nz := float64(src[base+5])
		tx := float64(src[base+8])
		ty := float64(src[base+9])
		tz := float64(src[base+10])
		var spx, spy, spz float64
		var snx, sny, snz float64
		var stx, sty, stz float64
		var tw float64
		for k := 0; k < 4; k++ {
			ji := int(s.joints[i][k])
			w := float64(s.weights[i][k])
			if w == 0 || ji < 0 || ji >= len(jointMats) {
				continue
			}
			tw += w
			m := jointMats[ji]
			spx += w * (m[0]*px + m[4]*py + m[8]*pz + m[12])
			spy += w * (m[1]*px + m[5]*py + m[9]*pz + m[13])
			spz += w * (m[2]*px + m[6]*py + m[10]*pz + m[14])
			snx += w * (m[0]*nx + m[4]*ny + m[8]*nz)
			sny += w * (m[1]*nx + m[5]*ny + m[9]*nz)
			snz += w * (m[2]*nx + m[6]*ny + m[10]*nz)
			stx += w * (m[0]*tx + m[4]*ty + m[8]*tz)
			sty += w * (m[1]*tx + m[5]*ty + m[9]*tz)
			stz += w * (m[2]*tx + m[6]*ty + m[10]*tz)
		}
		if tw <= 1e-8 {
			copy(dst[base:base+fpv], src[base:base+fpv])
			continue
		}
		dst[base+0] = float32(spx)
		dst[base+1] = float32(spy)
		dst[base+2] = float32(spz)
		nl := math.Sqrt(snx*snx + sny*sny + snz*snz)
		if nl > 1e-8 {
			inv := 1.0 / nl
			dst[base+3] = float32(snx * inv)
			dst[base+4] = float32(sny * inv)
			dst[base+5] = float32(snz * inv)
		}
		copy(dst[base+6:base+8], src[base+6:base+8])
		tl := math.Sqrt(stx*stx + sty*sty + stz*stz)
		if tl > 1e-8 {
			inv := 1.0 / tl
			dst[base+8] = float32(stx * inv)
			dst[base+9] = float32(sty * inv)
			dst[base+10] = float32(stz * inv)
		}
		dst[base+11] = src[base+11]
		copy(dst[base+12:base+16], src[base+12:base+16])
	}
	s.geom.Touch()
}

func (rm *runtimeMorph) apply() {
	if rm == nil {
		return
	}
	if rm.skinned != nil {
		// skin.apply will call writeInto
		return
	}
	if rm.geom == nil {
		return
	}
	rm.writeInto(rm.geom.Vertices())
	rm.geom.Touch()
}

func (rm *runtimeMorph) writeInto(dst []float32) {
	copy(dst, rm.base)
	fpv := geom.FloatsPerVertex
	n := len(rm.base) / fpv
	for ti, d := range rm.deltas {
		w := float32(0)
		if ti < len(rm.weights) {
			w = float32(rm.weights[ti])
		}
		if w == 0 {
			continue
		}
		for i := 0; i < n; i++ {
			base := i * fpv
			if d.pos != nil {
				dst[base+0] += w * d.pos[i*3+0]
				dst[base+1] += w * d.pos[i*3+1]
				dst[base+2] += w * d.pos[i*3+2]
			}
			if d.nrm != nil {
				dst[base+3] += w * d.nrm[i*3+0]
				dst[base+4] += w * d.nrm[i*3+1]
				dst[base+5] += w * d.nrm[i*3+2]
			}
			if d.tan != nil {
				dst[base+8] += w * d.tan[i*3+0]
				dst[base+9] += w * d.tan[i*3+1]
				dst[base+10] += w * d.tan[i*3+2]
			}
		}
	}
	for i := 0; i < n; i++ {
		base := i * fpv
		nx, ny, nz := dst[base+3], dst[base+4], dst[base+5]
		length := float32(math.Sqrt(float64(nx*nx + ny*ny + nz*nz)))
		if length > 1e-8 {
			dst[base+3] = nx / length
			dst[base+4] = ny / length
			dst[base+5] = nz / length
		}
	}
}
