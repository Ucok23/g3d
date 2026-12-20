//go:build !rust && !(js && wasm) && !android

package gltf

import "testing"

// A camera authored in the asset, looking at the triangle from +Z, should
// show the triangle when passed to the renderer.
func TestLoadedCameraRendersTheTriangle(t *testing.T) {
	bin := triangleBin()
	js := `{
 "asset":{"version":"2.0"},
 "scene":0,"scenes":[{"nodes":[0,1]}],
 "nodes":[
   {"name":"tri","mesh":0},
   {"name":"eye","camera":0,"translation":[0.35,0.35,2]}
 ],
 "cameras":[{"type":"perspective","perspective":{"yfov":0.6,"znear":0.1,"zfar":100,"aspectRatio":1}}],
 "meshes":[{"primitives":[{"attributes":{"POSITION":0,"NORMAL":1},"indices":2,"material":0}]}],
 "materials":[{"extensions":{"KHR_materials_unlit":{}},"pbrMetallicRoughness":{"baseColorFactor":[1,0,0,1]}}],
 "accessors":[
  {"bufferView":0,"componentType":5126,"count":3,"type":"VEC3"},
  {"bufferView":1,"componentType":5126,"count":3,"type":"VEC3"},
  {"bufferView":2,"componentType":5123,"count":3,"type":"SCALAR"}],
 "bufferViews":[
  {"buffer":0,"byteOffset":0,"byteLength":36},
  {"buffer":0,"byteOffset":36,"byteLength":36},
  {"buffer":0,"byteOffset":72,"byteLength":6}],
 "buffers":[{"byteLength":80}]
}`
	m := mustParse(t, glb(js, bin))
	if len(m.Cameras) != 1 {
		t.Fatalf("cameras = %d, want 1", len(m.Cameras))
	}
	pixels := renderCamera(t, m, m.Cameras[0].View)
	center := px(pixels, 32, 32)
	if center[0] < 80 {
		t.Errorf("center pixel = %v, want the red triangle seen by the asset camera", center)
	}
	if px(pixels, 2, 2) != [3]byte{0, 0, 0} {
		t.Errorf("corner pixel = %v, want the black background", px(pixels, 2, 2))
	}
}
