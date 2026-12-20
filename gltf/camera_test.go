package gltf

import (
	"math"
	"testing"

	"github.com/gogpu/g3d"
)

func TestPerspectiveCameraFromGLTF(t *testing.T) {
	js := `{"asset":{"version":"2.0"},"scene":0,"scenes":[{"nodes":[0]}],
	"nodes":[{"name":"eye","camera":0,"translation":[1,2,3]}],
	"cameras":[{"name":"shot","type":"perspective","perspective":{"yfov":1.0,"znear":0.1,"zfar":50,"aspectRatio":1.5}}]}`
	m := mustParse(t, []byte(js))
	if len(m.Cameras) != 1 {
		t.Fatalf("cameras = %d, want 1", len(m.Cameras))
	}
	cam := m.Cameras[0]
	if cam.Name != "shot" {
		t.Errorf("name = %q, want shot", cam.Name)
	}
	if cam.AspectFromViewport {
		t.Error("aspectRatio was specified")
	}
	p, ok := cam.View.(*g3d.PerspectiveCamera)
	if !ok {
		t.Fatalf("view type %T, want PerspectiveCamera", cam.View)
	}
	wantFOV := float32(180 / math.Pi)
	if math.Abs(float64(p.FOV()-wantFOV)) > 1e-3 {
		t.Errorf("FOV = %v, want %v degrees", p.FOV(), wantFOV)
	}
	if p.Aspect() != 1.5 || p.Near() != 0.1 || p.Far() != 50 {
		t.Errorf("aspect/near/far = %v %v %v", p.Aspect(), p.Near(), p.Far())
	}
	pos := p.CameraNode().WorldPosition()
	if pos.X != 1 || pos.Y != 2 || pos.Z != 3 {
		t.Errorf("camera position = %+v, want (1,2,3)", pos)
	}
	for _, w := range m.Warnings {
		if w == "cameras are ignored" {
			t.Errorf("unexpected warning %q", w)
		}
	}
}

func TestPerspectiveCameraInfiniteFarAndViewportAspect(t *testing.T) {
	js := `{"asset":{"version":"2.0"},"scenes":[{"nodes":[0]}],
	"nodes":[{"camera":0}],
	"cameras":[{"type":"perspective","perspective":{"yfov":0.8,"znear":0.25}}]}`
	m := mustParse(t, []byte(js))
	if len(m.Cameras) != 1 {
		t.Fatalf("cameras = %d, want 1", len(m.Cameras))
	}
	cam := m.Cameras[0]
	if !cam.AspectFromViewport {
		t.Fatal("omitted aspectRatio should use the viewport")
	}
	p := cam.View.(*g3d.PerspectiveCamera)
	if !p.InfiniteFar() || !math.IsInf(float64(p.Far()), 1) {
		t.Errorf("far = %v, want +Inf", p.Far())
	}
	m.ApplyViewportAspect(16.0 / 9.0)
	if math.Abs(float64(p.Aspect()-16.0/9.0)) > 1e-5 {
		t.Errorf("aspect = %v, want 16/9", p.Aspect())
	}
}

func TestOrthographicCameraFromGLTF(t *testing.T) {
	js := `{"asset":{"version":"2.0"},"scenes":[{"nodes":[0]}],
	"nodes":[{"camera":0}],
	"cameras":[{"type":"orthographic","orthographic":{"xmag":2,"ymag":1,"znear":0.5,"zfar":20}}]}`
	m := mustParse(t, []byte(js))
	if len(m.Cameras) != 1 {
		t.Fatalf("cameras = %d, want 1", len(m.Cameras))
	}
	o, ok := m.Cameras[0].View.(*g3d.OrthographicCamera)
	if !ok {
		t.Fatalf("view type %T, want OrthographicCamera", m.Cameras[0].View)
	}
	if o.Left() != -2 || o.Right() != 2 || o.Bottom() != -1 || o.Top() != 1 {
		t.Errorf("bounds = %v %v %v %v, want -2 2 -1 1", o.Left(), o.Right(), o.Bottom(), o.Top())
	}
	if o.Near() != 0.5 || o.Far() != 20 {
		t.Errorf("clip = %v %v, want 0.5 20", o.Near(), o.Far())
	}
}

func TestCameraIgnoresNodeScale(t *testing.T) {
	js := `{"asset":{"version":"2.0"},"scenes":[{"nodes":[0]}],
	"nodes":[{"camera":0,"translation":[0,0,4],"scale":[3,3,3]}],
	"cameras":[{"type":"perspective","perspective":{"yfov":0.7,"znear":0.1,"zfar":10,"aspectRatio":1}}]}`
	m := mustParse(t, []byte(js))
	view := m.Cameras[0].View.ViewMatrix()
	// Looking down -Z from z=4: view translation is (0,0,-4) when scale is ignored.
	if math.Abs(float64(view[14]+4)) > 1e-4 {
		t.Errorf("view translation z = %v, want -4 (scale ignored)", view[14])
	}
	scale := m.Cameras[0].View.CameraNode().Scale
	if scale.X != 1 || scale.Y != 1 || scale.Z != 1 {
		t.Errorf("camera scale = %+v, want 1", scale)
	}
}

func TestCameraFollowsAnimatedNode(t *testing.T) {
	bin := append(f32s(0, 1), f32s(0, 0, 2, 0, 0, 5)...)
	js := `{"asset":{"version":"2.0"},"scenes":[{"nodes":[0]}],
	"nodes":[{"camera":0,"translation":[0,0,2]}],
	"cameras":[{"type":"perspective","perspective":{"yfov":0.7,"znear":0.1,"zfar":20,"aspectRatio":1}}],
	"animations":[{"name":"dolly","samplers":[{"input":0,"output":1}],
	  "channels":[{"sampler":0,"target":{"node":0,"path":"translation"}}]}],
	"accessors":[
	  {"bufferView":0,"componentType":5126,"count":2,"type":"SCALAR"},
	  {"bufferView":1,"componentType":5126,"count":2,"type":"VEC3"}],
	"bufferViews":[
	  {"buffer":0,"byteLength":8},
	  {"buffer":0,"byteOffset":8,"byteLength":24}],
	"buffers":[{"byteLength":32}]}`
	m := mustParse(t, glb(js, bin))
	if !m.Play(0) {
		t.Fatal("Play failed")
	}
	m.SetTime(1)
	pos := m.Cameras[0].View.CameraNode().WorldPosition()
	if math.Abs(float64(pos.Z-5)) > 1e-4 {
		t.Errorf("camera z = %v, want 5 after animation", pos.Z)
	}
}

func TestMissingCameraIsWarned(t *testing.T) {
	js := `{"asset":{"version":"2.0"},"scenes":[{"nodes":[0]}],
	"nodes":[{"camera":3}],
	"cameras":[{"type":"perspective","perspective":{"yfov":0.7,"znear":0.1}}]}`
	m := mustParse(t, []byte(js))
	if len(m.Cameras) != 0 {
		t.Fatalf("cameras = %d, want 0", len(m.Cameras))
	}
	found := false
	for _, w := range m.Warnings {
		if w == "camera index 3 is out of range" {
			found = true
		}
	}
	if !found {
		t.Errorf("warnings = %v, want out-of-range camera", m.Warnings)
	}
}
