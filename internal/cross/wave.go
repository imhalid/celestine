// Package cross is the cross the window is made of (#698), apart from the window: the categories in a row, the items
// of the chosen one in a column under it, over a wave of a dark blue, or of a color chosen. What it holds is pure and knows nothing of
// the app: where a row goes and which rows are built (layout.go), the wave's colors at an hour and how its specks
// drift (wave.go). The concept and its numbers are iBox's PS3 theme (github.com/atzski/ibox, MIT: LICENSE-ibox),
// src/components/home/xmb.ts and src/theme/ps3Waves.ts.
package cross

import (
	"math"
	"time"
)

// RGB is a color, red, green and blue from 0 to 255.
type RGB [3]float32

// Field is the wave's ground: the colors of its top left, top right, bottom left and bottom right corners, then of
// its center.
type Field [5]RGB

// Coloring is a coloring of the wave: its ground by day and by night.
type Coloring struct{ Day, Night Field }

func flat(c RGB) Field { return Field{c, c, c, c, c} }

// Colorings are the wave's colorings: one a month, January first, then black. A coloring is chosen by its number from
// 1; 0 is Midnight, and Month the month's.
var Colorings = [13]Coloring{
	{Field{{232, 232, 232}, {209, 209, 209}, {221, 221, 221}, {181, 183, 184}, {185, 185, 185}}, Field{{183, 183, 183}, {179, 179, 179}, {22, 22, 22}, {22, 22, 22}, {89, 89, 89}}}, // silver
	{Field{{208, 193, 35}, {213, 198, 45}, {213, 225, 47}, {214, 221, 53}, {205, 161, 12}}, Field{{183, 176, 114}, {205, 200, 153}, {22, 22, 14}, {22, 22, 14}, {92, 86, 54}}},      // gold
	{Field{{129, 190, 41}, {166, 185, 36}, {128, 170, 31}, {89, 159, 24}, {108, 169, 27}}, Field{{146, 165, 107}, {145, 165, 106}, {17, 19, 13}, {18, 19, 12}, {75, 84, 56}}},       // lime
	{Field{{224, 121, 146}, {219, 158, 171}, {231, 73, 122}, {220, 117, 133}, {223, 126, 152}}, Field{{202, 165, 172}, {201, 167, 174}, {16, 15, 15}, {16, 15, 15}, {115, 93, 98}}}, // pink
	{Field{{19, 108, 19}, {24, 154, 24}, {19, 114, 19}, {23, 150, 23}, {22, 132, 22}}, Field{{35, 77, 35}, {51, 134, 51}, {17, 28, 17}, {18, 34, 18}, {27, 50, 27}}},                // emerald
	{Field{{141, 83, 156}, {198, 128, 218}, {105, 85, 162}, {132, 93, 217}, {156, 101, 208}}, Field{{202, 155, 214}, {210, 163, 222}, {9, 9, 10}, {9, 9, 10}, {96, 79, 110}}},       // lavender
	{Field{{0, 170, 143}, {2, 221, 206}, {0, 186, 189}, {16, 231, 226}, {2, 204, 193}}, Field{{12, 76, 72}, {20, 141, 138}, {17, 19, 19}, {16, 18, 18}, {17, 56, 56}}},              // turquoise
	{Field{{0, 5, 78}, {4, 80, 175}, {61, 157, 211}, {6, 177, 222}, {9, 97, 182}}, Field{{0, 139, 158}, {69, 124, 149}, {0, 37, 91}, {0, 0, 33}, {0, 58, 102}}},                     // ocean
	{Field{{202, 92, 221}, {145, 54, 156}, {207, 95, 227}, {174, 65, 196}, {179, 66, 189}}, Field{{107, 0, 144}, {63, 0, 91}, {53, 0, 76}, {25, 0, 32}, {64, 0, 78}}},               // violet
	{Field{{226, 177, 15}, {229, 152, 5}, {216, 197, 0}, {225, 179, 17}, {225, 163, 9}}, Field{{216, 146, 0}, {217, 139, 0}, {5, 0, 0}, {5, 0, 0}, {96, 59, 0}}},                    // amber
	{Field{{119, 74, 24}, {119, 74, 24}, {152, 116, 46}, {152, 116, 46}, {132, 90, 31}}, Field{{127, 85, 37}, {127, 85, 37}, {17, 17, 16}, {17, 17, 16}, {79, 56, 25}}},             // bronze
	{Field{{215, 65, 45}, {230, 67, 45}, {209, 61, 42}, {229, 67, 45}, {227, 65, 44}}, Field{{64, 33, 28}, {189, 63, 44}, {14, 13, 13}, {18, 16, 16}, {49, 26, 23}}},                // red
	{flat(RGB{10, 10, 12}), flat(RGB{4, 4, 5})}, // black
}

