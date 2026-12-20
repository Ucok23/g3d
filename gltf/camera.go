package gltf

import (
	"math"

	"github.com/gogpu/g3d"
)

// ModelCamera is one glTF camera instantiated by a node.
//
// View is a g3d camera whose node is kept in sync with Node. The glTF view
// matrix uses the node's world position and rotation and ignores scale.
type ModelCamera struct {
	Name string
	// Node is the scene node that instantiates this camera.
	Node *g3d.Node
	// View is the g3d camera to pass to Renderer.Render.
	View g3d.Camera
	// AspectFromViewport is true when a perspective camera omitted aspectRatio.
	// The projection starts at aspect 1 until ApplyViewportAspect runs.
	AspectFromViewport bool
}

// SyncCameras copies each camera node's world pose onto its g3d camera,
// dropping scale. Advance calls this after sampling animation.
func (m *Model) SyncCameras() {
	for _, cam := range m.Cameras {
		cam.sync()
	}
}

// ApplyViewportAspect sets the aspect ratio of every perspective camera that
// omitted aspectRatio. Cameras that specified aspectRatio are left unchanged.
func (m *Model) ApplyViewportAspect(aspect float32) {
	if aspect <= 0 {
		return
	}
	for _, cam := range m.Cameras {
		if !cam.AspectFromViewport {
			continue
		}
		if p, ok := cam.View.(*g3d.PerspectiveCamera); ok {
			p.SetAspect(aspect)
		}
	}
}

func (c *ModelCamera) sync() {
	if c == nil || c.Node == nil || c.View == nil {
		return
	}
	node := c.View.CameraNode()
	node.SetPosition(c.Node.WorldPosition())
	node.SetRotation(rotationIgnoringScale(c.Node.WorldMatrix()).ToEuler())
	node.SetScale(g3d.Vec3{X: 1, Y: 1, Z: 1})
}

// addCamera builds a g3d camera for node.camera and records it on the loader.
// The camera node is not parented: SyncCameras writes the world pose, with
// scale removed, which is what the glTF view matrix requires.
func (l *loader) addCamera(node *g3d.Node, index int) {
	if index < 0 || index >= len(l.doc.Cameras) {
		l.warnf("camera index %d is out of range", index)
		return
	}
	src := l.doc.Cameras[index]
	view := l.buildCamera(src)
	if view == nil {
		return
	}
	name := src.Name
	if name == "" {
		name = node.Name()
	}
	view.CameraNode().SetName(name)
	cam := &ModelCamera{Name: name, Node: node, View: view}
	if src.Type == "perspective" && src.Perspective != nil && src.Perspective.AspectRatio == nil {
		cam.AspectFromViewport = true
	}
	cam.sync()
	l.cameras = append(l.cameras, cam)
}

func (l *loader) buildCamera(src camera) g3d.Camera {
	switch src.Type {
	case "perspective":
		if src.Perspective == nil {
			l.warnf("perspective camera is missing its perspective properties")
			return nil
		}
		p := src.Perspective
		if p.YFOV <= 0 || p.ZNear <= 0 {
			l.warnf("perspective camera has a non-positive yfov or znear")
			return nil
		}
		aspect := float32(1)
		if p.AspectRatio != nil {
			if *p.AspectRatio <= 0 {
				l.warnf("perspective camera has a non-positive aspectRatio")
				return nil
			}
			aspect = float32(*p.AspectRatio)
		}
		far := float32(1)
		if p.ZFar != nil {
			if *p.ZFar <= p.ZNear {
				l.warnf("perspective camera zfar is not greater than znear")
				return nil
			}
			far = float32(*p.ZFar)
		}
		cam := g3d.NewPerspectiveCamera(float32(p.YFOV*180/math.Pi), aspect, float32(p.ZNear), far)
		if p.ZFar == nil {
			cam.SetInfiniteFar(float32(p.ZNear))
		}
		return cam
	case "orthographic":
		if src.Orthographic == nil {
			l.warnf("orthographic camera is missing its orthographic properties")
			return nil
		}
		o := src.Orthographic
		if o.XMag == 0 || o.YMag == 0 || o.ZFar <= o.ZNear {
			l.warnf("orthographic camera has an invalid magnification or clip range")
			return nil
		}
		// xmag and ymag are half the view width and height.
		return g3d.NewOrthographicCamera(
			float32(-o.XMag), float32(o.XMag),
			float32(-o.YMag), float32(o.YMag),
			float32(o.ZNear), float32(o.ZFar),
		)
	default:
		l.warnf("camera type %q is not supported", src.Type)
		return nil
	}
}

// rotationIgnoringScale extracts a rotation from a world matrix by normalizing
// its basis columns. A negative determinant flips X so the result stays a
// proper rotation.
func rotationIgnoringScale(m g3d.Mat4) g3d.Quat {
	x := g3d.Vec3{X: m[0], Y: m[1], Z: m[2]}
	y := g3d.Vec3{X: m[4], Y: m[5], Z: m[6]}
	z := g3d.Vec3{X: m[8], Y: m[9], Z: m[10]}
	if x.LengthSq() == 0 || y.LengthSq() == 0 || z.LengthSq() == 0 {
		return g3d.QuatIdentity()
	}
	x, y, z = x.Normalize(), y.Normalize(), z.Normalize()
	if x.Cross(y).Dot(z) < 0 {
		x = x.Negate()
	}
	return quatFromBasis(x, y, z)
}

func quatFromBasis(x, y, z g3d.Vec3) g3d.Quat {
	// Column-major rotation: columns are the basis vectors.
	trace := x.X + y.Y + z.Z
	var q g3d.Quat
	switch {
	case trace > 0:
		s := float32(math.Sqrt(float64(trace+1))) * 2
		q = g3d.Quat{W: 0.25 * s, X: (y.Z - z.Y) / s, Y: (z.X - x.Z) / s, Z: (x.Y - y.X) / s}
	case x.X > y.Y && x.X > z.Z:
		s := float32(math.Sqrt(float64(1+x.X-y.Y-z.Z))) * 2
		q = g3d.Quat{W: (y.Z - z.Y) / s, X: 0.25 * s, Y: (y.X + x.Y) / s, Z: (z.X + x.Z) / s}
	case y.Y > z.Z:
		s := float32(math.Sqrt(float64(1+y.Y-x.X-z.Z))) * 2
		q = g3d.Quat{W: (z.X - x.Z) / s, X: (y.X + x.Y) / s, Y: 0.25 * s, Z: (z.Y + y.Z) / s}
	default:
		s := float32(math.Sqrt(float64(1+z.Z-x.X-y.Y))) * 2
		q = g3d.Quat{W: (x.Y - y.X) / s, X: (z.X + x.X) / s, Y: (z.Y + y.Z) / s, Z: 0.25 * s}
	}
	return q.Normalize()
}
