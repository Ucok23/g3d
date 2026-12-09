package g3d

import (
	"encoding/binary"
	"math"
)

// LightKind identifies the type of a light source. The value is stored in
// the GPU uniform struct so the shader can branch on light type.
type LightKind uint32

const (
	// LightKindAmbient is a uniform light with no direction or position.
	LightKindAmbient LightKind = 0

	// LightKindDirectional is a parallel light from an infinite distance.
	LightKindDirectional LightKind = 1

	// LightKindPoint is an omnidirectional punctual light with distance attenuation.
	LightKindPoint LightKind = 2

	// LightKindSpot is a conical punctual light with distance and angular attenuation.
	LightKindSpot LightKind = 3
)

// Light provides illumination data for the renderer. Every light type
// (ambient, directional, point, spot) implements this interface.
// The renderer collects all lights from the scene and packs their data into
// a uniform buffer each frame.
type Light interface {
	// LightType returns the kind discriminant for the GPU uniform.
	LightType() LightKind

	// LightColor returns the light's color.
	LightColor() Color

	// LightIntensity returns the light's intensity multiplier.
	LightIntensity() float32
}

// LightOption configures light properties via functional options.
type LightOption interface {
	applyAmbientLight(l *AmbientLight)
	applyDirectionalLight(l *DirectionalLight)
	applyPointLight(l *PointLight)
	applySpotLight(l *SpotLight)
}

// --- Shared light options ---

type lightColorOption struct{ c Color }

func (o lightColorOption) applyAmbientLight(l *AmbientLight)         { l.color = o.c }
func (o lightColorOption) applyDirectionalLight(l *DirectionalLight) { l.color = o.c }
func (o lightColorOption) applyPointLight(l *PointLight)             { l.color = o.c }
func (o lightColorOption) applySpotLight(l *SpotLight)               { l.color = o.c }

// WithLightColor sets the light color. Applies to all light types.
func WithLightColor(c Color) LightOption { return lightColorOption{c} }

type lightIntensityOption struct{ v float32 }

func (o lightIntensityOption) applyAmbientLight(l *AmbientLight)         { l.intensity = o.v }
func (o lightIntensityOption) applyDirectionalLight(l *DirectionalLight) { l.intensity = o.v }
func (o lightIntensityOption) applyPointLight(l *PointLight)             { l.intensity = o.v }
func (o lightIntensityOption) applySpotLight(l *SpotLight)               { l.intensity = o.v }

// WithLightIntensity sets the light intensity. Applies to all light types.
func WithLightIntensity(v float32) LightOption { return lightIntensityOption{v} }

type lightRangeOption struct{ v float32 }

func (o lightRangeOption) applyAmbientLight(l *AmbientLight)             {}
func (o lightRangeOption) applyDirectionalLight(l *DirectionalLight)     {}
func (o lightRangeOption) applyPointLight(l *PointLight)                 { l.range_ = o.v }
func (o lightRangeOption) applySpotLight(l *SpotLight)                   { l.range_ = o.v }

// WithLightRange sets the distance attenuation range for point and spot lights.
// Zero means no hard cutoff (inverse-square only). Values > 0 apply the glTF
// punctual range window: saturate(1 - (d/range)^4)^2.
func WithLightRange(v float32) LightOption { return lightRangeOption{v} }

type spotAngleOption struct{ inner, outer float32 }

func (o spotAngleOption) applyAmbientLight(l *AmbientLight)         {}
func (o spotAngleOption) applyDirectionalLight(l *DirectionalLight) {}
func (o spotAngleOption) applyPointLight(l *PointLight)             {}
func (o spotAngleOption) applySpotLight(l *SpotLight) {
	l.innerCone = o.inner
	l.outerCone = o.outer
}

// WithSpotAngles sets the inner and outer cone half-angles in radians for a spot light.
// Fragments inside the inner cone receive full intensity; between inner and outer the
// intensity falls off smoothly to zero (glTF KHR_lights_punctual).
func WithSpotAngles(innerRadians, outerRadians float32) LightOption {
	return spotAngleOption{inner: innerRadians, outer: outerRadians}
}

// LightUniform is the GPU-side representation of a single light source.
// Layout matches the WGSL LightData struct (64 bytes, 16-byte aligned):
//
//	offset  0: Direction [3]float32  — directional axis, or world position for point/spot
//	offset 12: Kind      uint32
//	offset 16: Color     [3]float32
//	offset 28: Intensity float32
//	offset 32: Axis      [3]float32  — spot cone axis (world); unused for ambient/directional/point
//	offset 44: Range     float32     — attenuation range (0 = no cutoff)
//	offset 48: InnerCos  float32     — cos(inner cone half-angle) for spot
//	offset 52: OuterCos  float32     — cos(outer cone half-angle) for spot
//	offset 56: pad       [2]float32
//	Total: 64 bytes
type LightUniform struct {
	Direction [3]float32 // direction (directional) or world position (point/spot)
	Kind      uint32
	Color     [3]float32
	Intensity float32
	Axis      [3]float32 // spot cone axis
	Range     float32
	InnerCos  float32
	OuterCos  float32
	Pad       [2]float32
}

// LightUniformSize is the byte size of a single LightUniform (64 bytes).
const LightUniformSize = 64

// Bytes encodes the LightUniform as 64 bytes in little-endian format for GPU upload.
func (u LightUniform) Bytes() []byte {
	var buf [LightUniformSize]byte
	binary.LittleEndian.PutUint32(buf[0:4], math.Float32bits(u.Direction[0]))
	binary.LittleEndian.PutUint32(buf[4:8], math.Float32bits(u.Direction[1]))
	binary.LittleEndian.PutUint32(buf[8:12], math.Float32bits(u.Direction[2]))
	binary.LittleEndian.PutUint32(buf[12:16], u.Kind)
	binary.LittleEndian.PutUint32(buf[16:20], math.Float32bits(u.Color[0]))
	binary.LittleEndian.PutUint32(buf[20:24], math.Float32bits(u.Color[1]))
	binary.LittleEndian.PutUint32(buf[24:28], math.Float32bits(u.Color[2]))
	binary.LittleEndian.PutUint32(buf[28:32], math.Float32bits(u.Intensity))
	binary.LittleEndian.PutUint32(buf[32:36], math.Float32bits(u.Axis[0]))
	binary.LittleEndian.PutUint32(buf[36:40], math.Float32bits(u.Axis[1]))
	binary.LittleEndian.PutUint32(buf[40:44], math.Float32bits(u.Axis[2]))
	binary.LittleEndian.PutUint32(buf[44:48], math.Float32bits(u.Range))
	binary.LittleEndian.PutUint32(buf[48:52], math.Float32bits(u.InnerCos))
	binary.LittleEndian.PutUint32(buf[52:56], math.Float32bits(u.OuterCos))
	binary.LittleEndian.PutUint32(buf[56:60], math.Float32bits(u.Pad[0]))
	binary.LittleEndian.PutUint32(buf[60:64], math.Float32bits(u.Pad[1]))
	return buf[:]
}
