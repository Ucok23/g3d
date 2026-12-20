package gltf

import (
	"math"

	"github.com/gogpu/g3d"
)

// Animation is one glTF animation clip: named channels sampled over time.
type Animation struct {
	Name     string
	Duration float64 // seconds (max sampler input)
	channels []animChannel
}

type animChannel struct {
	node   *g3d.Node
	path   string // translation | rotation | scale | weights
	interp string
	times  []float32
	values []float32 // tightly packed: 3/4/N floats per key
	ncomp  int
	morph  *runtimeMorph // set when path == weights
}

// AnimationCount returns how many clips the asset defines.
func (m *Model) AnimationCount() int { return len(m.Animations) }

// AnimationAt returns clip i, or nil.
func (m *Model) AnimationAt(i int) *Animation {
	if i < 0 || i >= len(m.Animations) {
		return nil
	}
	return m.Animations[i]
}

// Play starts clip i (wrapping disabled until SetLoop). Returns false if out of range.
func (m *Model) Play(i int) bool {
	if i < 0 || i >= len(m.Animations) {
		return false
	}
	m.playing = i
	m.time = 0
	m.applyTime(0)
	return true
}

// PlayName starts the first clip whose name matches. Empty name matches the first clip.
func (m *Model) PlayName(name string) bool {
	if name == "" && len(m.Animations) > 0 {
		return m.Play(0)
	}
	for i, a := range m.Animations {
		if a.Name == name {
			return m.Play(i)
		}
	}
	return false
}

// Stop clears the active clip (geometry stays at the last sampled pose).
func (m *Model) Stop() { m.playing = -1 }

// SetLoop enables wrapping Advance past Duration.
func (m *Model) SetLoop(loop bool) { m.loop = loop }

// Loop reports whether Advance wraps.
func (m *Model) Loop() bool { return m.loop }

// Time is the current playback clock in seconds.
func (m *Model) Time() float64 { return m.time }

// Playing returns the active clip index, or -1.
func (m *Model) Playing() int {
	if m.playing < 0 || m.playing >= len(m.Animations) {
		return -1
	}
	return m.playing
}

// SetTime seeks the active clip (or all clips' shared clock when none playing —
// still samples the active one only). Also re-skins / re-morphs.
func (m *Model) SetTime(t float64) {
	if t < 0 {
		t = 0
	}
	m.time = t
	m.applyTime(t)
}

// Advance moves the clock by dt seconds, optionally looping the active clip,
// then samples channels and refreshes skinned / morph geometry on the CPU
// (GPU buffers re-upload via BufferGeometry.Revision).
func (m *Model) Advance(dt float64) {
	if m.playing < 0 || m.playing >= len(m.Animations) {
		return
	}
	a := m.Animations[m.playing]
	m.time += dt
	if a.Duration > 0 && m.time > a.Duration {
		if m.loop {
			m.time = math.Mod(m.time, a.Duration)
		} else {
			m.time = a.Duration
		}
	}
	m.applyTime(m.time)
}

func (m *Model) applyTime(t float64) {
	if m.playing >= 0 && m.playing < len(m.Animations) {
		m.Animations[m.playing].sample(t)
	}
	for _, morph := range m.morphs {
		morph.apply()
	}
	for _, skin := range m.skins {
		skin.apply()
	}
	m.SyncCameras()
}

func (a *Animation) sample(t float64) {
	for i := range a.channels {
		a.channels[i].apply(t)
	}
}

func (c *animChannel) apply(t float64) {
	if len(c.times) == 0 || c.ncomp == 0 {
		return
	}
	v := sampleTrack(c.times, c.values, c.ncomp, c.interp, float32(t))
	switch c.path {
	case "translation":
		if c.node != nil && len(v) >= 3 {
			c.node.SetPosition(g3d.Vec3{X: v[0], Y: v[1], Z: v[2]})
		}
	case "rotation":
		if c.node != nil && len(v) >= 4 {
			q := g3d.Quat{X: v[0], Y: v[1], Z: v[2], W: v[3]}.Normalize()
			c.node.SetRotation(q.ToEuler())
		}
	case "scale":
		if c.node != nil && len(v) >= 3 {
			c.node.SetScale(g3d.Vec3{X: v[0], Y: v[1], Z: v[2]})
		}
	case "weights":
		if c.morph != nil {
			for i := 0; i < len(c.morph.weights) && i < len(v); i++ {
				c.morph.weights[i] = float64(v[i])
			}
		}
	}
}

