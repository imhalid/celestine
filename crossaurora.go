package main

import "github.com/egoist/mygo/ui/shader"

// The two aurora scenes are ports of a Shadertoy shader: original made by nimitz 2017 (twitter: @stormoid),
// https://www.shadertoy.com/view/XtGGRt, Creative Commons Attribution-NonCommercial-ShareAlike 3.0 Unported; a
// modified purple version. Both are built from the same pieces: the uniforms, the noise, the aurora and the stars
// (auroraCommon), then each scene's own sky and Fragment.

// sceneAurora is the Aurora scene (cross.Aurora): curtains of violet and green light over a dark violet ground,
// under sparse stars.
var sceneAurora = shader.MustCompile(auroraSource)

// sceneLakeAurora is the Aurora over the lake scene (cross.LakeAurora): the aurora over a blue-violet night, mirrored
// in a lake below the horizon.
var sceneLakeAurora = shader.MustCompile(lakeAuroraSource)

// auroraSource is the Aurora scene's shader.
const auroraSource = auroraCommon + auroraFragment

// lakeAuroraSource is the Aurora over the lake scene's shader.
const lakeAuroraSource = auroraCommon + lakeAuroraFragment

// auroraCommon is what the aurora scenes share: the uniforms, a noise of folded triangle waves (triNoise2d), the
// aurora found in 50 layers along a ray (aurora), and the stars (stars), whose hash (nmzHash33) is an integer one.
const auroraCommon = `package main
var Time float
var Light float

// mm2 turns a vec2 by a when it multiplies it from the right (p * mm2(a)), as in GLSL.
func mm2(a float) mat2 {
	c := cos(a)
	s := sin(a)
	return mat2(c, s, -s, c)
}

func tri(x float) float {
	return clamp(abs(fract(x)-0.5), 0.01, 0.49)
}

func tri2(p vec2) vec2 {
	return vec2(tri(p.x)+tri(p.y), tri(p.y+tri(p.x)))
}

func triNoise2d(p vec2, spd float) float {
	// -m2 of the original, a fixed turn and a half turn
	nm2 := mat2(-0.95534, -0.29552, 0.29552, -0.95534)
	z := 1.8
	z2 := 1.1
	rz := 0.0
	p = p * mm2(p.x*0.06)
	bp := p
	for i := 0; i < 5; i++ {
		dg := tri2(bp*1.85) * 0.75
		dg = dg * mm2(Time*spd)
		p -= dg / z2
		bp *= 1.3
		z2 *= 0.45
		z *= 0.42
		p *= 1.21 + (rz-1.0)*0.02
		rz += tri(p.x+tri(p.y)) * z
		p = p * nm2
	}
	return clamp(1/pow(rz*29, 1.3), 0, 0.55)
}

func hash21(n vec2) float {
	return fract(sin(dot(n, vec2(12.9898, 4.1414))) * 43758.5453)
}

// aurora is the aurora seen along rd from ro, its layers shifted a little by a hash of the pixel (px) against banding.
func aurora(ro vec3, rd vec3, px vec2) vec4 {
	col := vec4(0)
	avgCol := vec4(0)
	h := hash21(px)
	for i := 0; i < 50; i++ {
		fi := float(i)
		of := 0.006 * h * smoothstep(0, 15, fi)
		pt := ((0.8+pow(fi, 1.4)*0.002)-ro.y)/(rd.y*2+0.4) - of
		bpos := ro + pt*rd
		rzt := triNoise2d(bpos.zx, 0.06)
		col2 := vec4((sin(2-vec3(-10, -0.7, 1.3)+fi*0.03)*0.5+0.5)*rzt, rzt)
		avgCol = mix(avgCol, col2, 0.5)
		col += avgCol * exp2(-fi*0.065-2.5) * smoothstep(0.7, 5, fi)
	}
	col *= clamp(rd.y*17+0.4, 0, 1)
	return col * 1.8
}

func nmzHash33(q vec3) vec3 {
	p := uvec3(ivec3(q))
	p = p*uvec3(374761393, 1103515245, 668265263) + p.zxy + p.yzx
	p = p.yzx * (p.zxy ^ (p >> 3))
	return vec3(p^(p>>16)) * (1.0 / vec3(4294967295.0))
}

// stars are the stars in the direction p, in cells of 1/(0.15*res), each a dot fading out at soft of its cell.
func stars(p vec3, res float, soft float) vec3 {
	c := vec3(0)
	for i := 0; i < 4; i++ {
		fi := float(i)
		q := fract(p*(0.15*res)) - 0.5
		id := floor(p * (0.15 * res))
		rn := nmzHash33(id).xy
		c2 := 1 - smoothstep(0, soft, length(q))
		c2 *= step(rn.x, 0.0005+fi*fi*0.001)
		c += c2 * (mix(vec3(1.0, 0.49, 0.1), vec3(0.75, 0.9, 1.0), rn.y)*0.1 + 0.9)
		p *= 1.3
	}
	return c * c * 0.8
}
`

