package g3d

import "math"

const (
	envSpecSamples = 32
	envIrrSamples  = 48
	twoPi          = float32(2 * math.Pi)
	piF            = float32(math.Pi)
)

// Cube face order matches WebGPU / OpenGL: +X -X +Y -Y +Z -Z.
const (
	cubeFacePX = iota
	cubeFaceNX
	cubeFacePY
	cubeFaceNY
	cubeFacePZ
	cubeFaceNZ
)

// latLongUVToDir maps equirectangular UV (u in [0,1] lon, v in [0,1] lat with v=0 at +Y)
// to a unit direction.
func latLongUVToDir(u, v float32) (x, y, z float32) {
	theta := u * twoPi          // 0..2π longitude
	phi := v * piF              // 0..π from +Y toward -Y
	sinPhi := float32(math.Sin(float64(phi)))
	cosPhi := float32(math.Cos(float64(phi)))
	sinTheta := float32(math.Sin(float64(theta)))
	cosTheta := float32(math.Cos(float64(theta)))
	// Y-up: +Y at v=0, equator at v=0.5, -Y at v=1; +Z at u=0.
	return sinPhi * sinTheta, cosPhi, sinPhi * cosTheta
}

// dirToLatLongUV maps a direction to equirectangular UV.
func dirToLatLongUV(x, y, z float32) (u, v float32) {
	n := float32(math.Sqrt(float64(x*x + y*y + z*z)))
	if n < 1e-8 {
		return 0, 0.5
	}
	x, y, z = x/n, y/n, z/n
	u = float32(math.Atan2(float64(x), float64(z))) / twoPi
	if u < 0 {
		u++
	}
	v = float32(math.Acos(float64(clamp32(y, -1, 1)))) / piF
	return u, v
}

// cubeFaceDir returns the world direction for face uv in [-1,1]².
func cubeFaceDir(face int, uu, vv float32) (x, y, z float32) {
	switch face {
	case cubeFacePX:
		return 1, -vv, -uu
	case cubeFaceNX:
		return -1, -vv, uu
	case cubeFacePY:
		return uu, 1, vv
	case cubeFaceNY:
		return uu, -1, -vv
	case cubeFacePZ:
		return uu, -vv, 1
	default: // NZ
		return -uu, -vv, -1
	}
}

func sampleLatLongRGB(pixels []byte, w, h int, dx, dy, dz float32) (r, g, b float32) {
	u, v := dirToLatLongUV(dx, dy, dz)
	return sampleLatLongUV(pixels, w, h, u, v)
}

func sampleLatLongUV(pixels []byte, w, h int, u, v float32) (r, g, b float32) {
	if w < 1 || h < 1 || len(pixels) < w*h*4 {
		return 0, 0, 0
	}
	u = u - float32(math.Floor(float64(u)))
	v = clamp32(v, 0, 1)
	fx := u * float32(w)
	fy := v * float32(h)
	x0 := int(fx) % w
	if x0 < 0 {
		x0 += w
	}
	y0 := int(fy)
	if y0 >= h {
		y0 = h - 1
	}
	x1 := (x0 + 1) % w
	y1 := y0 + 1
	if y1 >= h {
		y1 = h - 1
	}
	tx := fx - float32(int(fx))
	ty := fy - float32(y0)
	r00, g00, b00 := texelRGB(pixels, w, x0, y0)
	r10, g10, b10 := texelRGB(pixels, w, x1, y0)
	r01, g01, b01 := texelRGB(pixels, w, x0, y1)
	r11, g11, b11 := texelRGB(pixels, w, x1, y1)
	r0 := r00 + (r10-r00)*tx
	g0 := g00 + (g10-g00)*tx
	b0 := b00 + (b10-b00)*tx
	r1 := r01 + (r11-r01)*tx
	g1 := g01 + (g11-g01)*tx
	b1 := b01 + (b11-b01)*tx
	return r0 + (r1-r0)*ty, g0 + (g1-g0)*ty, b0 + (b1-b0)*ty
}

func texelRGB(pixels []byte, w, x, y int) (r, g, b float32) {
	i := (y*w + x) * 4
	return float32(pixels[i]) / 255, float32(pixels[i+1]) / 255, float32(pixels[i+2]) / 255
}

