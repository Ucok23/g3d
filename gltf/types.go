package gltf

import "encoding/json"

// The JSON document of a glTF asset, only the parts the loader reads. Field names and defaults
// follow the glTF 2.0 specification.

type document struct {
	Asset              asset                      `json:"asset"`
	ExtensionsUsed     []string                   `json:"extensionsUsed"`
	ExtensionsRequired []string                   `json:"extensionsRequired"`
	Extensions         map[string]json.RawMessage `json:"extensions"`
	Scene              *int                       `json:"scene"`
	Scenes             []scene                    `json:"scenes"`
	Nodes              []node                     `json:"nodes"`
	Meshes             []mesh                     `json:"meshes"`
	Materials          []material                 `json:"materials"`
	Accessors          []accessor                 `json:"accessors"`
	BufferViews        []bufferView               `json:"bufferViews"`
	Buffers            []buffer                   `json:"buffers"`
	Cameras            []camera                   `json:"cameras"`
	Textures           []texture                  `json:"textures"`
	Images             []imageRef                 `json:"images"`
	Samplers           []sampler                  `json:"samplers"`
	Skins              []skin                     `json:"skins"`
	Animations         []animation                `json:"animations"`
}

type asset struct {
	Version    string `json:"version"`
	MinVersion string `json:"minVersion"`
}

// camera is a glTF camera. type selects perspective or orthographic.
type camera struct {
	Name         string        `json:"name"`
	Type         string        `json:"type"`
	Perspective  *perspective  `json:"perspective"`
	Orthographic *orthographic `json:"orthographic"`
}

type perspective struct {
	AspectRatio *float64 `json:"aspectRatio"`
	YFOV        float64  `json:"yfov"`
	ZFar        *float64 `json:"zfar"`
	ZNear       float64  `json:"znear"`
}

type orthographic struct {
	XMag  float64 `json:"xmag"`
	YMag  float64 `json:"ymag"`
	ZFar  float64 `json:"zfar"`
	ZNear float64 `json:"znear"`
}

type scene struct {
	Name  string `json:"name"`
	Nodes []int  `json:"nodes"`
}

type node struct {
	Name        string                     `json:"name"`
	Children    []int                      `json:"children"`
	Mesh        *int                       `json:"mesh"`
	Camera      *int                       `json:"camera"`
	Skin        *int                       `json:"skin"`
	Matrix      []float64                  `json:"matrix"`
	Translation []float64                  `json:"translation"`
	Rotation    []float64                  `json:"rotation"`
	Scale       []float64                  `json:"scale"`
	Extensions  map[string]json.RawMessage `json:"extensions"`
}

type animation struct {
	Name     string             `json:"name"`
	Channels []animationChannel `json:"channels"`
	Samplers []animationSampler `json:"samplers"`
}

type animationChannel struct {
	Sampler int                    `json:"sampler"`
	Target  animationChannelTarget `json:"target"`
}

type animationChannelTarget struct {
	Node *int   `json:"node"`
	Path string `json:"path"` // translation | rotation | scale | weights
}

type animationSampler struct {
	Input         int    `json:"input"`
	Output        int    `json:"output"`
	Interpolation string `json:"interpolation"` // LINEAR | STEP | CUBICSPLINE
}

type mesh struct {
	Name       string      `json:"name"`
	Primitives []primitive `json:"primitives"`
	Weights    []float64   `json:"weights"`
}

type primitive struct {
	Attributes map[string]int  `json:"attributes"`
	Indices    *int            `json:"indices"`
	Material   *int            `json:"material"`
	Mode       *int            `json:"mode"`
	Targets    json.RawMessage `json:"targets"`
}

// skin is a glTF skin: joint nodes plus inverse bind matrices.
type skin struct {
	Name                string `json:"name"`
	InverseBindMatrices *int   `json:"inverseBindMatrices"`
	Skeleton            *int   `json:"skeleton"`
	Joints              []int  `json:"joints"`
}

type material struct {
	Name             string                     `json:"name"`
	PBR              *pbr                       `json:"pbrMetallicRoughness"`
	NormalTexture    json.RawMessage            `json:"normalTexture"`
	OcclusionTexture json.RawMessage            `json:"occlusionTexture"`
	EmissiveTexture  json.RawMessage            `json:"emissiveTexture"`
	EmissiveFactor   []float64                  `json:"emissiveFactor"`
	AlphaMode        string                     `json:"alphaMode"`
	AlphaCutoff      *float64                   `json:"alphaCutoff"`
	DoubleSided      bool                       `json:"doubleSided"`
	Extensions       map[string]json.RawMessage `json:"extensions"`
}

type pbr struct {
	BaseColorFactor          []float64       `json:"baseColorFactor"`
	BaseColorTexture         json.RawMessage `json:"baseColorTexture"`
	MetallicFactor           *float64        `json:"metallicFactor"`
	RoughnessFactor          *float64        `json:"roughnessFactor"`
	MetallicRoughnessTexture json.RawMessage `json:"metallicRoughnessTexture"`
}

type accessor struct {
	BufferView    *int    `json:"bufferView"`
	ByteOffset    int     `json:"byteOffset"`
	ComponentType int     `json:"componentType"`
	Normalized    bool    `json:"normalized"`
	Count         int     `json:"count"`
	Type          string  `json:"type"`
	Sparse        *sparse `json:"sparse"`
}

type sparse struct {
	Count   int `json:"count"`
	Indices struct {
		BufferView    int `json:"bufferView"`
		ByteOffset    int `json:"byteOffset"`
		ComponentType int `json:"componentType"`
	} `json:"indices"`
	Values struct {
		BufferView int `json:"bufferView"`
		ByteOffset int `json:"byteOffset"`
	} `json:"values"`
}

type bufferView struct {
	Buffer     int `json:"buffer"`
	ByteOffset int `json:"byteOffset"`
	ByteLength int `json:"byteLength"`
	ByteStride int `json:"byteStride"`
}

type buffer struct {
	URI        *string `json:"uri"`
	ByteLength int     `json:"byteLength"`
}

type texture struct {
	Sampler    *int                       `json:"sampler"`
	Source     *int                       `json:"source"`
	Extensions map[string]json.RawMessage `json:"extensions"`
}

// imageRef is an entry of the images array (named so it does not clash with the image package).
type imageRef struct {
	URI        *string `json:"uri"`
	MimeType   string  `json:"mimeType"`
	BufferView *int    `json:"bufferView"`
}

type sampler struct {
	MagFilter *int `json:"magFilter"`
	MinFilter *int `json:"minFilter"`
	WrapS     *int `json:"wrapS"`
	WrapT     *int `json:"wrapT"`
}

// textureInfo is how a material refers to a texture: the texture, which set of texture coordinates it reads,
// and extensions such as KHR_texture_transform.
type textureInfo struct {
	Index      *int                       `json:"index"`
	TexCoord   int                        `json:"texCoord"`
	Extensions map[string]json.RawMessage `json:"extensions"`
}

// textureTransform is the KHR_texture_transform extension of a textureInfo.
type textureTransform struct {
	Offset   []float64 `json:"offset"`
	Rotation float64   `json:"rotation"`
	Scale    []float64 `json:"scale"`
	TexCoord *int      `json:"texCoord"`
}
