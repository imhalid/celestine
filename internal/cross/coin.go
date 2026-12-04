package cross

import (
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"image"
	"math"
	"sync"
)

// A task's mark on the cross is a coin, a model made in forma (coin.forma) and kept as glTF's binary (coin.glb): its
// front the open task, its back the done one (#698). MyGo draws no models, so the coin is rendered here into pixels,
// a few hundred triangles turned, seen in perspective and lit from above at the left, each pixel showing the nearest.

//go:embed coin.glb
var coinGLB []byte

// Mesh is a model's triangles, each with its corners, its corners' normals and its color, in the model's own units,
// X to the right, Y up and Z toward its front.
type Mesh struct {
	Tris  []Tri
	Width float32 // how wide it is across X
}

// Tri is a triangle of a mesh: its corners, their normals, and its color.
type Tri struct {
	P, N  [3][3]float32
	Color RGB
}

// Face is a triangle of a mesh as it is seen: its corners on the screen, in DIPs about the mesh's middle, Y down, how
// near each is (Z, toward the viewer), and each one's color, lit.
type Face struct {
	P     [3][2]float32
	Z     [3]float32
	Color [3]RGB
}

var (
	coinOnce sync.Once
	coinMesh *Mesh
)

// Coin is the task's coin, read once.
func Coin() *Mesh {
	coinOnce.Do(func() {
		m, err := LoadGLB(coinGLB)
		if err != nil {
			panic("cross: coin.glb: " + err.Error())
		}
		coinMesh = m
	})
	return coinMesh
}

// LoadGLB reads the triangles of a glTF binary that forma made: its meshes' triangles with their positions, normals
// and indices, each colored by its material's base color, and turned from glTF's Y up to the mesh's Z toward the
// front, forma's own up. Nodes are taken where they are, as forma leaves them, untransformed.
func LoadGLB(b []byte) (*Mesh, error) {
	if len(b) < 20 || string(b[:4]) != "glTF" {
		return nil, errors.New("not a glTF binary")
	}
	jsonLen := int(binary.LittleEndian.Uint32(b[12:]))
	if 20+jsonLen > len(b) {
		return nil, errors.New("short JSON chunk")
	}
	var doc struct {
		Accessors []struct {
			BufferView, ComponentType, Count int
			ByteOffset                       int
			Type                             string
		}
		BufferViews []struct{ ByteOffset, ByteLength, ByteStride int }
		Meshes      []struct {
			Primitives []struct {
				Attributes struct{ POSITION, NORMAL *int }
				Indices    *int
				Material   *int
				Mode       *int
			}
		}
		Materials []struct {
			Pbr struct {
				BaseColorFactor []float32
			} `json:"pbrMetallicRoughness"`
		}
	}
	if err := json.Unmarshal(b[20:20+jsonLen], &doc); err != nil {
		return nil, err
	}
	rest := b[20+jsonLen:]
	if len(rest) < 8 {
		return nil, errors.New("no binary chunk")
	}
	bin := rest[8:][:min(len(rest)-8, int(binary.LittleEndian.Uint32(rest)))]
	// vec3 is accessor i's three floats each, and index its indices
	vec3 := func(i int) ([][3]float32, error) {
		a := doc.Accessors[i]
		v := doc.BufferViews[a.BufferView]
		stride := max(v.ByteStride, 12)
		out := make([][3]float32, a.Count)
		for k := range out {
			at := v.ByteOffset + a.ByteOffset + k*stride
			if at+12 > len(bin) {
				return nil, errors.New("accessor out of the buffer")
			}
			for j := range 3 {
				out[k][j] = math.Float32frombits(binary.LittleEndian.Uint32(bin[at+4*j:]))
			}
		}
		return out, nil
	}
	index := func(i int) ([]int, error) {
		a := doc.Accessors[i]
		v := doc.BufferViews[a.BufferView]
		out := make([]int, a.Count)
		for k := range out {
			at := v.ByteOffset + a.ByteOffset
			switch a.ComponentType {
			case 5121:
				at += k
				if at >= len(bin) {
					return nil, errors.New("index out of the buffer")
				}
				out[k] = int(bin[at])
			case 5123:
				at += 2 * k
				if at+2 > len(bin) {
					return nil, errors.New("index out of the buffer")
				}
				out[k] = int(binary.LittleEndian.Uint16(bin[at:]))
			case 5125:
				at += 4 * k
				if at+4 > len(bin) {
					return nil, errors.New("index out of the buffer")
				}
				out[k] = int(binary.LittleEndian.Uint32(bin[at:]))
			default:
				return nil, errors.New("indices of an unknown type")
			}
		}
		return out, nil
	}
	// glTF's Y up is forma's Z, and its Z forma's -Y: back to forma's, Z toward the front
	turn := func(v [3]float32) [3]float32 { return [3]float32{v[0], -v[2], v[1]} }
	m := &Mesh{}
	lo, hi := float32(math.Inf(1)), float32(math.Inf(-1))
	for _, me := range doc.Meshes {
		for _, pr := range me.Primitives {
			if pr.Mode != nil && *pr.Mode != 4 || pr.Attributes.POSITION == nil || pr.Indices == nil {
				continue // triangles alone
			}
			pos, err := vec3(*pr.Attributes.POSITION)
			if err != nil {
				return nil, err
			}
			var nor [][3]float32
			if pr.Attributes.NORMAL != nil {
				if nor, err = vec3(*pr.Attributes.NORMAL); err != nil {
					return nil, err
				}
			}
			idx, err := index(*pr.Indices)
			if err != nil {
				return nil, err
			}
			color := RGB{200, 200, 200}
			if pr.Material != nil && *pr.Material < len(doc.Materials) {
				if f := doc.Materials[*pr.Material].Pbr.BaseColorFactor; len(f) >= 3 {
					for j := range 3 { // glTF's colors are linear: back to the screen's
						color[j] = 255 * float32(math.Pow(float64(f[j]), 1/2.2))
					}
				}
			}
			for k := 0; k+2 < len(idx); k += 3 {
				t := Tri{Color: color}
				for j := range 3 {
					i := idx[k+j]
					if i >= len(pos) {
						return nil, errors.New("index past the positions")
					}
					t.P[j] = turn(pos[i])
					lo, hi = min(lo, t.P[j][0]), max(hi, t.P[j][0])
					if i < len(nor) {
						t.N[j] = turn(nor[i])
					}
				}
				if nor == nil { // no normals: the face's own
					n := faceNormal(t.P)
					t.N = [3][3]float32{n, n, n}
				}
				m.Tris = append(m.Tris, t)
			}
		}
	}
	if len(m.Tris) == 0 {
		return nil, errors.New("no triangles")
	}
	m.Width = hi - lo
	return m, nil
}

