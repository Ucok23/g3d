//go:build !rust && !(js && wasm) && !android

package g3d

import (
	"math"
	"testing"

	"github.com/gogpu/gputypes"
)

func TestNewEnvironmentFromLatLongBuildsMips(t *testing.T) {
	const w, h = 64, 32
	rgba := make([]byte, w*h*4)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := (y*w + x) * 4
			// Bright strip near +Y (top rows) so irradiance should prefer up.
			if y < h/4 {
				rgba[i+0], rgba[i+1], rgba[i+2], rgba[i+3] = 255, 240, 220, 255
			} else {
				rgba[i+0], rgba[i+1], rgba[i+2], rgba[i+3] = 40, 50, 70, 255
			}
		}
	}
	env, err := NewEnvironmentFromLatLong(w, h, rgba, WithEnvironmentIntensity(1.25))
	if err != nil {
		t.Fatalf("NewEnvironmentFromLatLong: %v", err)
	}
	if env.Intensity() != 1.25 {
		t.Errorf("intensity = %v, want 1.25", env.Intensity())
	}
	if env.SpecularMipCount() < 2 {
		t.Fatalf("expected roughness mips, got %d", env.SpecularMipCount())
	}
	sw, sh := env.SpecularSize()
	if sw < 1 || sh < 1 {
		t.Fatalf("bad specular size %dx%d", sw, sh)
	}
	iw, ih := env.IrradianceSize()
	if iw < 1 || ih < 1 || len(env.irradiance) != iw*ih*4 {
		t.Fatalf("bad irradiance %dx%d len=%d", iw, ih, len(env.irradiance))
	}
}

func TestNewStudioEnvironmentAndBind(t *testing.T) {
	env := NewStudioEnvironment(32)
	if env.SpecularMipCount() < 2 {
		t.Fatalf("studio probe mips = %d", env.SpecularMipCount())
	}

	const size uint32 = 64
	provider := newSoftwareProvider(t, gputypes.TextureFormatRGBA8Unorm)
	r, err := NewRenderer(provider)
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	defer r.Release()
	r.SetColorManagement(ColorManagementSRGB)
	r.SetShadingModel(ShadingGGX)
	r.SetEnvironment(env)
	r.SetSize(size, size)

	scene := NewScene()
	scene.SetBackground(Black)
	amb := NewNode()
	amb.SetUserData(NewAmbientLight(WithLightColor(White), WithLightIntensity(0.8)))
	scene.Add(amb)
	ball := NewMesh(NewSphereGeometry(1, WithSegments(24, 16)), NewStandardMaterial(
		WithColor(RGB(0.9, 0.9, 0.9)), WithMetallic(1), WithRoughness(0.05),
	))
	scene.Add(ball.MeshNode())
	cam := NewPerspectiveCamera(45, 1, 0.1, 50)
	cam.CameraNode().SetPosition(Vec3{Z: 3})
	cam.CameraNode().LookAt(Vec3{})
	px := renderSoftwareRGBA8(t, provider, r, scene, cam, size)
	c := pixelAt(px, size, size/2, size/2)
	if int(c[0])+int(c[1])+int(c[2]) < 30 {
		t.Errorf("metal ball under studio env probe should not be near-black: %v", c)
	}
	if r.Environment() != env {
		t.Error("Environment() did not round-trip")
	}
	r.SetEnvironment(nil)
	if r.Environment() != nil {
		t.Error("SetEnvironment(nil) should clear")
	}
}

func TestLatLongCubeRoundTripDirection(t *testing.T) {
	dirs := [][3]float32{
		{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1},
		{0.5, 0.5, 0.5},
	}
	for _, d := range dirs {
		u, v := dirToLatLongUV(d[0], d[1], d[2])
		x, y, z := latLongUVToDir(u, v)
		nIn := float32(math.Sqrt(float64(d[0]*d[0] + d[1]*d[1] + d[2]*d[2])))
		nOut := float32(math.Sqrt(float64(x*x + y*y + z*z)))
		cos := (d[0]*x + d[1]*y + d[2]*z) / (nIn * nOut)
		if cos < 0.995 {
			t.Errorf("dir round-trip poor: in=%v uv=(%v,%v) out=(%v,%v,%v) cos=%v", d, u, v, x, y, z, cos)
		}
	}
}

func TestClearcoatBrightensDielectricAmbient(t *testing.T) {
	const size uint32 = 64
	render := func(clearcoat float32) [4]byte {
		provider := newSoftwareProvider(t, gputypes.TextureFormatRGBA8Unorm)
		r, err := NewRenderer(provider)
		if err != nil {
			t.Fatalf("NewRenderer: %v", err)
		}
		defer r.Release()
		r.SetColorManagement(ColorManagementSRGB)
		r.SetShadingModel(ShadingGGX)
		r.SetSize(size, size)
		scene := NewScene()
		scene.SetBackground(Black)
		amb := NewNode()
		amb.SetUserData(NewAmbientLight(WithLightColor(White), WithLightIntensity(0.7)))
		scene.Add(amb)
		mat := NewStandardMaterial(
			WithColor(RGB(0.15, 0.15, 0.15)),
			WithRoughness(0.35),
			WithClearcoat(clearcoat),
			WithClearcoatRoughness(0.05),
		)
		ball := NewMesh(NewSphereGeometry(1, WithSegments(24, 16)), mat)
		scene.Add(ball.MeshNode())
		cam := NewPerspectiveCamera(45, 1, 0.1, 50)
		cam.CameraNode().SetPosition(Vec3{Z: 3})
		cam.CameraNode().LookAt(Vec3{})
		return pixelAt(renderSoftwareRGBA8(t, provider, r, scene, cam, size), size, size/2, size/2)
	}
	off, on := render(0), render(1)
	t.Logf("clearcoat off=%v on=%v", off, on)
	if int(on[0]) < int(off[0])+8 {
		t.Errorf("clearcoat should brighten grazing/specular response: off=%d on=%d", off[0], on[0])
	}
}