// Midnight is the wave's own coloring, the one it has until another is chosen: a blue so dark it is nearly black,
// deeper by night, which the veil's light shows on as the PS3's did.
var Midnight = Coloring{
	Field{{14, 26, 60}, {24, 48, 104}, {4, 8, 22}, {10, 22, 56}, {18, 38, 88}},
	Field{{8, 14, 36}, {14, 28, 66}, {2, 4, 12}, {6, 12, 32}, {10, 22, 54}},
}

// Month is the number of the month's coloring, the one of Colorings the month has: January's in January.
const Month = len(Colorings) + 1

// Shimmer is the number of Twilight, the last coloring, after the month's: a number of its own, so that a coloring
// chosen before it came keeps its number.
const Shimmer = Month + 1

// Twilight is a deep violet, nearly indigo at its bottom and lit purple in its middle, deeper by night: the PS3's
// purple months, neither bright nor dark, the tone the other colorings are brought down to (toned).
var Twilight = Coloring{
	Field{{40, 18, 92}, {92, 40, 156}, {12, 6, 36}, {46, 18, 102}, {84, 38, 150}},
	Field{{22, 10, 56}, {58, 24, 108}, {6, 3, 18}, {28, 10, 66}, {50, 22, 96}},
}

// The scenes are grounds of their own drawn by a shader of their own in place of the wave's ground, veil and specks,
// numbered after Twilight so that a coloring chosen before they came keeps its number: Aurora, a violet aurora over a
// night sky; Lagoon, soft dots of turquoise, blue and deep green drifting across bands of the same colors; Silk, sheets
// and threads of silk in teal and gold that turn slowly; and LakeAurora, an aurora over a violet night and its
// reflection in a lake. Their fields are their colors as a gradient, for the tile and with the shaders off.
const (
	Aurora = Shimmer + 1 + iota
	Lagoon
	Silk
	LakeAurora
)

// Last is the number of the last coloring: the colorings run from 0 (Midnight) to it.
const Last = LakeAurora

// IsScene reports whether coloring n is a scene, drawn by a shader of its own.
func IsScene(n int) bool { return n >= Aurora && n <= Last }

// scenes are the scenes' fields, by their numbers from Aurora, the same by day and by night: a scene keeps its own
// sky.
var scenes = [Last - Aurora + 1]Field{
	{{34, 31, 99}, {21, 22, 57}, {16, 9, 32}, {16, 14, 32}, {22, 21, 60}},   // aurora
	{{7, 31, 46}, {5, 21, 32}, {5, 21, 32}, {6, 32, 46}, {14, 52, 78}},      // lagoon
	{{54, 85, 106}, {24, 27, 28}, {4, 6, 7}, {5, 7, 8}, {63, 59, 50}},       // silk
	{{30, 26, 69}, {27, 24, 61}, {30, 32, 82}, {22, 24, 56}, {40, 38, 110}}, // lake aurora
}

// toned are Colorings brought down to Twilight's tone: each field darkened until it is no brighter than Twilight's, as
// bright measured by the mean of its colors' brightest channels, and its colors made deeper as much as it was
// darkened, so that it is rich as Twilight is rather than dull. None is made brighter: Black stays as it is.
var toned = func() (out [len(Colorings)]Coloring) {
	for i, c := range Colorings {
		out[i] = Coloring{tone(c.Day, Twilight.Day), tone(c.Night, Twilight.Night)}
	}
	return out
}()

// toneDeepen is how much deeper tone makes a field's colors for all of its brightness it takes away: a field halved
// has its channels 1.6 times as far from their mean.
const toneDeepen = 1.2

// tone is field f with its colors deepened and darkened to field to's brightness, or f when it is no brighter.
func tone(f, to Field) Field {
	deep := 1 + toneDeepen*(1-min(1, brightness(to)/brightness(f)))
	for i := range f {
		mean := (f[i][0] + f[i][1] + f[i][2]) / 3
		for j := range f[i] {
			f[i][j] = min(255, max(0, mean+(f[i][j]-mean)*deep))
		}
	}
	k := min(1, brightness(to)/brightness(f))
	for i := range f {
		for j := range f[i] {
			f[i][j] *= k
		}
	}
	return f
}

// brightness is the mean of the brightest channel of field f's colors.
func brightness(f Field) float32 {
	var sum float32
	for _, c := range f {
		sum += max(c[0], c[1], c[2])
	}
	return sum / float32(len(f))
}

// smooth is GLSL's smoothstep.
func smooth(a, b, x float64) float64 {
	k := min(1, max(0, (x-a)/(b-a)))
	return k * k * (3 - 2*k)
}

// NightPart is how much of the night there is at t, from 0 to 1: it falls between 18:30 and 20:20, and lifts before
// 5:10.
func NightPart(t time.Time) float32 {
	h := float64(t.Hour()) + float64(t.Minute())/60
	if h < 12 {
		return float32(1 - smooth(2, 5.17, h))
	}
	return float32(smooth(18.5, 20.33, h))
}