// coinLight is where the light comes from, above at the left and in front; coinSight how far the coin is seen from,
// in its widths, far enough that it is not stretched.
var coinLight = norm3([3]float32{-0.45, 0.6, 0.66})

const coinSight = 5

// coinFace is how much of a canvas the coin fills seen from the front: what is left is room for its corners as it
// turns.
const coinFace = 0.84

// Frame is the mesh seen size DIPs wide: turned turn degrees about its upright axis, its right going away, then tilt
// degrees about its level one, its top going away, seen in perspective; its triangles facing the viewer, each corner
// lit, appended to buf in no order.
func (m *Mesh) Frame(turn, tilt, size float32, buf []Face) []Face {
	sy, cy := math.Sincos(float64(turn) * math.Pi / 180)
	sx, cx := math.Sincos(float64(tilt) * math.Pi / 180)
	rot := func(v [3]float32) [3]float32 {
		x := float32(cy)*v[0] + float32(sy)*v[2]
		z := -float32(sy)*v[0] + float32(cy)*v[2]
		y := float32(cx)*v[1] - float32(sx)*z
		z = float32(sx)*v[1] + float32(cx)*z
		return [3]float32{x, y, z}
	}
	scale := size / m.Width
	eye := coinSight * m.Width
	half := norm3([3]float32{coinLight[0], coinLight[1], coinLight[2] + 1})
	for _, t := range m.Tris {
		var p [3][3]float32
		for j := range 3 {
			p[j] = rot(t.P[j])
		}
		n := faceNormal(p)
		mid := [3]float32{(p[0][0] + p[1][0] + p[2][0]) / 3, (p[0][1] + p[1][1] + p[2][1]) / 3, (p[0][2] + p[1][2] + p[2][2]) / 3}
		if dot3(n, [3]float32{-mid[0], -mid[1], eye - mid[2]}) <= 0 {
			continue // turned away
		}
		var f Face
		for j := range 3 {
			vn := rot(t.N[j])
			light := max(0, dot3(vn, coinLight))
			shine := float32(math.Pow(float64(max(0, dot3(vn, half))), 28)) * 110
			for c := range 3 {
				f.Color[j][c] = min(255, t.Color[c]*(0.4+0.7*light)+shine)
			}
			k := eye / (eye - p[j][2]) // nearer, larger
			f.P[j] = [2]float32{p[j][0] * k * scale, -p[j][1] * k * scale}
			f.Z[j] = p[j][2] * scale
		}
		buf = append(buf, f)
	}
	return buf
}

