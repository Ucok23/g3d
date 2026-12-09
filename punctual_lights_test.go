package g3d

import (
	"math"
	"testing"
)

func TestPointLightUniformUsesWorldPosition(t *testing.T) {
	l := NewPointLight(WithLightColor(RGB(1, 0.5, 0.25)), WithLightIntensity(2), WithLightRange(8))
	l.LightNode().SetPosition(Vec3{X: 1, Y: 2, Z: 3})
	u := l.LightUniform()
	if u.Kind != uint32(LightKindPoint) {
		t.Fatalf("Kind = %d, want Point", u.Kind)
	}
	if u.Direction != [3]float32{1, 2, 3} {
		t.Errorf("position slot = %v, want (1,2,3)", u.Direction)
	}
	if u.Range != 8 || u.Intensity != 2 {
		t.Errorf("Range/Intensity = %v/%v", u.Range, u.Intensity)
	}
}

func TestSpotLightUniformConeAndAxis(t *testing.T) {
	inner, outer := float32(math.Pi/12), float32(math.Pi/6)
	l := NewSpotLight(WithSpotAngles(inner, outer), WithLightRange(5))
	l.LightNode().SetPosition(Vec3{Y: 4})
	// Default forward (0,0,-1); no rotation.
	u := l.LightUniform()
	if u.Kind != uint32(LightKindSpot) {
		t.Fatalf("Kind = %d, want Spot", u.Kind)
	}
	if u.Direction != [3]float32{0, 4, 0} {
		t.Errorf("position = %v", u.Direction)
	}
	if !approxF(u.Axis[0], 0) || !approxF(u.Axis[1], 0) || !approxF(u.Axis[2], -1) {
		t.Errorf("axis = %v, want (0,0,-1)", u.Axis)
	}
	if !approxF(u.InnerCos, float32(math.Cos(float64(inner)))) || !approxF(u.OuterCos, float32(math.Cos(float64(outer)))) {
		t.Errorf("cone cos = %v/%v", u.InnerCos, u.OuterCos)
	}
	if u.Range != 5 {
		t.Errorf("Range = %v", u.Range)
	}
}

func TestPointAndSpotImplementLight(t *testing.T) {
	var _ Light = (*PointLight)(nil)
	var _ Light = (*SpotLight)(nil)
	var _ lightWithUniform = (*PointLight)(nil)
	var _ lightWithUniform = (*SpotLight)(nil)
}
