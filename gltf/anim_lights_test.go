package gltf

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/gogpu/g3d"
)

func TestAnimationTranslatesNode(t *testing.T) {
	// Node 0 empty parent; node 1 mesh child animated in translation.
	// times: 0, 1 → positions (0,0,0) and (2,0,0)
	bin := append(f32s(0, 1), f32s(0, 0, 0, 2, 0, 0)...)
	bin = append(bin, f32s(0, 0, 0, 1, 0, 0, 0, 1, 0)...) // triangle positions
	bin = append(bin, pad4(u16s(0, 1, 2))...)
	js := `{"asset":{"version":"2.0"},"scenes":[{"nodes":[0]}],
	"nodes":[{"children":[1],"name":"root"},{"mesh":0,"name":"leaf"}],
	"meshes":[{"primitives":[{"attributes":{"POSITION":2},"indices":3}]}],
	"animations":[{"name":"move","samplers":[{"input":0,"output":1,"interpolation":"LINEAR"}],
	  "channels":[{"sampler":0,"target":{"node":1,"path":"translation"}}]}],
	"accessors":[
	  {"bufferView":0,"componentType":5126,"count":2,"type":"SCALAR"},
	  {"bufferView":1,"componentType":5126,"count":2,"type":"VEC3"},
	  {"bufferView":2,"componentType":5126,"count":3,"type":"VEC3"},
	  {"bufferView":3,"componentType":5123,"count":3,"type":"SCALAR"}],
	"bufferViews":[
	  {"buffer":0,"byteLength":8},
	  {"buffer":0,"byteOffset":8,"byteLength":24},
	  {"buffer":0,"byteOffset":32,"byteLength":36},
	  {"buffer":0,"byteOffset":68,"byteLength":6}],
	"buffers":[{"byteLength":%d}]}`
	m := mustParse(t, glb(fmt.Sprintf(js, len(bin)), bin))
	if m.AnimationCount() != 1 || m.AnimationAt(0).Name != "move" {
		t.Fatalf("animations = %d name %v", m.AnimationCount(), m.AnimationAt(0))
	}
	if !m.Play(0) {
		t.Fatal("Play failed")
	}
	leaf := m.Root.Children()[0].Children()[0]
	m.SetTime(0)
	if p := leaf.Position; !near(p.X, 0) || !near(p.Y, 0) || !near(p.Z, 0) {
		t.Errorf("t=0 position = %v", p)
	}
	m.SetTime(1)
	if p := leaf.Position; !near(p.X, 2) || !near(p.Y, 0) || !near(p.Z, 0) {
		t.Errorf("t=1 position = %v", p)
	}
	m.SetTime(0.5)
	if p := leaf.Position; !near(p.X, 1) {
		t.Errorf("t=0.5 position.X = %v, want 1", p.X)
	}
	m.SetLoop(true)
	m.SetTime(0)
	m.Advance(1.5) // wraps past duration 1 → 0.5
	if !near(float32(m.Time()), 0.5) {
		t.Errorf("looped time = %v, want 0.5", m.Time())
	}
}

func TestKHRLightsPunctualPoint(t *testing.T) {
	js := `{
	  "asset":{"version":"2.0"},
	  "extensionsUsed":["KHR_lights_punctual"],
	  "extensions":{"KHR_lights_punctual":{"lights":[
	    {"type":"point","color":[1,0,0],"intensity":2,"range":5},
	    {"type":"directional","color":[0,1,0],"intensity":0.5},
	    {"type":"spot","color":[0,0,1],"intensity":1,"range":8,
	      "spot":{"innerConeAngle":0.1,"outerConeAngle":0.5}}
	  ]}},
	  "scenes":[{"nodes":[0,1,2]}],
	  "nodes":[
	    {"extensions":{"KHR_lights_punctual":{"light":0}},"translation":[1,2,3]},
	    {"extensions":{"KHR_lights_punctual":{"light":1}}},
	    {"extensions":{"KHR_lights_punctual":{"light":2}}}
	  ]
	}`
	m := mustParse(t, glb(js, nil))
	kids := m.Root.Children()
	if len(kids) != 3 {
		t.Fatalf("children = %d", len(kids))
	}
	pl, ok := kids[0].UserData().(*g3d.PointLight)
	if !ok {
		t.Fatalf("node0 UserData = %T, want *PointLight", kids[0].UserData())
	}
	if pl.Range() != 5 || pl.Intensity() != 2 {
		t.Errorf("point range/intensity = %v/%v", pl.Range(), pl.Intensity())
	}
	if p := pl.LightNode().Position; !near(p.X, 1) || !near(p.Y, 2) || !near(p.Z, 3) {
		t.Errorf("point position = %v", p)
	}
	if _, ok := kids[1].UserData().(*g3d.DirectionalLight); !ok {
		t.Fatalf("node1 = %T, want *DirectionalLight", kids[1].UserData())
	}
	sl, ok := kids[2].UserData().(*g3d.SpotLight)
	if !ok {
		t.Fatalf("node2 = %T, want *SpotLight", kids[2].UserData())
	}
	if sl.Range() != 8 || math.Abs(float64(sl.OuterCone()-0.5)) > 1e-5 {
		t.Errorf("spot range/outer = %v/%v", sl.Range(), sl.OuterCone())
	}
	for _, w := range m.Warnings {
		if strings.Contains(w, "KHR_lights_punctual") && strings.Contains(w, "ignored") {
			t.Errorf("unexpected warning: %v", m.Warnings)
		}
	}
}

