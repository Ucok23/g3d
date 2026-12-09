package g3d

import "math"

// SpotLight is a conical punctual light with distance and angular attenuation
// (glTF KHR_lights_punctual). Position comes from the node translation; the cone
// axis follows the node's world rotation of the default forward (0, 0, -1), same
// convention as DirectionalLight.
//
//	spot := g3d.NewSpotLight(
//	    g3d.WithLightIntensity(3),
//	    g3d.WithLightRange(12),
//	    g3d.WithSpotAngles(g3d.Radians(10), g3d.Radians(25)),
//	)
//	spot.LightNode().SetPosition(g3d.Vec3{Y: 3})
//	spot.LightNode().SetRotation(g3d.Euler{X: g3d.Radians(-90)})
//	scene.Add(spot.LightNode())
type SpotLight struct {
	node      Node
	color     Color
	intensity float32
	range_    float32
	innerCone float32 // radians, half-angle
	outerCone float32 // radians, half-angle
}

// NewSpotLight creates a spot light.
// Defaults: white, intensity 1, range 0, inner 0°, outer 45°.
func NewSpotLight(opts ...LightOption) *SpotLight {
	l := &SpotLight{
		node:      *NewNode(),
		color:     White,
		intensity: 1,
		outerCone: float32(math.Pi / 4),
	}
	l.node.SetName("SpotLight")
	l.node.SetUserData(l)
	for _, opt := range opts {
		opt.applySpotLight(l)
	}
	return l
}

// LightNode returns the embedded Node for scene graph placement.
func (l *SpotLight) LightNode() *Node { return &l.node }

// LightType returns LightKindSpot.
func (l *SpotLight) LightType() LightKind { return LightKindSpot }

// LightColor returns the spot light color.
func (l *SpotLight) LightColor() Color { return l.color }

// LightIntensity returns the spot light intensity.
func (l *SpotLight) LightIntensity() float32 { return l.intensity }

// Color returns the spot light color.
func (l *SpotLight) Color() Color { return l.color }

// SetColor sets the spot light color.
func (l *SpotLight) SetColor(c Color) { l.color = c }

// Intensity returns the spot light intensity.
func (l *SpotLight) Intensity() float32 { return l.intensity }

// SetIntensity sets the spot light intensity.
func (l *SpotLight) SetIntensity(i float32) { l.intensity = i }

// Range returns the attenuation range (0 = no hard cutoff).
func (l *SpotLight) Range() float32 { return l.range_ }

// SetRange sets the attenuation range (0 = no hard cutoff).
func (l *SpotLight) SetRange(r float32) { l.range_ = r }

// InnerCone returns the inner cone half-angle in radians.
func (l *SpotLight) InnerCone() float32 { return l.innerCone }

// OuterCone returns the outer cone half-angle in radians.
func (l *SpotLight) OuterCone() float32 { return l.outerCone }

// SetConeAngles sets inner and outer cone half-angles in radians.
func (l *SpotLight) SetConeAngles(inner, outer float32) {
	l.innerCone = inner
	l.outerCone = outer
}

// Position returns the world-space light position.
func (l *SpotLight) Position() Vec3 { return l.node.WorldPosition() }

// Direction returns the world-space cone axis (direction the light shines).
func (l *SpotLight) Direction() Vec3 {
	q := l.node.worldRotation()
	return q.RotateVec3(Vec3{0, 0, -1}).Normalize()
}

// LightUniform returns the GPU-side representation.
func (l *SpotLight) LightUniform() LightUniform {
	p := l.Position()
	d := l.Direction()
	inner := l.innerCone
	outer := l.outerCone
	if outer < inner {
		outer = inner
	}
	if outer < 1e-4 {
		outer = 1e-4
	}
	return LightUniform{
		Direction: [3]float32{p.X, p.Y, p.Z},
		Kind:      uint32(LightKindSpot),
		Color:     [3]float32{l.color.R, l.color.G, l.color.B},
		Intensity: l.intensity,
		Axis:      [3]float32{d.X, d.Y, d.Z},
		Range:     l.range_,
		InnerCos:  float32(math.Cos(float64(inner))),
		OuterCos:  float32(math.Cos(float64(outer))),
	}
}