// sampleTrack interpolates a glTF sampler at time t.
func sampleTrack(times, values []float32, ncomp int, interp string, t float32) []float32 {
	out := make([]float32, ncomp)
	n := len(times)
	if n == 0 {
		return out
	}
	if t <= times[0] {
		copy(out, values[0:ncomp])
		return out
	}
	if t >= times[n-1] {
		base := (n - 1) * ncomp
		if interp == "CUBICSPLINE" {
			// CUBICSPLINE output is [inTangent, value, outTangent] per key → value at offset 1.
			base = (n-1)*ncomp*3 + ncomp
		}
		copy(out, values[base:base+ncomp])
		return out
	}
	i := 1
	for i < n && times[i] < t {
		i++
	}
	i0, i1 := i-1, i
	t0, t1 := times[i0], times[i1]
	var u float32
	if t1 > t0 {
		u = (t - t0) / (t1 - t0)
	}

	switch interp {
	case "STEP":
		copy(out, values[i0*ncomp:(i0+1)*ncomp])
	case "CUBICSPLINE":
		// Layout per key: in-tangent (ncomp), value (ncomp), out-tangent (ncomp).
		stride := ncomp * 3
		v0 := values[i0*stride+ncomp : i0*stride+2*ncomp]
		b0 := values[i0*stride+2*ncomp : i0*stride+3*ncomp]
		a1 := values[i1*stride : i1*stride+ncomp]
		v1 := values[i1*stride+ncomp : i1*stride+2*ncomp]
		td := t1 - t0
		u2 := u * u
		u3 := u2 * u
		for c := 0; c < ncomp; c++ {
			out[c] = (2*u3-3*u2+1)*v0[c] + td*(u3-2*u2+u)*b0[c] + (-2*u3+3*u2)*v1[c] + td*(u3-u2)*a1[c]
		}
	default: // LINEAR
		a := values[i0*ncomp : (i0+1)*ncomp]
		b := values[i1*ncomp : (i1+1)*ncomp]
		for c := 0; c < ncomp; c++ {
			out[c] = a[c]*(1-u) + b[c]*u
		}
		if ncomp == 4 { // rotation quaternion — normalize after lerp (good enough; Slerp preferred)
			q := g3d.Quat{X: out[0], Y: out[1], Z: out[2], W: out[3]}
			// Prefer slerp for rotations.
			qa := g3d.Quat{X: a[0], Y: a[1], Z: a[2], W: a[3]}
			qb := g3d.Quat{X: b[0], Y: b[1], Z: b[2], W: b[3]}
			q = qa.Slerp(qb, u)
			out[0], out[1], out[2], out[3] = q.X, q.Y, q.Z, q.W
		}
	}
	return out
}

func (l *loader) buildAnimations(m *Model) {
	m.playing = -1
	m.loop = true
	m.nodes = append([]*g3d.Node(nil), l.gNodes...)
	for ai := range l.doc.Animations {
		src := &l.doc.Animations[ai]
		anim := &Animation{Name: src.Name}
		for _, ch := range src.Channels {
			if ch.Sampler < 0 || ch.Sampler >= len(src.Samplers) {
				l.warnf("animation %q: sampler %d out of range", src.Name, ch.Sampler)
				continue
			}
			if ch.Target.Node == nil {
				continue
			}
			ni := *ch.Target.Node
			if ni < 0 || ni >= len(l.gNodes) || l.gNodes[ni] == nil {
				l.warnf("animation %q: target node %d missing", src.Name, ni)
				continue
			}
			samp := src.Samplers[ch.Sampler]
			in, err := l.accessor(samp.Input)
			if err != nil {
				l.warnf("animation %q: input accessor: %v", src.Name, err)
				continue
			}
			out, err := l.accessor(samp.Output)
			if err != nil {
				l.warnf("animation %q: output accessor: %v", src.Name, err)
				continue
			}
			times := make([]float32, in.count)
			for i := 0; i < in.count; i++ {
				times[i] = in.float(i, 0)
				if float64(times[i]) > anim.Duration {
					anim.Duration = float64(times[i])
				}
			}
			interp := samp.Interpolation
			if interp == "" {
				interp = "LINEAR"
			}
			ncomp := out.ncomp
			// CUBICSPLINE packs 3× components per key.
			vals := make([]float32, out.count*out.ncomp)
			for i := 0; i < out.count; i++ {
				for c := 0; c < out.ncomp; c++ {
					vals[i*out.ncomp+c] = out.float(i, c)
				}
			}
			path := ch.Target.Path
			ac := animChannel{
				node:   l.gNodes[ni],
				path:   path,
				interp: interp,
				times:  times,
				values: vals,
				ncomp:  ncomp,
			}
			if path == "weights" {
				// Morph channels target the node; bind the first morph on that node.
				for _, morph := range m.morphs {
					if morph.meshNode == l.gNodes[ni] {
						ac.morph = morph
						ac.ncomp = len(morph.weights)
						break
					}
				}
				if ac.morph == nil {
					l.warnf("animation %q: weights channel on node %d has no morph targets", src.Name, ni)
					continue
				}
			}
			if path == "rotation" {
				ac.ncomp = 4
			}
			if path == "translation" || path == "scale" {
				ac.ncomp = 3
			}
			anim.channels = append(anim.channels, ac)
		}
		if len(anim.channels) > 0 {
			m.Animations = append(m.Animations, anim)
		}
	}
	if len(l.doc.Animations) > 0 && len(m.Animations) == 0 {
		l.warnf("animations are present but none could be wired")
	}
}
