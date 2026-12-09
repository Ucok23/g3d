package gpu

import (
	"encoding/binary"
	"math"
)

// Uniform buffer sizes must match WGSL struct layouts byte-for-byte.
const (
	// FrameUniformsSize is the byte size of the FrameUniforms struct (464 bytes).
	FrameUniformsSize = 464

	// ShadowFrameUniformsSize is the byte size of ShadowFrameUniforms (64 bytes, 1 mat4x4).
	ShadowFrameUniformsSize = 64

	// ObjectUniformsSize is the byte size of the ObjectUniforms struct (128 bytes).
	ObjectUniformsSize = 128

	// MaxLights is the maximum number of lights per frame (matches WGSL array size).
	MaxLights = 4

	// LightDataSize is the byte size of one LightData (64 bytes).
	LightDataSize = 64
)

// LightData is the GPU-side representation of a single light source.
// Layout matches the WGSL LightData struct (64 bytes, 16-byte aligned).
//
//	offset  0: Direction [3]float32 — direction (directional) or position (point/spot)
//	offset 12: LightType uint32
//	offset 16: Color     [3]float32
//	offset 28: Intensity float32
//	offset 32: Axis      [3]float32 — spot cone axis
//	offset 44: Range     float32
//	offset 48: InnerCos  float32
//	offset 52: OuterCos  float32
//	offset 56: pad       [2]float32
type LightData struct {
	Direction [3]float32
	LightType uint32
	Color     [3]float32
	Intensity float32
	Axis      [3]float32
	Range     float32
	InnerCos  float32
	OuterCos  float32
	Pad       [2]float32
}

// FrameUniformsData holds per-frame data for GPU upload. Layout matches the
// WGSL FrameUniforms struct (464 bytes total).
//
//	offset   0: ViewProjection      [16]float32 (64 bytes)
//	offset  64: CameraPosition      [4]float32  (16 bytes — vec4, NOT vec3!)
//	offset  80: Lights              [4]LightData (256 bytes — 4 x 64)
//	offset 336: LightCount          uint32       (4 bytes)
//	offset 340: Flags               uint32       (4 bytes)
//	offset 344: Exposure            float32      (4 bytes)
//	offset 348: EnvIntensity        float32      (4 bytes)
//	offset 352: LightViewProjection [16]float32  (64 bytes)
//	offset 416: ShadowParams        [4]float32   (16 bytes)
//	offset 432: ShadowSoft          [4]float32   (16 bytes)
//	offset 448: Ground              [4]float32   (16 bytes)
type FrameUniformsData struct {
	ViewProjection      [16]float32
	CameraPosition      [4]float32
	Lights              [MaxLights]LightData
	LightCount          uint32
	Flags               uint32
	Exposure            float32
	EnvIntensity        float32
	LightViewProjection [16]float32
	ShadowParams        [4]float32
	ShadowSoft          [4]float32
	Ground              [4]float32
}

// ObjectUniformsData holds per-object data for GPU upload. Layout matches
// the WGSL ObjectUniforms struct (128 bytes total).
//
//	offset  0: Model       [16]float32 (64 bytes)
//	offset 64: NormalModel  [16]float32 (64 bytes)
type ObjectUniformsData struct {
	Model       [16]float32
	NormalModel [16]float32
}

