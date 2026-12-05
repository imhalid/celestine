package main

import "github.com/egoist/mygo/ui/shader"

// sceneLagoon is the Lagoon scene (cross.Lagoon): soft dots of turquoise, blue and deep green drifting sideways in
// layers, the nearer ones larger and blurred, over bands of green and blue that cross the window diagonally and eight
// faint strands of light that wind along them, both edges fading to the dark. It is inspired by
// https://pin.it/58rSwdSFd, a Shadertoy whose author and license are unknown. Its dots are fewer than there: four
// layers instead of five (the farthest, smallest and most crowded is left out) and one cell in eight of each holds a
// dot, not three in ten, so about a tenth as many are drawn; and its strands are dimmed to seven tenths, as white
// words sit over it. The window's height is the unit, so the scene keeps its size as the window is resized, and
// GLSL's coordinates (from the bottom left) are fc.
var sceneLagoon = shader.MustCompile(`package main
var Time float
var Light float

const pi = 3.14159265

func Fragment(dst vec4, pos vec2) vec4 {
	sz := rectSize()
	fc := vec2(pos.x, sz.y-pos.y)
	relX := fc.x / sz.x
	fadeIn := max(smoothstep(-0.5, 0.5, relX), 0.1)
	fadeOut := max(1-smoothstep(0.5, 1.5, relX), 0.1)
	base := ground(fc, sz)
	col := base
	zoom := 2.0
	for i := 0; i < 4; i++ {
		col += bokeh(zoom, fc, sz)
		zoom *= 2
	}
	for i := 0; i < 8; i++ {
		col += strand(pi*(2.0/8.0)*float(i), fc, sz) * base
	}
	col *= fadeIn * fadeOut
	return vec4(col*Light, 1)
}

func turn(uv vec2, r float) vec2 {
	return vec2(uv.x*cos(r)+uv.y*sin(r), -uv.x*sin(r)+uv.y*cos(r))
}

func hash21(p float) vec2 {
	p3 := fract(vec3(p) * vec3(0.1031, 0.1030, 0.0973))
	p3 += dot(p3, p3.yzx+33.33)
	return fract((p3.xx + p3.yz) * p3.zy)
}

func hash32(p vec2) vec3 {
	p3 := fract(vec3(p.xyx) * vec3(0.1031, 0.1030, 0.0973))
	p3 += dot(p3, p3.yxz+33.33)
	return fract((p3.xxy + p3.yzz) * p3.zyx)
}

func bokeh(zoom float, fc vec2, sz vec2) vec3 {
	h21 := hash21(zoom)
	t := Time
	uv := zoom * (2*fc - sz) / sz.y
	uv.x -= t + h21.x*999
	s := vec2(2)
	id := floor(uv/s + 0.5)
	h32 := hash32(id)
	if h32.x < 0.88 {
		return vec3(0)
	}
	phase := h32.yz*100 + t + h21*100
	tv := uv + vec2(cos(phase.x), sin(phase.y))*0.5
	id = floor(tv/s + 0.5)
	p := tv - s*id
	presence := sin(id.x+t*2)*0.5 + 0.5
	r := 0.4 + h21.y*0.2 - 0.1
	r2 := r * (smoothstep(0.2, 10+sin(t*0.2)*8, zoom*0.5)*0.6 + 0.2)
	m := 1 - smoothstep(r2, r, length(p))
	col := vec3(0, 79, 83) / 255
	if h32.y < 0.2 {
		col = vec3(3, 229, 243) / 255
	} else if h32.y < 0.7 {
		col = vec3(35, 125, 195) / 255
	}
	return col * m * presence
}

func strand(offset float, fc vec2, sz vec2) float {
	t := Time
	uv := (2*fc - sz) / sz.y
	uv = turn(uv, -pi*0.2)
	uv.y += sin(uv.x*2+t*0.05) * 0.1
	uv.y += sin((uv.x*0.5+offset)*0.9+t*0.1) * 0.3
	return 0.014 / (abs(uv.y) + 5*smoothstep(0, 30, abs(uv.x)))
}

func ground(fc vec2, sz vec2) vec3 {
	t := Time * 0.5
	uv := (2*fc - sz) / sz.y
	uv = turn(uv, pi*0.25)
	uv.y *= 0.5
	green := vec3(0, 79, 83) / 255
	blue := vec3(35, 125, 195) / 255
	col := mix(green, vec3(0), sin(uv.y+t)*0.5+0.5)
	col += mix(blue*0.5, vec3(0), sin(uv.y+t+pi)*0.5+0.5)
	return col * 0.5
}
`)