// Of is coloring n of the wave at t: 1 to 13 one of Colorings (toned), Month the month's, Shimmer Twilight, a scene's
// field, and 0 or any other number Midnight.
func Of(n int, t time.Time) Coloring {
	switch {
	case n >= 1 && n <= len(Colorings):
		return toned[n-1]
	case n == Month:
		return toned[t.Month()-1]
	case n == Shimmer:
		return Twilight
	case IsScene(n):
		f := scenes[n-Aurora]
		return Coloring{f, f}
	}
	return Midnight
}

// Ground is the wave's ground at t in coloring n, the day's and the night's mixed by NightPart: fifteen numbers from 0
// to 1, the five colors of a Field one after another, as a shader takes them.
func Ground(n int, t time.Time) [15]float32 {
	c := Of(n, t)
	k := NightPart(t)
	var out [15]float32
	for i := range c.Day {
		for j := 0; j < 3; j++ {
			out[i*3+j] = (c.Day[i][j]*(1-k) + c.Night[i][j]*k) / 255
		}
	}
	return out
}

// Glide moves shown toward target, as the wave's colors slide to a coloring newly chosen: dt since the last step, at a
// constant of colorGlide (about two seconds to be there). A step of more than 200 ms is taken as 200, so a frame long
// in coming does not jump.
func Glide(shown, target [15]float32, dt time.Duration) [15]float32 {
	ms := min(float64(dt.Milliseconds()), 200)
	k := float32(1 - math.Exp(-ms/float64(colorGlide.Milliseconds())))
	for i := range shown {
		shown[i] += (target[i] - shown[i]) * k
	}
	return shown
}

// colorGlide is the time constant of Glide.
const colorGlide = 650 * time.Millisecond

// Specks is how many specks of light drift with the wave: a few, faint, close to it, as the PS3's were.
const Specks = 70

// Speck is a speck of light at a moment: where it is, from -1 to 1 across and up the window (y up, as the shader's),
// how large, in pixels at a window 640 high, and how bright, from 0 to 1.
type Speck struct{ X, Y, Size, Light float32 }

// hash is a number from 0 to 1 that looks drawn at random, always the same for n: a speck does not jump when the
// window is built again.
func hash(n int) float64 {
	s := math.Sin(float64(n)*127.1) * 43758.5453
	return s - math.Floor(s)
}

// SpeckAt is speck i at t seconds of the wave's time: it drifts along the veil's middle, bobs, and twinkles as it
// turns.
func SpeckAt(i int, t float64) Speck {
	px, py, pz, pw := hash(i*4+1), hash(i*4+2), hash(i*4+3), hash(i*4+4)
	x := frac(px+t*(0.004+0.01*pz))*2.2 - 1.1
	s := py*2 - 1
	y := VeilMiddle(x, t) + s*math.Abs(s)*0.4 + 0.03*math.Sin(t*(0.2+pw*0.3)+pz*40)
	spin := math.Sin(t*(0.5+1.6*pw) + pz*60)
	light := (0.12 + 0.5*math.Pow(max(0, spin), 6)) * (0.35 + 0.65*pw)
	return Speck{X: float32(x), Y: float32(y), Size: float32(1.6 + 2.6*pz*pz*pz), Light: float32(light)}
}

// VeilMiddle is where the veil's middle is at x (from -1 to 1 across) and t seconds, up from the window's middle: the
// line the shader's veil and the specks follow.
func VeilMiddle(x, t float64) float64 {
	return -0.08 + 0.17*math.Sin(x*1.5+t*0.21) + 0.06*math.Sin(x*3.7-t*0.17)
}

func frac(x float64) float64 { return x - math.Floor(x) }

// Clock is the wave's time: it moves on only while the wave moves, so a wave stood still under a page goes on, when
// the cross is back, from where it was, with no jump.
type Clock struct {
	at   time.Duration // the wave's time
	last time.Time     // when it was last moved on
}

// Start is where a new Clock's time begins: the wave a little way into its motion.
const Start = 8 * time.Second

// Tick moves the clock on to now and returns its time: by the time since the last tick, or by one frame when that was
// long ago (the wave was still) or now is before it.
func (c *Clock) Tick(now time.Time) time.Duration {
	if c.at == 0 {
		c.at = Start
	}
	if step := now.Sub(c.last); !c.last.IsZero() && step >= 0 && step < 200*time.Millisecond {
		c.at += step
	} else {
		c.at += Frame
	}
	c.last = now
	return c.at
}

// Now is the clock's time, without moving it on.
func (c *Clock) Now() time.Duration {
	if c.at == 0 {
		return Start
	}
	return c.at
}

// Frame is how often the moving wave is drawn: thirty times a second is enough for a motion this slow.
const Frame = 33 * time.Millisecond
