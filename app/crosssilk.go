package main

import "github.com/egoist/mygo/ui/shader"

// sceneSilk is the Silk scene (cross.Silk): silk ribbons on a dark teal ground, warm gold sheets and fine glowing
// filaments on the right, wider blue-to-gold ribbons on the left, turning and breathing slowly while the palette
// drifts. It is a port of "Desktop Ribbons: animated silk ribbons built from curved bands and soft highlights.
// CC0 1.0 Universal (https://creativecommons.org/publicdomain/zero/1.0/), no attribution required."
//
// The ribbons are drawn in the original's unit square (uv, from the top left, across the window's width and
// height), so they stretch with the window rather than jump with it. Its antialiasing width is a pixel's share of
// the width in pixels, not in DIPs, so the edges stay sharp on a retina screen. Its grain, drawn on each frame
// there, changes sixty times a second of Time here, and stands still when motion is reduced (Time frozen).
var sceneSilk = shader.MustCompile(`package main
var Time float
var Light float

// The original's settings: the grain's strength in levels of 255, the motion's scale, the speed of the motion and
// of the palette, the scale of the shapes' own motion, the highlights' strength and the wider ribbons' count.
const ditherLevels = 1.25
const motion = 1.0
const speed = 0.09
const colorSpeed = 0.0035
const shapeMotion = 1.0
const sheenStrength = 0.75
const extraRibbons = 2

func Fragment(dst vec4, pos vec2) vec4 {
	sz := rectSize()
	// uv runs from the top left, as the original's after it turns its y over.
	uv := pos / sz
	t := Time * speed
	breath := sin(t) * motion
	evolution := t * motion * shapeMotion

	// Move the coordinate field so every layer shares the same overall rotation, drift and breathing motion.
	angle := evolution*0.16 + 0.40*sin(evolution*0.31)
	ca := cos(angle)
	sa := sin(angle)
	zoom := 1.10 + 0.12*sin(evolution*0.27)
	q := uv - 0.5
	p := vec2(ca*q.x+sa*q.y, -sa*q.x+ca*q.y)*zoom + vec2(0.60, 0.48)
	p += vec2(0.10*sin(evolution*0.34), 0.09*sin(evolution*0.23))
	// Low-frequency warping bends the simple curves into flowing shapes; the second warp uses the already warped x.
	p.x += 0.18 * sin(evolution*0.38) * sin(p.y*3.8+evolution*0.28)
	p.y += 0.08 * sin(evolution*0.30) * sin(p.x*4.0-evolution*0.17)
	p.x += 0.025 * breath * sin(uv.y*2.6+0.3)
	p.y += 0.012 * sin(t*0.73) * motion

	// Broad pools of color lay the lighting beneath the silk.
	col := vec3(0.016, 0.025, 0.030)
	col += vec3(0.12, 0.19, 0.24) * gaussian(p, vec2(0.26, -0.08), vec2(0.76, 0.47))
	col += vec3(0.22, 0.35, 0.44) * gaussian(p, vec2(0.29, -0.12), vec2(0.32, 0.20))
	col += vec3(0.43, 0.43, 0.41) * gaussian(p, vec2(0.63, -0.07), vec2(0.26, 0.34))
	col += vec3(0.15, 0.14, 0.12) * gaussian(p, vec2(0.63, 0.27), vec2(0.30, 0.37))
	col += vec3(0.38, 0.235, 0.11) * gaussian(p, vec2(0.93, 0.35), vec2(0.23, 0.29))
	col += vec3(0.065, 0.038, 0.012) * gaussian(p, vec2(0.84, 0.65), vec2(0.23, 0.36))
	col += vec3(0.13, 0.13, 0.12) * gaussian(p, vec2(0.61, -0.055), vec2(0.18, 0.18))
	col += vec3(0.095, 0.080, 0.025) * gaussian(p, vec2(0.88, 0.35), vec2(0.085, 0.21))

	y := p.y
	aa := 0.7 / (sz.x * pixelScale())

	// The main silk sheets, each enclosed by two curved edges.
	for i := 0; i < 3; i++ {
		f := float(i)
		left := curve(y, 0.901+0.042*f, -0.030-0.070*f, -0.19-0.018*f)
		right := curve(y, 1.19+0.045*f, -0.32-0.032*f, -0.36)
		flex := 0.075 * sin(t*0.83+f*0.9) * sin(y*3.14159) * motion
		left += flex
		right += flex * 0.45
		lo := min(left, right)
		hi := max(left, right)
		// Two softened steps make a mask between the edges.
		band := smoothstep(lo-aa, lo+aa, p.x) * (1 - smoothstep(hi-aa, hi+aa, p.x))
		// across is the place across the sheet, from one edge to the other.
		across := clamp((p.x-lo)/max(hi-lo, 0.001), 0, 1)
		silk := pow(1-across, 1.7)*0.8 + 0.12
		light := gaussian(p, vec2(0.90, 0.34), vec2(0.15, 0.32))
		col += band * silk * light * vec3(0.16, 0.125, 0.052)
		col *= 1 - band*0.055*smoothstep(0.56, 0.95, y)
		col += lineLight(p.x-left, 0.0006) * light * vec3(0.055, 0.038, 0.013)
		sheen := travelingSheen(y, f, t*motion)
		ridge := exp(-square((across - 0.24) / 0.28))
		// A fourth-power envelope has a flatter middle than a Gaussian: it lights a long stretch of silk before
		// fading toward the ends.
		taper := exp(-fourthPower((y - 0.45) / 0.66))
		col += vec3(0.115, 0.102, 0.076) * band * ridge * sheen * taper
		col += vec3(0.15, 0.14, 0.11) * lineLight(p.x-left, max(aa, 0.0012)) * sheen * taper
	}

	// Wider ribbons fill the open side of the picture.
	for i := 0; i < extraRibbons; i++ {
		f := float(i)
		center := curve(y, 0.30+0.18*f, 0.24-0.065*f, -0.26)
		center += 0.045 * sin(t*0.58+f*1.4) * sin(y*2.8+f*0.35) * motion
		width := 0.055 + 0.012*f + 0.014*sin(y*3.2+f)
		lo := center - width
		hi := center + width
		band := smoothstep(lo-aa, lo+aa, p.x) * (1 - smoothstep(hi-aa, hi+aa, p.x))
		across := clamp((p.x-lo)/(2*width), 0, 1)
		taper := exp(-fourthPower((y - 0.43) / 0.72))
		satin := exp(-square((across - 0.30) / 0.36))
		sheen := travelingSheen(y, f+3.8, t*motion)
		tint := mix(vec3(0.30, 0.39, 0.46), vec3(0.66, 0.47, 0.20), smoothstep(0.08, 0.78, y))
		// A slight darkening beneath the highlights tells overlapping layers apart without geometry or cast shadows.
		col *= 1 - band*taper*0.07
		col += tint * band * taper * (0.12 + satin*(0.20+0.40*sheen))
		col += mix(tint, vec3(0.85, 0.83, 0.72), 0.45) * taper * lineLight(p.x-lo, max(aa, 0.0010)) * (0.12 + 0.35*sheen)
		col += tint * taper * lineLight(p.x-hi, max(aa, 0.0015)) * 0.09
	}

	// Fine filaments have curves and phases of motion of their own; the last three are faint.
	for i := 0; i < 6; i++ {
		f := float(i)
		x := curve(y, 0.897, -0.012, -0.390)
		strength := 0.15
		if i == 0 {
			x = curve(y, 0.904, -0.095, -0.205)
			strength = 1
		} else if i == 1 {
			x = curve(y, 0.950, -0.150, -0.200)
			strength = 1
		} else if i == 2 {
			x = curve(y, 0.913, -0.025, -0.350)
			strength = 1
		} else if i == 3 {
			x = curve(y, 0.746, 0.280, -0.530)
		} else if i == 4 {
			x = curve(y, 0.923, -0.230, -0.180)
		}
		x += 0.065 * sin(t*(0.6+f*0.08)+f) * sin(y*3.14159) * motion
		// d is the distance to the curve, roughly made up for as the curve bends.
		d := (p.x - x) / sqrt(1+square(0.3+y*0.5))
		envelope := exp(-square((y - 0.37) / 0.32))
		tint := mix(vec3(0.72, 0.77, 0.78), vec3(1.0, 0.64, 0.24), smoothstep(0, 0.75, y))
		col += tint * strength * (0.035 + envelope*0.75) * lineLight(d, max(aa, 0.00065))
		col += vec3(1.0, 0.55, 0.13) * strength * envelope * 0.08 * lineLight(d, 0.008)
		glint := travelingSheen(y, f*0.55, t*motion)
		pearl := mix(tint, vec3(1.0, 0.96, 0.88), 0.65)
		col += pearl * strength * glint * envelope * 0.20 * lineLight(d, max(aa, 0.0010))
		col += pearl * strength * glint * envelope * 0.012 * lineLight(d, 0.006)
	}

	// A shallow fan crosses beneath the main ribbons; its last edge is the bright one.
	for i := 0; i < 3; i++ {
		f := float(i)
		x := p.x
		edge := 1.20 - 0.48*x*x - 0.028*f + 0.055*sin(t*0.65+f)*motion
		d := p.y - edge
		light := gaussian(p, vec2(0.87, 0.80), vec2(0.18, 0.14))
		sheet := smoothstep(-0.065, 0, d) * (1 - smoothstep(0, aa, d))
		bright := 0.12
		if i == 2 {
			bright = 0.8
		}
		col += vec3(0.13, 0.088, 0.036) * sheet * light
		col += vec3(0.75, 0.45, 0.16) * lineLight(d, 0.0010) * light * bright
		sheen := travelingSheen(x, f+2.4, t*motion)
		col += vec3(0.10, 0.085, 0.062) * sheet * sheen * exp(-square((x-0.76)/0.4))
		col += vec3(0.18, 0.15, 0.10) * lineLight(d, max(aa, 0.0011)) * sheen * light
	}

	col += vec3(0.055, 0.038, 0.012) * sin(t*1.15) * motion * gaussian(p, vec2(0.88+0.025*sin(t), 0.38), vec2(0.17, 0.30))

	// The palette cycles slowly, varying a little from place to place so the parts of the silk do not change
	// color in lockstep.
	hue := Time * colorSpeed * motion
	hue += 0.09 * sin(t*0.22) * sin(p.y*2.3+p.x)
	col = hueShift(col, hue)

	// A fine gray grain keeps the soft gradients from showing in bands; it is hashed from the whole pixel, so it
	// stays at a pixel's scale.
	px := uvec2(floor(dst.xy))
	seed := px.x*1973 + px.y*9277
	seed += uint(floor(Time*60)) * 104729
	seed ^= seed >> 16
	seed *= 0x7feb352d
	seed ^= seed >> 15
	seed *= 0x846ca68b
	seed ^= seed >> 16
	grain := float(seed>>8) * (1.0 / 16777216.0)
	col += (grain*2 - 1) * (ditherLevels / 255.0)

	// a little dimmer than the original, whose pool of light at the top is glaring under white words
	return vec4(clamp(col, 0, 1)*0.85*Light, 1)
}

func square(x float) float {
	return x * x
}

func fourthPower(x float) float {
	x2 := x * x
	return x2 * x2
}

// gaussian is an elliptical patch of light, falling off across and down on their own.
func gaussian(p vec2, center vec2, extent vec2) float {
	q := (p - center) / extent
	return exp(-dot(q, q))
}

// curve is a quadratic ribbon edge: x = a + b*y + c*y*y.
func curve(y float, a float, b float, c float) float {
	return a + b*y + c*y*y
}

func lineLight(distanceToCurve float, width float) float {
	return exp(-abs(distanceToCurve) / width)
}

// travelingSheen is a highlight running along a layer; each layer has a phase of its own, so the highlights travel
// apart.
func travelingSheen(along float, layer float, clock float) float {
	center := 0.50 + 0.66*sin(clock*0.47-layer*0.80)
	width := 0.15 + 0.025*sin(layer*1.7+clock*0.19)
	q := (along - center) / width
	return exp(-q*q) * sheenStrength
}

// hueShift turns a color around the gray axis; gray highlights stay as they are.
func hueShift(color vec3, hue float) vec3 {
	axis := normalize(vec3(1))
	a := hue * 6.2831853
	shifted := color*cos(a) + cross(axis, color)*sin(a) + axis*dot(axis, color)*(1-cos(a))
	return max(shifted, 0)
}
`)