func resizeLatLong(src []byte, sw, sh, dw, dh int) []byte {
	if sw == dw && sh == dh {
		return append([]byte(nil), src...)
	}
	dst := make([]byte, dw*dh*4)
	for y := 0; y < dh; y++ {
		v := (float32(y) + 0.5) / float32(dh)
		for x := 0; x < dw; x++ {
			u := (float32(x) + 0.5) / float32(dw)
			r, g, b := sampleLatLongUV(src, sw, sh, u, v)
			i := (y*dw + x) * 4
			dst[i+0] = encodeUnorm8(r)
			dst[i+1] = encodeUnorm8(g)
			dst[i+2] = encodeUnorm8(b)
			dst[i+3] = 255
		}
	}
	return dst
}

// prefilterSpecularLatLong builds GGX-convolved roughness mips. The source is
// converted latlong→cube, each face is filtered, then faces are resampled back
// to latlong so the GPU can bind a 2D probe with roughness mips (PMREM-class).
func prefilterSpecularLatLong(base []byte, w, h int) [][]byte {
	faceSize := max(w/4, 8)
	if faceSize > 32 {
		faceSize = 32
	}
	cube := latLongToCube(base, w, h, faceSize)
	n := mipLevelCount(w, h)
	levels := make([][]byte, n)
	levels[0] = append([]byte(nil), base...)
	lw, lh := w, h
	for level := 1; level < n; level++ {
		roughness := float32(level) / float32(n-1)
		filtered := prefilterCube(cube, faceSize, roughness)
		dw, dh := max(lw/2, 1), max(lh/2, 1)
		levels[level] = cubeToLatLong(filtered, faceSize, dw, dh)
		lw, lh = dw, dh
	}
	return levels
}

// latLongToCube rasterizes an equirectangular image into six cube faces
// (+X,-X,+Y,-Y,+Z,-Z), each faceSize×faceSize RGBA8.
func latLongToCube(src []byte, w, h, faceSize int) [][]byte {
	faces := make([][]byte, 6)
	for face := 0; face < 6; face++ {
		pix := make([]byte, faceSize*faceSize*4)
		for y := 0; y < faceSize; y++ {
			vv := 1 - 2*(float32(y)+0.5)/float32(faceSize)
			for x := 0; x < faceSize; x++ {
				uu := 2*(float32(x)+0.5)/float32(faceSize) - 1
				dx, dy, dz := cubeFaceDir(face, uu, vv)
				r, g, b := sampleLatLongRGB(src, w, h, dx, dy, dz)
				i := (y*faceSize + x) * 4
				pix[i+0] = encodeUnorm8(r)
				pix[i+1] = encodeUnorm8(g)
				pix[i+2] = encodeUnorm8(b)
				pix[i+3] = 255
			}
		}
		faces[face] = pix
	}
	return faces
}

func sampleCubeRGB(faces [][]byte, faceSize int, dx, dy, dz float32) (r, g, b float32) {
	ax, ay, az := abs32(dx), abs32(dy), abs32(dz)
	var face int
	var uc, vc, sc float32
	switch {
	case ax >= ay && ax >= az:
		sc = ax
		if dx > 0 {
			face, uc, vc = cubeFacePX, -dz, -dy
		} else {
			face, uc, vc = cubeFaceNX, dz, -dy
		}
	case ay >= ax && ay >= az:
		sc = ay
		if dy > 0 {
			face, uc, vc = cubeFacePY, dx, dz
		} else {
			face, uc, vc = cubeFaceNY, dx, -dz
		}
	default:
		sc = az
		if dz > 0 {
			face, uc, vc = cubeFacePZ, dx, -dy
		} else {
			face, uc, vc = cubeFaceNZ, -dx, -dy
		}
	}
	if sc < 1e-8 {
		return 0, 0, 0
	}
	u := 0.5 * (uc/sc + 1)
	v := 0.5 * (vc/sc + 1)
	return sampleFaceUV(faces[face], faceSize, u, v)
}

