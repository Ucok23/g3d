package g3d

import (
	"fmt"
	"math"
)

// Environment is a filtered image-based lighting probe for ShadingGGX: a specular
// latlong with roughness mips (PMREM-class) plus a diffuse irradiance latlong.
// Build one from an equirectangular HDRI with NewEnvironmentFromLatLong, or use
// NewStudioEnvironment for a procedural RoomEnvironment softbox.
//
// Bind it with Renderer.SetEnvironment. When set, the GGX ambient path samples the
// probe instead of the analytic softbox. Intensity scales the sampled radiance;
// an AmbientLight still gates whether ambient IBL runs at all.
type Environment struct {
	intensity float32

	specularW, specularH int
	specularLevels       [][]byte // RGBA8 linear radiance; mip 0 sharp → higher = rougher

	irradianceW, irradianceH int
	irradiance               []byte // RGBA8 linear, single level
}

// EnvironmentOption configures an Environment.
type EnvironmentOption func(*Environment)

// WithEnvironmentIntensity scales sampled radiance (default 1). Values may exceed 1.
func WithEnvironmentIntensity(v float32) EnvironmentOption {
	return func(e *Environment) {
		if v < 0 {
			v = 0
		}
		e.intensity = v
	}
}

// NewEnvironmentFromLatLong builds a filtered probe from an equirectangular (lat-long)
// image. rgba is width×height RGBA8, top row first, v=0 at the top (WebGPU/glTF).
// Colors are treated as linear radiance; pass already-decoded HDR tone-mapped into
// 0..1, or LDR look plates. The builder converts sample directions through cube faces
// and convolves GGX roughness mips (specular) plus cosine irradiance (diffuse).
func NewEnvironmentFromLatLong(width, height int, rgba []byte, opts ...EnvironmentOption) (*Environment, error) {
	if width < 4 || height < 2 || width > maxTextureSize || height > maxTextureSize {
		return nil, fmt.Errorf("g3d: environment latlong size %dx%d is outside 4..%d × 2..%d", width, height, maxTextureSize, maxTextureSize)
	}
	if want := width * height * 4; len(rgba) != want {
		return nil, fmt.Errorf("g3d: a %dx%d latlong needs %d bytes of RGBA, got %d", width, height, want, len(rgba))
	}
	e := &Environment{intensity: 1}
	for _, o := range opts {
		o(e)
	}
	src := append([]byte(nil), rgba...)
	specW, specH := width, height
	// Cap specular resolution for CPU prefilter cost while keeping chrome detail.
	for specW > 256 {
		specW /= 2
		specH = max(specH/2, 2)
	}
	base := resizeLatLong(src, width, height, specW, specH)
	e.specularW, e.specularH = specW, specH
	e.specularLevels = prefilterSpecularLatLong(base, specW, specH)

	irrW, irrH := 32, 16
	if specW < irrW {
		irrW, irrH = specW, max(specH/2, 2)
	}
	e.irradianceW, e.irradianceH = irrW, irrH
	e.irradiance = prefilterIrradianceLatLong(base, specW, specH, irrW, irrH)
	return e, nil
}

// NewStudioEnvironment builds a RoomEnvironment-class softbox probe (pale walls +
// key/fill/rim softboxes) as a filtered latlong, matching the analytic GGX studio
// radiance used when no Environment is bound.
func NewStudioEnvironment(size int, opts ...EnvironmentOption) *Environment {
	if size < 16 {
		size = 16
	}
	if size > 256 {
		size = 256
	}
	h := size / 2
	rgba := make([]byte, size*h*4)
	for y := 0; y < h; y++ {
		v := (float32(y) + 0.5) / float32(h)
		for x := 0; x < size; x++ {
			u := (float32(x) + 0.5) / float32(size)
			dx, dy, dz := latLongUVToDir(u, v)
			r, g, b := studioRadianceCPU(dx, dy, dz)
			i := (y*size + x) * 4
			rgba[i+0] = encodeUnorm8(r)
			rgba[i+1] = encodeUnorm8(g)
			rgba[i+2] = encodeUnorm8(b)
			rgba[i+3] = 255
		}
	}
	env, err := NewEnvironmentFromLatLong(size, h, rgba, opts...)
	if err != nil {
		// size is clamped; construction cannot fail for valid RGBA length.
		panic(err)
	}
	return env
}

// Intensity returns the radiance scale applied when sampling this probe.
func (e *Environment) Intensity() float32 {
	if e == nil {
		return 0
	}
	return e.intensity
}

// SpecularSize returns the full-resolution specular latlong dimensions.
func (e *Environment) SpecularSize() (w, h int) {
	if e == nil {
		return 0, 0
	}
	return e.specularW, e.specularH
}

// IrradianceSize returns the diffuse irradiance latlong dimensions.
func (e *Environment) IrradianceSize() (w, h int) {
	if e == nil {
		return 0, 0
	}
	return e.irradianceW, e.irradianceH
}

// SpecularMipCount returns how many roughness mip levels the specular probe has.
func (e *Environment) SpecularMipCount() int {
	if e == nil {
		return 0
	}
	return len(e.specularLevels)
}

// SetEnvironment binds a filtered IBL probe for ShadingGGX ambient lighting.
// Pass nil to fall back to the analytic studio softbox. Changing the environment
// releases cached GPU uploads of the previous probe.
func (r *Renderer) SetEnvironment(env *Environment) {
	if r.env == env {
		return
	}
	r.releaseEnvironmentTextures()
	r.env = env
}

// Environment returns the bound IBL probe, or nil.
func (r *Renderer) Environment() *Environment { return r.env }

// studioRadianceCPU mirrors standard.wgsl studio_radiance (unit strength).
func studioRadianceCPU(dx, dy, dz float32) (r, g, b float32) {
	invLen := 1 / float32(math.Sqrt(float64(dx*dx+dy*dy+dz*dz)))
	dx, dy, dz = dx*invLen, dy*invLen, dz*invLen
	t := smoothstep(-0.15, 0.85, dy)
	wr, wg, wb := float32(0.78), float32(0.80), float32(0.84)
	cr, cg, cb := float32(0.95), float32(0.96), float32(0.98)
	r = wr + (cr-wr)*t
	g = wg + (cg-wg)*t
	b = wb + (cb-wb)*t

	addSG := func(lx, ly, lz, er, eg, eb, sharpness, gain float32) {
		inv := 1 / float32(math.Sqrt(float64(lx*lx+ly*ly+lz*lz)))
		lx, ly, lz = lx*inv, ly*inv, lz*inv
		d := dx*lx + dy*ly + dz*lz
		w := float32(math.Exp(float64(sharpness * (d - 1))))
		r += er * w * gain
		g += eg * w * gain
		b += eb * w * gain
	}
	addSG(-0.55, 0.72, 0.42, 1.0, 0.97, 0.92, 18, 1.35)
	addSG(0.62, 0.28, -0.55, 0.75, 0.84, 1.0, 12, 0.55)
	addSG(0.18, 0.40, -0.88, 0.90, 0.94, 1.0, 10, 0.45)
	return r, g, b
}

func smoothstep(edge0, edge1, x float32) float32 {
	t := (x - edge0) / (edge1 - edge0)
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	return t * t * (3 - 2*t)
}