func TestRuntimeSkinFollowsJoint(t *testing.T) {
	// One joint at identity, IBM identity, three verts at (1,0,0) fully weighted to joint 0.
	// After moving the joint by +2 on X, skinned verts should be near (3,0,0).
	bin := f32s(1, 0, 0, 1, 0, 0, 1, 0, 0) // POSITION ×3
	bin = append(bin, f32s(0, 1, 0, 0, 1, 0, 0, 1, 0)...) // NORMAL ×3
	bin = append(bin, []byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}...) // JOINTS_0
	bin = append(bin, f32s(1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0)...) // WEIGHTS_0
	bin = append(bin, f32s( // IBM identity
		1, 0, 0, 0,
		0, 1, 0, 0,
		0, 0, 1, 0,
		0, 0, 0, 1,
	)...)
	bin = append(bin, pad4(u16s(0, 1, 2))...)
	js := `{"asset":{"version":"2.0"},"scenes":[{"nodes":[0]}],
	"nodes":[{"mesh":0,"skin":0,"children":[1]},{"translation":[0,0,0],"name":"joint"}],
	"meshes":[{"primitives":[{"attributes":{"POSITION":0,"NORMAL":1,"JOINTS_0":2,"WEIGHTS_0":3},"indices":5}]}],
	"skins":[{"joints":[1],"inverseBindMatrices":4}],
	"accessors":[
	  {"bufferView":0,"componentType":5126,"count":3,"type":"VEC3"},
	  {"bufferView":1,"componentType":5126,"count":3,"type":"VEC3"},
	  {"bufferView":2,"componentType":5121,"count":3,"type":"VEC4"},
	  {"bufferView":3,"componentType":5126,"count":3,"type":"VEC4"},
	  {"bufferView":4,"componentType":5126,"count":1,"type":"MAT4"},
	  {"bufferView":5,"componentType":5123,"count":3,"type":"SCALAR"}],
	"bufferViews":[
	  {"buffer":0,"byteLength":36},
	  {"buffer":0,"byteOffset":36,"byteLength":36},
	  {"buffer":0,"byteOffset":72,"byteLength":12},
	  {"buffer":0,"byteOffset":84,"byteLength":48},
	  {"buffer":0,"byteOffset":132,"byteLength":64},
	  {"buffer":0,"byteOffset":196,"byteLength":6}],
	"buffers":[{"byteLength":%d}]}`
	m := mustParse(t, glb(fmt.Sprintf(js, len(bin)), bin))
	if len(m.skins) != 1 {
		t.Fatalf("skins = %d", len(m.skins))
	}
	mesh := firstMesh(&m.Root.Node)
	v := mesh.Geometry().Vertices()
	if !near(v[0], 1) || !near(v[1], 0) || !near(v[2], 0) {
		t.Errorf("rest skinned vertex = %v, want (1,0,0)", v[0:3])
	}
	var joint *g3d.Node
	for _, c := range m.Root.Children()[0].Children() {
		if c.Name() == "joint" {
			joint = c
			break
		}
	}
	if joint == nil {
		t.Fatal("joint node not found")
	}
	joint.SetPosition(g3d.Vec3{X: 2})
	m.skins[0].apply()
	v = mesh.Geometry().Vertices()
	if !near(v[0], 3) || !near(v[1], 0) || !near(v[2], 0) {
		t.Errorf("after joint move vertex = %v, want (3,0,0)", v[0:3])
	}
	bg := mesh.Geometry().(*g3d.BufferGeometry)
	if bg.Revision() == 0 {
		t.Error("expected Revision bump after re-skin")
	}
}