// Canvas is where a mesh is rendered: its pixels, and how near what each shows is.
type Canvas struct {
	Img   *image.RGBA
	depth []float32
	faces []Face
}

// NewCanvas is a canvas n pixels square, clear.
func NewCanvas(n int) *Canvas {
	return &Canvas{Img: image.NewRGBA(image.Rect(0, 0, n, n)), depth: make([]float32, n*n)}
}

// Render clears cv and draws the mesh in it, filling it, turned and tilted as Frame has it: each pixel shows what is
// nearest there, whatever the triangles' sizes, its color blended from its triangle's corners'. Its edges are as
// sharp as its pixels: drawn smaller than it is, it is smooth.
func (m *Mesh) Render(cv *Canvas, turn, tilt float32) {
	n := cv.Img.Rect.Dx()
	clear(cv.Img.Pix)
	for i := range cv.depth {
		cv.depth[i] = float32(math.Inf(-1))
	}
	cv.faces = m.Frame(turn, tilt, float32(n)*coinFace, cv.faces[:0])
	o := float32(n) / 2
	for _, f := range cv.faces {
		x0, y0 := f.P[0][0]+o, f.P[0][1]+o
		x1, y1 := f.P[1][0]+o, f.P[1][1]+o
		x2, y2 := f.P[2][0]+o, f.P[2][1]+o
		area := (x1-x0)*(y2-y0) - (x2-x0)*(y1-y0)
		if area == 0 {
			continue
		}
		minX, maxX := max(0, int(min(x0, x1, x2))), min(n-1, int(max(x0, x1, x2)))
		minY, maxY := max(0, int(min(y0, y1, y2))), min(n-1, int(max(y0, y1, y2)))
		for y := minY; y <= maxY; y++ {
			py := float32(y) + 0.5
			for x := minX; x <= maxX; x++ {
				px := float32(x) + 0.5
				w0 := ((x1-px)*(y2-py) - (x2-px)*(y1-py)) / area
				w1 := ((x2-px)*(y0-py) - (x0-px)*(y2-py)) / area
				w2 := 1 - w0 - w1
				if w0 < 0 || w1 < 0 || w2 < 0 {
					continue
				}
				z := w0*f.Z[0] + w1*f.Z[1] + w2*f.Z[2]
				i := y*n + x
				if z <= cv.depth[i] {
					continue
				}
				cv.depth[i] = z
				at := i * 4
				for c := range 3 {
					cv.Img.Pix[at+c] = uint8(w0*f.Color[0][c] + w1*f.Color[1][c] + w2*f.Color[2][c])
				}
				cv.Img.Pix[at+3] = 255
			}
		}
	}
}

func faceNormal(p [3][3]float32) [3]float32 {
	a := [3]float32{p[1][0] - p[0][0], p[1][1] - p[0][1], p[1][2] - p[0][2]}
	b := [3]float32{p[2][0] - p[0][0], p[2][1] - p[0][1], p[2][2] - p[0][2]}
	return norm3([3]float32{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]})
}

func dot3(a, b [3]float32) float32 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func norm3(v [3]float32) [3]float32 {
	l := float32(math.Sqrt(float64(dot3(v, v))))
	if l == 0 {
		return v
	}
	return [3]float32{v[0] / l, v[1] / l, v[2] / l}
}