func sampleFaceUV(pix []byte, faceSize int, u, v float32) (r, g, b float32) {
	u = clamp32(u, 0, 1)
	v = clamp32(v, 0, 1)
	fx := u * float32(faceSize-1)
	fy := v * float32(faceSize-1)
	x0 := int(fx)
	y0 := int(fy)
	if x0 >= faceSize {
		x0 = faceSize - 1
	}
	if y0 >= faceSize {
		y0 = faceSize - 1
	}
	x1 := x0 + 1
	if x1 >= faceSize {
		x1 = faceSize - 1
	}
	y1 := y0 + 1
	if y1 >= faceSize {
		y1 = faceSize - 1
	}
	tx := fx - float32(x0)
	ty := fy - float32(y0)
	r00, g00, b00 := texelRGB(pix, faceSize, x0, y0)
	r10, g10, b10 := texelRGB(pix, faceSize, x1, y0)
	r01, g01, b01 := texelRGB(pix, faceSize, x0, y1)
	r11, g11, b11 := texelRGB(pix, faceSize, x1, y1)
	r0 := r00 + (r10-r00)*tx
	g0 := g00 + (g10-g00)*tx
	b0 := b00 + (b10-b00)*tx
	r1 := r01 + (r11-r01)*tx
	g1 := g01 + (g11-g01)*tx
	b1 := b01 + (b11-b01)*tx
	return r0 + (r1-r0)*ty, g0 + (g1-g0)*ty, b0 + (b1-b0)*ty
}

func prefilterCube(faces [][]byte, faceSize int, roughness float32) [][]byte {
	out := make([][]byte, 6)
	for face := 0; face < 6; face++ {
		pix := make([]byte, faceSize*faceSize*4)
		for y := 0; y < faceSize; y++ {
			vv := 1 - 2*(float32(y)+0.5)/float32(faceSize)
			for x := 0; x < faceSize; x++ {
				uu := 2*(float32(x)+0.5)/float32(faceSize) - 1
				nx, ny, nz := cubeFaceDir(face, uu, vv)
				inv := 1 / float32(math.Sqrt(float64(nx*nx+ny*ny+nz*nz)))
				nx, ny, nz = nx*inv, ny*inv, nz*inv
				r, g, b := ggxPrefiterCube(faces, faceSize, nx, ny, nz, roughness)
				i := (y*faceSize + x) * 4
				pix[i+0] = encodeUnorm8(r)
				pix[i+1] = encodeUnorm8(g)
				pix[i+2] = encodeUnorm8(b)
				pix[i+3] = 255
			}
		}
		out[face] = pix
	}
	return out
}

func cubeToLatLong(faces [][]byte, faceSize, w, h int) []byte {
	dst := make([]byte, w*h*4)
	for y := 0; y < h; y++ {
		v := (float32(y) + 0.5) / float32(h)
		for x := 0; x < w; x++ {
			u := (float32(x) + 0.5) / float32(w)
			dx, dy, dz := latLongUVToDir(u, v)
			r, g, b := sampleCubeRGB(faces, faceSize, dx, dy, dz)
			i := (y*w + x) * 4
			dst[i+0] = encodeUnorm8(r)
			dst[i+1] = encodeUnorm8(g)
			dst[i+2] = encodeUnorm8(b)
			dst[i+3] = 255
		}
	}
	return dst
}

func ggxPrefiterCube(faces [][]byte, faceSize int, nx, ny, nz, roughness float32) (r, g, b float32) {
	a := roughness * roughness
	if a < 0.001 {
		a = 0.001
	}
	var wr, wg, wb, weight float32
	// Importance-sample the GGX NDF around N (=R for the split-sum assumption).
	for i := 0; i < envSpecSamples; i++ {
		xi0 := hammersley(i, envSpecSamples)
		xi1 := hammersley(i+envSpecSamples/2, envSpecSamples*2)
		hx, hy, hz := importanceSampleGGX(xi0, xi1, a, nx, ny, nz)
		// L = 2 (H·V) H - V with V=N (split-sum).
		vdoth := nx*hx + ny*hy + nz*hz
		lx := 2*vdoth*hx - nx
		ly := 2*vdoth*hy - ny
		lz := 2*vdoth*hz - nz
		ndotl := nx*lx + ny*ly + nz*lz
		if ndotl <= 0 {
			continue
		}
		sr, sg, sb := sampleCubeRGB(faces, faceSize, lx, ly, lz)
		wr += sr * ndotl
		wg += sg * ndotl
		wb += sb * ndotl
		weight += ndotl
	}
	if weight > 1e-6 {
		return wr / weight, wg / weight, wb / weight
	}
	return sampleCubeRGB(faces, faceSize, nx, ny, nz)
}

