package g3d

// PointLight is an omnidirectional punctual light with inverse-square falloff
// and an optional hard range window (glTF KHR_lights_punctual).
//
// The light position is the node's world translation. Typical usage:
//
//	lamp := g3d.NewPointLight(
//	    g3d.WithLightColor(g3d.White),
//	    g3d.WithLightIntensity(2),
//	    g3d.WithLightRange(10),
//	)
//	lamp.LightNode().SetPosition(g3d.Vec3{X: 0, Y: 2, Z: 0})
//	scene.Add(lamp.LightNode())
type PointLight struct {
	node      Node
	color     Color
	intensity float32
	range_    float32
}

// NewPointLight creates a point light. Defaults: white, intensity 1, range 0 (no cutoff).
func NewPointLight(opts ...LightOption) *PointLight {
	l := &PointLight{
		node:      *NewNode(),
		color:     White,
		intensity: 1,
	}
	l.node.SetName("PointLight")
	l.node.SetUserData(l)
	for _, opt := range opts {
		opt.applyPointLight(l)
	}
	return l
}

// LightNode returns the embedded Node for scene graph placement.
func (l *PointLight) LightNode() *Node { return &l.node }

// LightType returns LightKindPoint.
func (l *PointLight) LightType() LightKind { return LightKindPoint }

// LightColor returns the point light color.
func (l *PointLight) LightColor() Color { return l.color }

// LightIntensity returns the point light intensity.
func (l *PointLight) LightIntensity() float32 { return l.intensity }

// Color returns the point light color.
func (l *PointLight) Color() Color { return l.color }

// SetColor sets the point light color.
func (l *PointLight) SetColor(c Color) { l.color = c }

// Intensity returns the point light intensity.
func (l *PointLight) Intensity() float32 { return l.intensity }

// SetIntensity sets the point light intensity.
func (l *PointLight) SetIntensity(i float32) { l.intensity = i }

// Range returns the attenuation range (0 = no hard cutoff).
func (l *PointLight) Range() float32 { return l.range_ }

// SetRange sets the attenuation range (0 = no hard cutoff).
func (l *PointLight) SetRange(r float32) { l.range_ = r }

// Position returns the world-space light position.
func (l *PointLight) Position() Vec3 { return l.node.WorldPosition() }

// LightUniform returns the GPU-side representation. Direction stores world position.
func (l *PointLight) LightUniform() LightUniform {
	p := l.Position()
	return LightUniform{
		Direction: [3]float32{p.X, p.Y, p.Z},
		Kind:      uint32(LightKindPoint),
		Color:     [3]float32{l.color.R, l.color.G, l.color.B},
		Intensity: l.intensity,
		Range:     l.range_,
	}
}