// auroraFragment is the Aurora scene's sky and Fragment. The original tilts the view up by an angle that depends on
// the window's height in pixels, an accident that turns the picture about at some sizes: it is a fixed 0.2 here, which
// leaves a strip of ground under the sky. The stars' cells are of a fixed size (res 1200) rather than the window's width, so they
// do not move as the window is resized.
const auroraFragment = `
func bg(rd vec3) vec3 {
	sd := dot(normalize(vec3(-0.5, -0.6, 0.9)), rd)*0.5 + 0.5
	sd = pow(sd, 5)
	col := mix(vec3(0.1, 0.1, 0.2), vec3(0.1, 0.05, 0.2), sd)
	return col * 0.63
}

func Fragment(dst vec4, pos vec2) vec4 {
	sz := rectSize()
	fc := vec2(pos.x, sz.y-pos.y)
	p := fc/sz - 0.5
	p.x *= sz.x / sz.y
	ro := vec3(0, 0, -6.7)
	rd := normalize(vec3(p, 1.3))
	yz := rd.yz * mm2(0.2)
	rd = vec3(rd.x, yz)
	fade := smoothstep(0, 0.01, abs(rd.y))*0.1 + 0.9
	col := bg(rd) * fade
	if rd.y > 0 {
		aur := smoothstep(0, 1.5, aurora(ro, rd, dst.xy)) * fade
		col += stars(rd, 1200, 0.6)
		col = col*(1-aur.a) + aur.rgb
	}
	return vec4(col*Light, 1)
}
`

// lakeAuroraFragment is the Aurora over the lake scene's sky and Fragment. The original stretches the view by the
// window's aspect, which puts the horizon anywhere from the bottom to above the top as the window's shape changes:
// here the view is the original's at 16:9 at any size, its height fixed and its width growing with the window's. The
// stars' cells are of a fixed size (res 700, the original's at a window 1225 wide), so they do not move as the window
// is resized.
const lakeAuroraFragment = `
func bg(rd vec3) vec3 {
	sd := dot(normalize(vec3(-0.3, -0.6, 0.9)), rd)*0.5 + 0.5
	sd = pow(max(sd, 0), 5)
	col := mix(vec3(0.1, 0.1, 0.2), vec3(0.8, 0.035, 0.15), sd)
	return col * 0.89
}

func Fragment(dst vec4, pos vec2) vec4 {
	sz := rectSize()
	k := 16.0 / 9.0
	p := vec2((pos.x-sz.x/2)/(sz.y*k), (sz.y-pos.y)/sz.y*k-0.5)
	ro := vec3(0, 0, -6.7)
	rd := vec3(p, 1.3)
	xz := rd.xz * mm2(p.x+1.9+sin(Time*0.05)*0.2)
	rd = vec3(xz.x, rd.y, xz.y)
	fade := smoothstep(0, 0.09, abs(rd.y))*0.1 + 0.9
	col := vec3(0)
	if rd.y > 0 {
		aur := smoothstep(0, 1.5, aurora(ro, rd, dst.xy)) * fade
		col = bg(rd)*fade + (1-fade)*vec3(0.4)
		rd = normalize(rd)
		col += stars(rd, 700, 0.7)
		col = col*(1-aur.a) + aur.rgb
	} else {
		// the reflections in the lake
		rd = vec3(rd.x, -rd.y, rd.z)
		col = bg(rd) * fade * 0.6
		rd = normalize(rd)
		aur := smoothstep(0, 2.5, aurora(ro, rd, dst.xy))
		col += stars(rd, 700, 0.7) * 0.1
		col = col*(1-aur.a) + aur.rgb
		at := ro + ((0.5-ro.y)/max(rd.y, 0.0001))*rd
		nz2 := triNoise2d(at.xz*vec2(0.5, 0.7), 0)
		col += mix(vec3(0.2, 0.25, 0.5)*0.08, vec3(0.3, 0.3, 0.5)*0.7, nz2*0.4)
	}
	return vec4(col*Light, 1)
}
`
