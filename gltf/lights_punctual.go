package gltf

import (
	"encoding/json"
	"fmt"
	"math"

	"github.com/gogpu/g3d"
)

// KHR_lights_punctual root extension payload.
type punctualLightsExt struct {
	Lights []punctualLightDef `json:"lights"`
}

type punctualLightDef struct {
	Name      string    `json:"name"`
	Type      string    `json:"type"` // directional | point | spot
	Color     []float64 `json:"color"`
	Intensity *float64  `json:"intensity"`
	Range     float64   `json:"range"`
	Spot      *struct {
		InnerConeAngle float64 `json:"innerConeAngle"`
		OuterConeAngle float64 `json:"outerConeAngle"`
	} `json:"spot"`
}

type punctualLightRef struct {
	Light int `json:"light"`
}

// newSceneNode builds the g3d node for a glTF node, attaching a punctual light when declared.
func (l *loader) newSceneNode(n *node, name string, t [3]float64, q [4]float64, s [3]float64) *g3d.Node {
	pos := g3d.Vec3{X: float32(t[0]), Y: float32(t[1]), Z: float32(t[2])}
	rot := g3d.Quat{X: float32(q[0]), Y: float32(q[1]), Z: float32(q[2]), W: float32(q[3])}.ToEuler()
	scale := g3d.Vec3{X: float32(s[0]), Y: float32(s[1]), Z: float32(s[2])}

	if n.Extensions != nil {
		if raw, ok := n.Extensions["KHR_lights_punctual"]; ok {
			var ref punctualLightRef
			if err := json.Unmarshal(raw, &ref); err != nil {
				l.warnf("KHR_lights_punctual on a node is not readable: %v", err)
			} else if lightNode := l.buildPunctualLight(ref.Light, name); lightNode != nil {
				lightNode.SetPosition(pos)
				lightNode.SetRotation(rot)
				lightNode.SetScale(scale)
				return lightNode
			}
		}
	}

	gn := g3d.NewNode()
	gn.SetName(name)
	gn.SetPosition(pos)
	gn.SetRotation(rot)
	gn.SetScale(scale)
	return gn
}

func (l *loader) buildPunctualLight(index int, fallbackName string) *g3d.Node {
	lights := l.punctualLightDefs()
	if index < 0 || index >= len(lights) {
		l.warnf("KHR_lights_punctual light %d does not exist", index)
		return nil
	}
	def := lights[index]
	color := punctualColor(def.Color)
	intensity := float32(1)
	if def.Intensity != nil {
		intensity = float32(*def.Intensity)
	}
	name := def.Name
	if name == "" {
		name = fallbackName
	}
	if name == "" {
		name = fmt.Sprintf("light%d", index)
	}

	switch def.Type {
	case "directional":
		light := g3d.NewDirectionalLight(g3d.WithLightColor(color), g3d.WithLightIntensity(intensity))
		light.LightNode().SetName(name)
		return light.LightNode()
	case "point":
		opts := []g3d.LightOption{g3d.WithLightColor(color), g3d.WithLightIntensity(intensity)}
		if def.Range > 0 {
			opts = append(opts, g3d.WithLightRange(float32(def.Range)))
		}
		light := g3d.NewPointLight(opts...)
		light.LightNode().SetName(name)
		return light.LightNode()
	case "spot":
		inner, outer := float32(0), float32(math.Pi/4)
		if def.Spot != nil {
			inner = float32(def.Spot.InnerConeAngle)
			outer = float32(def.Spot.OuterConeAngle)
			if outer < inner {
				outer = inner
			}
		}
		opts := []g3d.LightOption{
			g3d.WithLightColor(color),
			g3d.WithLightIntensity(intensity),
			g3d.WithSpotAngles(inner, outer),
		}
		if def.Range > 0 {
			opts = append(opts, g3d.WithLightRange(float32(def.Range)))
		}
		light := g3d.NewSpotLight(opts...)
		light.LightNode().SetName(name)
		return light.LightNode()
	default:
		l.warnf("KHR_lights_punctual type %q is ignored", def.Type)
		return nil
	}
}

func (l *loader) punctualLightDefs() []punctualLightDef {
	if l.doc.Extensions == nil {
		return nil
	}
	raw, ok := l.doc.Extensions["KHR_lights_punctual"]
	if !ok {
		return nil
	}
	var ext punctualLightsExt
	if err := json.Unmarshal(raw, &ext); err != nil {
		l.warnf("KHR_lights_punctual root extension is not readable: %v", err)
		return nil
	}
	return ext.Lights
}

func punctualColor(c []float64) g3d.Color {
	if len(c) < 3 {
		return g3d.White
	}
	return g3d.RGB(float32(c[0]), float32(c[1]), float32(c[2])).ToSRGB()
}
