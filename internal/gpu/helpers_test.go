package gpu

import (
	"testing"

	"github.com/gogpu/gputypes"
)

func TestOpaqueDepthStencilFormat(t *testing.T) {
	ds := OpaqueDepthStencil(gputypes.TextureFormatDepth24Plus)
	if ds.Format != gputypes.TextureFormatDepth24Plus {
		t.Errorf("Format = %v, want Depth24Plus", ds.Format)
	}
}

func TestOpaqueDepthStencilWriteEnabled(t *testing.T) {
	ds := OpaqueDepthStencil(gputypes.TextureFormatDepth24Plus)
	if !ds.DepthWriteEnabled {
		t.Error("DepthWriteEnabled should be true for opaque rendering")
	}
}

func TestOpaqueDepthStencilCompare(t *testing.T) {
	ds := OpaqueDepthStencil(gputypes.TextureFormatDepth24Plus)
	if ds.DepthCompare != gputypes.CompareFunctionLess {
		t.Errorf("DepthCompare = %v, want Less", ds.DepthCompare)
	}
}

func TestOpaqueDepthStencilNoStencilWrite(t *testing.T) {
	ds := OpaqueDepthStencil(gputypes.TextureFormatDepth24Plus)
	if ds.StencilWriteMask != 0 {
		t.Errorf("StencilWriteMask = %x, want 0 (no stencil in Phase 1)", ds.StencilWriteMask)
	}
}

func TestTransparentDepthStencil(t *testing.T) {
	ds := TransparentDepthStencil(gputypes.TextureFormatDepth24Plus)
	if ds.DepthWriteEnabled {
		t.Error("DepthWriteEnabled should be false for blended draws")
	}
	if ds.DepthCompare != gputypes.CompareFunctionLess {
		t.Errorf("DepthCompare = %v, want Less", ds.DepthCompare)
	}
	opaque := OpaqueDepthStencil(gputypes.TextureFormatDepth24Plus)
	if !opaque.DepthWriteEnabled {
		t.Error("OpaqueDepthStencil should still write depth")
	}
}

func TestDefaultPrimitiveCullBack(t *testing.T) {
	ps := DefaultPrimitive(false)
	if ps.CullMode != gputypes.CullModeBack {
		t.Errorf("CullMode = %v, want CullModeBack", ps.CullMode)
	}
	if ps.Topology != gputypes.PrimitiveTopologyTriangleList {
		t.Errorf("Topology = %v, want TriangleList", ps.Topology)
	}
}

func TestDefaultPrimitiveDoubleSided(t *testing.T) {
	ps := DefaultPrimitive(true)
	if ps.CullMode != gputypes.CullModeNone {
		t.Errorf("CullMode = %v, want CullModeNone for double-sided", ps.CullMode)
	}
}

func TestNoMultisample(t *testing.T) {
	ms := NoMultisample()
	if ms.Count != 1 {
		t.Errorf("Count = %d, want 1 (no MSAA)", ms.Count)
	}
	if ms.Mask != 0xFFFFFFFF {
		t.Errorf("Mask = %x, want 0xFFFFFFFF", ms.Mask)
	}
}

func TestStandardVertexLayoutStride(t *testing.T) {
	vbl := StandardVertexLayout()
	if len(vbl) != 1 {
		t.Fatalf("expected 1 vertex buffer layout, got %d", len(vbl))
	}
	if vbl[0].ArrayStride != 64 {
		t.Errorf("ArrayStride = %d, want 64", vbl[0].ArrayStride)
	}
}

func TestStandardVertexLayoutAttributes(t *testing.T) {
	vbl := StandardVertexLayout()
	attrs := vbl[0].Attributes
	if len(attrs) != 5 {
		t.Fatalf("expected 5 attributes, got %d", len(attrs))
	}

	// Position: vec3, offset 0, location 0.
	if attrs[0].Format != gputypes.VertexFormatFloat32x3 {
		t.Errorf("position format = %v, want Float32x3", attrs[0].Format)
	}
	if attrs[0].Offset != 0 {
		t.Errorf("position offset = %d, want 0", attrs[0].Offset)
	}
	if attrs[0].ShaderLocation != 0 {
		t.Errorf("position location = %d, want 0", attrs[0].ShaderLocation)
	}

	// Normal: vec3, offset 12, location 1.
	if attrs[1].Format != gputypes.VertexFormatFloat32x3 {
		t.Errorf("normal format = %v, want Float32x3", attrs[1].Format)
	}
	if attrs[1].Offset != 12 {
		t.Errorf("normal offset = %d, want 12", attrs[1].Offset)
	}
	if attrs[1].ShaderLocation != 1 {
		t.Errorf("normal location = %d, want 1", attrs[1].ShaderLocation)
	}

	// UV: vec2, offset 24, location 2.
	if attrs[2].Format != gputypes.VertexFormatFloat32x2 {
		t.Errorf("uv format = %v, want Float32x2", attrs[2].Format)
	}
	if attrs[2].Offset != 24 {
		t.Errorf("uv offset = %d, want 24", attrs[2].Offset)
	}
	if attrs[2].ShaderLocation != 2 {
		t.Errorf("uv location = %d, want 2", attrs[2].ShaderLocation)
	}

	// Tangent: vec4, offset 32, location 3.
	if attrs[3].Format != gputypes.VertexFormatFloat32x4 {
		t.Errorf("tangent format = %v, want Float32x4", attrs[3].Format)
	}
	if attrs[3].Offset != 32 {
		t.Errorf("tangent offset = %d, want 32", attrs[3].Offset)
	}
	if attrs[3].ShaderLocation != 3 {
		t.Errorf("tangent location = %d, want 3", attrs[3].ShaderLocation)
	}

	// Color: vec4, offset 48, location 4.
	if attrs[4].Format != gputypes.VertexFormatFloat32x4 {
		t.Errorf("color format = %v, want Float32x4", attrs[4].Format)
	}
	if attrs[4].Offset != 48 {
		t.Errorf("color offset = %d, want 48", attrs[4].Offset)
	}
	if attrs[4].ShaderLocation != 4 {
		t.Errorf("color location = %d, want 4", attrs[4].ShaderLocation)
	}
}

func TestShaderEntryPoints(t *testing.T) {
	if shaderEntryVS != "vs_main" {
		t.Errorf("shaderEntryVS = %q, want %q", shaderEntryVS, "vs_main")
	}
	if shaderEntryFS != "fs_main" {
		t.Errorf("shaderEntryFS = %q, want %q", shaderEntryFS, "fs_main")
	}
}