func importanceSampleGGX(u1, u2, a, nx, ny, nz float32) (hx, hy, hz float32) {
	phi := twoPi * u1
	cosTheta := float32(math.Sqrt(float64((1 - u2) / (1 + (a*a-1)*u2))))
	sinTheta := float32(math.Sqrt(float64(max32(1-cosTheta*cosTheta, 0))))
	// Local H in tangent space.
	hlx := float32(math.Cos(float64(phi))) * sinTheta
	hly := float32(math.Sin(float64(phi))) * sinTheta
	hlz := cosTheta
	tx, ty, tz, bx, by, bz := tangentBasis(nx, ny, nz)
	return tx*hlx + bx*hly + nx*hlz, ty*hlx + by*hly + ny*hlz, tz*hlx + bz*hly + nz*hlz
}

func tangentBasis(nx, ny, nz float32) (tx, ty, tz, bx, by, bz float32) {
	if abs32(ny) < 0.999 {
		// Cross with up.
		tx, ty, tz = nz, 0, -nx
	} else {
		tx, ty, tz = 0, -nz, ny
	}
	inv := 1 / float32(math.Sqrt(float64(tx*tx+ty*ty+tz*tz)))
	tx, ty, tz = tx*inv, ty*inv, tz*inv
	bx = ny*tz - nz*ty
	by = nz*tx - nx*tz
	bz = nx*ty - ny*tx
	return
}

func prefilterIrradianceLatLong(src []byte, sw, sh, dw, dh int) []byte {
	dst := make([]byte, dw*dh*4)
	for y := 0; y < dh; y++ {
		v := (float32(y) + 0.5) / float32(dh)
		for x := 0; x < dw; x++ {
			u := (float32(x) + 0.5) / float32(dw)
			nx, ny, nz := latLongUVToDir(u, v)
			r, g, b := irradianceSample(src, sw, sh, nx, ny, nz)
			i := (y*dw + x) * 4
			dst[i+0] = encodeUnorm8(r)
			dst[i+1] = encodeUnorm8(g)
			dst[i+2] = encodeUnorm8(b)
			dst[i+3] = 255
		}
	}
	return dst
}

func irradianceSample(src []byte, w, h int, nx, ny, nz float32) (r, g, b float32) {
	var wr, wg, wb, weight float32
	tx, ty, tz, bx, by, bz := tangentBasis(nx, ny, nz)
	for i := 0; i < envIrrSamples; i++ {
		u1 := hammersley(i, envIrrSamples)
		u2 := hammersley(i*3+1, envIrrSamples*2)
		// Cosine-weighted hemisphere.
		phi := twoPi * u1
		cosTheta := float32(math.Sqrt(float64(1 - u2)))
		sinTheta := float32(math.Sqrt(float64(u2)))
		lx := float32(math.Cos(float64(phi))) * sinTheta
		ly := float32(math.Sin(float64(phi))) * sinTheta
		lz := cosTheta
		dx := tx*lx + bx*ly + nx*lz
		dy := ty*lx + by*ly + ny*lz
		dz := tz*lx + bz*ly + nz*lz
		ndotl := nx*dx + ny*dy + nz*dz
		if ndotl <= 0 {
			continue
		}
		sr, sg, sb := sampleLatLongRGB(src, w, h, dx, dy, dz)
		wr += sr * ndotl
		wg += sg * ndotl
		wb += sb * ndotl
		weight += ndotl
	}
	if weight > 1e-6 {
		// Lambert irradiance integrates to π·L for uniform; we store radiance-like
		// values the shader multiplies by albedo/π implicitly via existing IBL path.
		return wr / weight, wg / weight, wb / weight
	}
	return sampleLatLongRGB(src, w, h, nx, ny, nz)
}

func hammersley(i, n int) float32 {
	return float32(i)/float32(n)*0.6180339887 + radicalInverseVdC(uint32(i)) //nolint:gosec
}

func radicalInverseVdC(bits uint32) float32 {
	bits = (bits << 16) | (bits >> 16)
	bits = ((bits & 0x55555555) << 1) | ((bits & 0xAAAAAAAA) >> 1)
	bits = ((bits & 0x33333333) << 2) | ((bits & 0xCCCCCCCC) >> 2)
	bits = ((bits & 0x0F0F0F0F) << 4) | ((bits & 0xF0F0F0F0) >> 4)
	bits = ((bits & 0x00FF00FF) << 8) | ((bits & 0xFF00FF00) >> 8)
	return float32(bits) * 2.3283064365386963e-10
}

func clamp32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func max32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}