// PackFrameUniforms encodes FrameUniformsData as FrameUniformsSize bytes in little-endian
// format for GPU upload.
func PackFrameUniforms(data *FrameUniformsData) []byte {
	buf := make([]byte, FrameUniformsSize)
	off := 0

	// ViewProjection: 64 bytes (16 x float32)
	for i := 0; i < 16; i++ {
		binary.LittleEndian.PutUint32(buf[off:off+4], math.Float32bits(data.ViewProjection[i]))
		off += 4
	}

	// CameraPosition: 16 bytes (4 x float32, vec4)
	for i := 0; i < 4; i++ {
		binary.LittleEndian.PutUint32(buf[off:off+4], math.Float32bits(data.CameraPosition[i]))
		off += 4
	}

	// Lights: 256 bytes (4 x 64 bytes)
	for i := 0; i < MaxLights; i++ {
		light := &data.Lights[i]
		for j := 0; j < 3; j++ {
			binary.LittleEndian.PutUint32(buf[off:off+4], math.Float32bits(light.Direction[j]))
			off += 4
		}
		binary.LittleEndian.PutUint32(buf[off:off+4], light.LightType)
		off += 4
		for j := 0; j < 3; j++ {
			binary.LittleEndian.PutUint32(buf[off:off+4], math.Float32bits(light.Color[j]))
			off += 4
		}
		binary.LittleEndian.PutUint32(buf[off:off+4], math.Float32bits(light.Intensity))
		off += 4
		for j := 0; j < 3; j++ {
			binary.LittleEndian.PutUint32(buf[off:off+4], math.Float32bits(light.Axis[j]))
			off += 4
		}
		binary.LittleEndian.PutUint32(buf[off:off+4], math.Float32bits(light.Range))
		off += 4
		binary.LittleEndian.PutUint32(buf[off:off+4], math.Float32bits(light.InnerCos))
		off += 4
		binary.LittleEndian.PutUint32(buf[off:off+4], math.Float32bits(light.OuterCos))
		off += 4
		binary.LittleEndian.PutUint32(buf[off:off+4], math.Float32bits(light.Pad[0]))
		off += 4
		binary.LittleEndian.PutUint32(buf[off:off+4], math.Float32bits(light.Pad[1]))
		off += 4
	}

	// LightCount / Flags / Exposure / EnvIntensity at 336..352
	binary.LittleEndian.PutUint32(buf[336:340], data.LightCount)
	binary.LittleEndian.PutUint32(buf[340:344], data.Flags)
	binary.LittleEndian.PutUint32(buf[344:348], math.Float32bits(data.Exposure))
	binary.LittleEndian.PutUint32(buf[348:352], math.Float32bits(data.EnvIntensity))

	// LightViewProjection: 64 bytes at [352:416]
	off = 352
	for i := 0; i < 16; i++ {
		binary.LittleEndian.PutUint32(buf[off:off+4], math.Float32bits(data.LightViewProjection[i]))
		off += 4
	}
	// ShadowParams: 16 bytes at [416:432]
	for i := 0; i < 4; i++ {
		binary.LittleEndian.PutUint32(buf[off:off+4], math.Float32bits(data.ShadowParams[i]))
		off += 4
	}
	// ShadowSoft: 16 bytes at [432:448]
	for i := 0; i < 4; i++ {
		binary.LittleEndian.PutUint32(buf[off:off+4], math.Float32bits(data.ShadowSoft[i]))
		off += 4
	}
	// Ground: 16 bytes at [448:464]
	for i := 0; i < 4; i++ {
		binary.LittleEndian.PutUint32(buf[off:off+4], math.Float32bits(data.Ground[i]))
		off += 4
	}

	return buf
}

// PackMat4 encodes a single 4x4 matrix as 64 little-endian bytes.
func PackMat4(m [16]float32) []byte {
	buf := make([]byte, ShadowFrameUniformsSize)
	for i := 0; i < 16; i++ {
		binary.LittleEndian.PutUint32(buf[i*4:(i+1)*4], math.Float32bits(m[i]))
	}
	return buf
}

// PackObjectUniforms encodes ObjectUniformsData as 128 bytes in little-endian
// format for GPU upload.
func PackObjectUniforms(data *ObjectUniformsData) []byte {
	buf := make([]byte, ObjectUniformsSize)
	off := 0

	// Model: 64 bytes
	for i := 0; i < 16; i++ {
		binary.LittleEndian.PutUint32(buf[off:off+4], math.Float32bits(data.Model[i]))
		off += 4
	}

	// NormalModel: 64 bytes
	for i := 0; i < 16; i++ {
		binary.LittleEndian.PutUint32(buf[off:off+4], math.Float32bits(data.NormalModel[i]))
		off += 4
	}

	return buf
}
