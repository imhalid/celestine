package main

import (
	"math"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/imhalid/celestine/internal/cross"
	"github.com/imhalid/celestine/locales"
)

// The files on the cross lie along a strand in 3D: one long ribbon of thin blades of glass that comes out of the
// window's lower left, near and large, and runs away to its upper right, small and far, twisting about itself as it
// goes, so that its two edges wind about each other as a strand of DNA's do. Each file is a run of blades, a little
// apart from the next; the chosen file's are lit, white and of its kind's color, swelled toward the viewer, and the
// strand glides along itself on a spring to bring the file chosen to that place, its blades turning through the twist
// as they pass. Over each file near the chosen one a post rises from the strand, a diamond at its top; nothing is
// written on the strand, so that it turns as far as it likes. What the chosen file is, its picture, its name, its kind,
// its size and its date, is written at the left in the cross's type, and a line of light joins it to its post.
//
// The strand is painted by hand, each blade a quadrilateral seen in perspective from one camera, from the farthest to
// the nearest; over it, a box with no look for each file near the chosen one takes its clicks and says its name.

// strandGeom is the strand's size and where it runs, all in DIPs: a blade's pitch along the strand at the chosen
// file's depth, half the strand's width there, how far in front of the chosen file the viewer is, and how far the
// strand goes into the window and up for each DIP it goes right.
type strandGeom struct {
	pitch, half, dist float32
	deep, rise        float32
	// reveal is how far the strand has opened out from the chosen file, in files, as it comes in (strandOpen)
	reveal float32
}

// strandBlades is how many blades a file is, and strandSpace how many blades' room is left between two files: none,
// the blades running on from file to file as one ribbon.
const (
	strandBlades = 9
	strandSpace  = 0
)

// strandGeomAt is the strand's geometry at the cross's zoom z for the window's room to the right of the chosen file:
// it runs off the window's right edge before it would meet its vanishing point, which is a little past that edge.
func strandGeomAt(z, room float32) strandGeom {
	g := strandGeom{pitch: 14 * z, half: 66 * z, dist: 900 * z, reveal: strandOpened}
	room = max(room, 240*z)
	g.deep = g.dist / (room + 160*z)
	g.rise = 0.5 * g.deep
	return g
}

// strandOpened is a reveal past every file: the strand open whole.
const strandOpened = 1e6

// strandOpen is how far the strand is open u files from the chosen one, from 0 to 1, as it has come out to reveal
// files: it opens from the chosen file out to both ends, each part widening from its middle as it is reached.
func strandOpen(u, reveal float32) float32 {
	return float32(smoothstep(float64((reveal - abs32(u)) / 0.9)))
}

// fileLen is how long a file and the room after it are along the strand.
func (g strandGeom) fileLen() float32 { return (strandBlades + strandSpace) * g.pitch }

// strandTwistPer is how far the strand twists about itself over a file's length along it, in degrees.
const strandTwistPer = 62

// strandCenter is the strand's middle at l DIPs along it from the chosen file's middle: x right, y down, z toward the
// viewer, from that middle. It runs across the window at the chosen file, facing the viewer there, and turns away
// after it and toward the viewer before it, and it bows a little as it goes, not a straight line seen in perspective.
func strandCenter(l float32, g strandGeom) (x, y, z float32) {
	bow := float32(math.Sin(float64(l/(9*g.half)))) * g.half * 0.9
	turn := strandTurn * g.fileLen()
	return l, -g.rise*l + bow, -g.deep * (l - turn*tanh32(l/turn))
}

// strandTurn is over how many files' length the strand turns from across the window to its heading away.
const strandTurn = 1.4

// tanh32 is v's hyperbolic tangent.
func tanh32(v float32) float32 { return float32(math.Tanh(float64(v))) }

// strandBlade is a blade's four corners in 3D, its two ends on the strand's two edges; where its middle is along the
// strand and how near the viewer; and how far it faces the viewer, from -1 (its back) to 1, and how lit it is, from 0
// to 1.
type strandBlade struct {
	pts       [4][3]float32
	face, lit float32
	l, z      float32
}

// strandFrame is the strand at l along it, swaying by drift: its middle, lifted toward the viewer where it swells;
// its heading; the way across it, turned through the twist and the sway; and half its width there.
func strandFrame(l, drift, z float32, g strandGeom) (cen, t, w [3]float32, half float32) {
	sw := strandSwell(l / g.fileLen())
	cx, cy, cz := strandCenter(l, g)
	cen = [3]float32{cx, cy, cz + 34*z*sw}
	// the strand's heading here, and the up and the toward-the-viewer square to it
	ax, ay, az := strandCenter(l+1, g)
	bx, by, bz := strandCenter(l-1, g)
	t = norm3([3]float32{ax - bx, ay - by, az - bz})
	up := [3]float32{0, -1, 0}
	n1 := norm3(sub3(up, scale3(t, dot3(up, t))))
	n2 := cross3(t, n1)
	th := float64(drift*(1-sw)+strandTwistPer*l/g.fileLen()) * math.Pi / 180
	s, c := float32(math.Sin(th)), float32(math.Cos(th))
	w = add3(scale3(n1, c), scale3(n2, s))
	return cen, t, w, g.half * (1 + 0.28*sw) * (0.04 + 0.96*strandOpen(l/g.fileLen(), g.reveal))
}

// strandEdge is the point of the strand's edge on side (1 or -1) at l along it, swaying by drift.
func strandEdge(l, side, drift, z float32, g strandGeom) [3]float32 {
	cen, _, w, half := strandFrame(l, drift, z, g)
	return add3(cen, scale3(w, side*half))
}

// strandBladeAt is the blade whose middle is l along the strand, swaying by drift: its thickness along the strand a
// part of the pitch, its ends where the strand's edges are at its two sides, so that they lie on the threads of light
// painted along the edges however the strand twists and swells there.
func strandBladeAt(l, drift, z float32, g strandGeom) strandBlade {
	thick := g.pitch * 0.5
	a, b := l-thick/2, l+thick/2
	cenA, _, wA, halfA := strandFrame(a, drift, z, g)
	cenB, _, wB, halfB := strandFrame(b, drift, z, g)
	b0 := strandBlade{l: l}
	b0.pts = [4][3]float32{
		add3(cenA, scale3(wA, halfA)),
		add3(cenB, scale3(wB, halfB)),
		add3(cenB, scale3(wB, -halfB)),
		add3(cenA, scale3(wA, -halfA)),
	}
	cen, t, w, _ := strandFrame(l, drift, z, g)
	b0.z = cen[2]
	n := cross3(w, t) // the blade's face
	b0.face = n[2]
	light := norm3([3]float32{-0.35, -0.7, 0.62}) // from the upper left, in front
	b0.lit = abs32(dot3(n, light))
	return b0
}

// strandProject is where the point p, from the chosen file's middle, shows from there on the window, and how much
// larger than at the chosen file's depth; ok is false for a point at or behind the viewer.
func strandProject(p [3]float32, g strandGeom) (x, y, f float32, ok bool) {
	d := g.dist - p[2]
	if d <= g.dist*0.05 {
		return 0, 0, 0, false
	}
	f = g.dist / d
	return p[0] * f, p[1] * f, f, true
}

// strandNear and strandFar are how much larger than at the chosen file's depth a blade shows where the strand has
// faded out toward the viewer, and how much smaller where it has faded out away from them.
const (
	strandNear = 2.3
	strandFar  = 0.3
)

// strandFog is how much of a blade shown f times as large as at the chosen file's depth is seen: all of it about the
// chosen file, fading toward the viewer, where it would fill the window, and into the distance.
func strandFog(f float32) float32 {
	return clamp01f((strandNear-f)/1.1) * clamp01f((f-strandFar)/0.35)
}

// strandLift is how far the blades s files from the chosen one swell, from 0 to 1: the chosen file's whole, its
// neighbours' not at all.
func strandLift(s float32) float32 {
	return float32(smoothstep(float64(1 - abs32(s)*1.4)))
}

// strandSwell is how far the strand swells u files from the chosen file's middle, from 0 to 1: smoothly, the swell
// rising and falling over the chosen file and a little past it, so that the strand's edges bow out about the chosen
// file and run on into the files beside it without a corner.
func strandSwell(u float32) float32 {
	return float32(smoothstep(float64(1 - abs32(u)/0.9)))
}

// strandSpan is the part of the strand painted, in files from the chosen one: from where it has faded out toward the
// viewer to where it has into the distance.
func strandSpan(g strandGeom) (from, to float32) {
	shows := func(l float32) float32 {
		x, y, z := strandCenter(l, g)
		_, _, f, ok := strandProject([3]float32{x, y, z}, g)
		if !ok {
			return math.MaxFloat32
		}
		return f
	}
	step := g.pitch
	near, far := float32(0), float32(0)
	for near > -60*g.fileLen() && shows(near) < strandNear {
		near -= step
	}
	for far < 60*g.fileLen() && shows(far) > strandFar {
		far += step
	}
	return near/g.fileLen() - 0.5, far/g.fileLen() + 0.5
}

// strandWindow is the files of total that have a post and a box for clicks, the strand at at, from (included) to
// (excluded): those near the chosen one, so that a vault of thousands of files costs what one of twenty does.
func strandWindow(at float32, total int) (from, to int) {
	from = max(0, int(math.Floor(float64(at)))-strandBehind)
	to = min(total, int(math.Ceil(float64(at)))+strandAhead+1)
	return from, max(from, to)
}

// strandAhead and strandBehind are how many files after the chosen one and before it have their posts.
const (
	strandAhead  = 9
	strandBehind = 1
)

// strandGlide is the strand gliding along itself to bring the file chosen to the front: a spring, settling with a
// little give.
var strandGlide = ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.12}}

// strandWheel is the wheel's scrolling over the strand, not yet a step: a touchpad's small moves add up to one.
type strandWheel struct {
	part  float32 // what was scrolled toward the next step
	steps int     // the steps the next frame takes
}

// strandWheelStep is how far a touchpad scrolls for a step along the strand; a mouse wheel's notch is one.
const strandWheelStep = 46

// take adds the scroll ev to the steps, and reports whether it was the strand's.
func (w *strandWheel) take(ev ui.InputEvent) bool {
	if ev.Kind != ui.InputScroll {
		return false
	}
	d := ev.DY
	if abs32(ev.DX) > abs32(d) {
		d = ev.DX
	}
	if !ev.Precise {
		switch {
		case d > 0:
			w.steps++
		case d < 0:
			w.steps--
		}
		return true
	}
	w.part += d
	for w.part >= strandWheelStep {
		w.part -= strandWheelStep
		w.steps++
	}
	for w.part <= -strandWheelStep {
		w.part += strandWheelStep
		w.steps--
	}
	return true
}

// strandSway is how many milliseconds the strand takes to sway about itself and back, at rest, all but the chosen
// file: a little way each side, so that the twist eases into the chosen file without a kink.
const strandSway = 9000

// strandPost is how high a file's post rises over the strand's middle, in DIPs at the chosen file's depth.
const strandPost = 1.75

// filesStrand draws the column of the files, items with row chosen, as the strand, in a cross w by h whose fixed point
// is ox, oy at zoom z. click is a file's click, more its right click, and step moves the choice, as the keys do. It
// returns how many files have a box for clicks.
func (a *app) filesStrand(c *ui.Context, items []crossItem, row int, key string, ox, oy, w, h, z float32, click, more, step func(i int)) int {
	// the wheel's steps since the last frame, taken as the keys are: not while the panel at the right, a dialog, a
	// menu or a name being typed has them
	if n := a.vault.strand.steps; n != 0 {
		a.vault.strand.steps = 0
		if a.pane().crossPick == nil && !a.modal() && !a.ctx.open && a.renaming == nil && !c.FocusTakesText() {
			step(row + n)
			c.Invalidate()
		}
	}
	tz := cross.TextZoom(z)
	top := oy + cross.ItemTop*z
	mo := a.strandMoves(c, items, row, key)
	// the chosen file's middle: right of what is written about it, under where the chosen row is
	mx := ox + max(250*z, min(430*z, 0.42*(w-ox)))
	my := top + 205*z
	g := strandGeomAt(z, w-mx)
	if mo.in < 1 { // coming in, it opens out from the chosen file to both its ends
		from, to := strandSpan(g)
		g.reveal = easeInOut3(mo.in) * (max(-from, to) + 1)
	}

	box := ui.Box(c.Key("files-strand:" + key)).Absolute().Left(0).Top(0).Right(0).Bottom(0).
		HandleInput(func(ev ui.InputEvent) bool {
			took := false
			a.do(func() error { took = a.vault.strand.take(ev); return nil })
			return took
		})
	at := float32(row)
	if fx.still || fx.noShaders {
		at = box.Jump("at", at)
	} else {
		at = box.AnimateTo("at", at, strandGlide)
	}
	n := len(items)
	tints := make([]ui.Color, n)
	for i, it := range items {
		tints[i] = crossInk
		if it.tint != nil {
			tints[i] = *it.tint
		}
	}
	from, to := strandWindow(at, n)
	posts := make([]strandMark, 0, to-from)
	for i := from; i < to; i++ {
		s := float32(i) - at
		lift := strandLift(s)
		cx, cy, cz := strandCenter(s*g.fileLen(), g)
		cz += 34 * z * strandSwell(s)
		bx, by, bf, ok := strandProject([3]float32{cx, cy, cz}, g)
		tx, ty, _, ok2 := strandProject([3]float32{cx, cy - strandPost*g.half*(1+0.12*lift), cz}, g)
		if !ok || !ok2 {
			continue
		}
		posts = append(posts, strandMark{i: i, s: s, bx: mx + bx, by: my + by, tx: mx + tx, ty: my + ty, f: bf})
	}
	hover := -1 // the file under the pointer, found as the boxes over them are built, before the strand is painted
	box.Children(func() {
		ui.Box(c.Key("strand-paint")).Absolute().Left(0).Top(0).Right(0).Bottom(0).PassThrough().
			Draw(func(p *ui.Painter, _ ui.Rect) {
				drift := float32(0)
				if rowLightMoves() { // the strand sways slowly about itself as the wave moves
					t := float64(p.Now().UnixMilli()%strandSway) / strandSway
					drift = 30 * float32(math.Sin(2*math.Pi*t))
					p.AnimationFrameRate(30)
					mo.motes = true
				}
				mo.hover = hover
				paintStrand(p, g, at, drift, n, tints, mo, mx, my, top-24*z, z)
				paintStrandPosts(p, g, posts, drift, tints, mo, mx, my, z)
			})
		// a box with no look over each file near the chosen one, from its post's top to under the strand, as wide as
		// the room to its neighbours: its clicks and its name; the farthest first, so that the nearer are over them
		for k := len(posts) - 1; k >= 0; k-- {
			m := posts[k]
			half := 60 * z * m.f
			if k > 0 {
				half = min(half, (m.bx-posts[k-1].bx)/2)
			}
			if k+1 < len(posts) {
				half = min(half, (posts[k+1].bx-m.bx)/2)
			}
			half = max(half, 9*z)
			i := m.i
			it := items[i]
			hit := ui.Box(c.Key("strand-file:" + it.key)).Absolute().Left(m.bx - half).Top(m.ty - 34*z).Width(2 * half).
				Height(m.by - m.ty + g.half*1.2*m.f + 34*z).Role(ui.RoleButton).Label(it.label).Cursor(ui.CursorPointer)
			if hit.Hovered() {
				hover = i
			}
			if hit.Clicked() {
				click(i)
			}
			if it.menu != nil && hit.RightClicked() {
				more(i)
			}
		}
		a.strandNames(c, items, posts, g, row, hover, z, tz)
		if row < n {
			var post *strandMark
			for k := range posts {
				if posts[k].i == row {
					post = &posts[k]
				}
			}
			a.strandInfo(c, items[row], row, n, ox-46*z, top, mx, post, mo, z, tz)
		}
	})
	return len(posts)
}

// strandNames writes the names of the files near the chosen one over their posts, small, a little faint, as faint
// as the post is far; the chosen file's is written at the left. A name that would run into the one before it, as
// the posts come closer together into the distance, is left out.
func (a *app) strandNames(c *ui.Context, items []crossItem, posts []strandMark, g strandGeom, row, hover int, z, tz float32) {
	right := float32(math.Inf(-1)) // where the last name written ends
	for k, m := range posts {
		on := strandLift(m.s)
		fog := strandPostFog(m) * (1 - on) * strandOpen(m.s+0.5*sign32(m.s), g.reveal)
		if m.i == hover {
			fog = min(1, fog*1.35)
		}
		if m.i == row { // the chosen file's is at the left; as it comes to the front, its diamond rings where its name was
			continue
		}
		if fog <= 0.02 {
			continue
		}
		size := stepped(12*tz*max(0.8, min(1.1, m.f)), 0.5)
		label := items[m.i].label
		w := min(170*z, float32(len([]rune(label)))*size*0.58)
		if m.tx-w/2 < right+14*z || k+1 < len(posts) && m.tx+w/2 > posts[k+1].tx-16*z {
			continue // it would run into the name before it, or over the next post's diamond
		}
		right = m.tx + w/2
		ui.Box(c.Key("strand-name:" + items[m.i].key)).Absolute().Left(m.tx - 90*z).Top(m.ty - 30*z).Width(180 * z).
			AlignItems(ui.Center).PassThrough().Children(func() {
			ui.Text(c, label).FontSize(size).FontWeight(500).TextColor(crossInk.Alpha(0.78*fog)).MaxLines(1).
				MaxWidth(170*z).TextShadow(0, 0, 6, crossBloom(1, 0.35*fog))
		})
	}
}

// strandPostFog is how much of the post m is seen: as much as the strand under it, fading out at the last posts and
// toward the viewer before the chosen file.
func strandPostFog(m strandMark) float32 {
	fog := strandFog(m.f) * clamp01f(1-(abs32(m.s)-strandAhead+1.5)/1.5)
	if m.s < 0 {
		fog *= clamp01f(1 + m.s*0.6)
	}
	return fog
}

// strandLook is what the strand keeps between frames for its motions: the last frame it was built in and its column,
// when it came in, the file chosen last and when it was.
type strandLook struct {
	seen     uint64
	key      string
	inAt     time.Time
	row      int
	chosenAt time.Time
}

// strandMoves is what moves on the strand of the column key, row chosen, in this frame, with its sounds: built after a
// frame without it, it comes in, unrolling with its bells climbing; a file chosen has the light run over it and rings
// its kind's bell. A frame is asked for while either moves; with reduced motion neither does.
func (a *app) strandMoves(c *ui.Context, items []crossItem, row int, key string) strandMotion {
	lk := &a.vault.look
	now := c.Now()
	if lk.seen+1 < a.frameSeq || lk.key != key {
		lk.key, lk.inAt, lk.row, lk.chosenAt = key, now, row, now.Add(-strandFlash)
		a.sound(cross.CueUnroll)
	}
	lk.seen = a.frameSeq
	if row != lk.row {
		lk.row, lk.chosenAt = row, now
		kind := -1
		if row < len(items) && strings.HasPrefix(items[row].key, "file:") {
			kind = int(vaultKindOf(items[row].label))
		}
		a.soundPitched(cross.CueStrand, cross.StrandNote(kind))
	}
	mo := strandMotion{in: 1, flash: 1, row: row, hover: -1}
	if fx.still {
		return mo
	}
	mo.in = clamp01f(float32(now.Sub(lk.inAt)) / float32(strandUnroll))
	mo.flash = clamp01f(float32(now.Sub(lk.chosenAt)) / float32(strandFlash))
	if mo.in < 1 || mo.flash < 1 {
		c.After(16 * time.Millisecond)
	}
	return mo
}

// strandMark is a file's post on the window: the file's place in the column and on the strand, where it rises from
// the strand and where its top is, and how large it shows against the chosen file's depth.
type strandMark struct {
	i              int
	s              float32
	bx, by, tx, ty float32
	f              float32
}

// strandMotion is what moves on the strand in a frame: how far it has come in (0 to 1), how far the light that runs
// over a file as it is chosen has gone (0 to 1, 1 when it is over), the chosen file and the one under the pointer
// (-1 for none), and whether motes drift along it.
type strandMotion struct {
	in, flash  float32
	row, hover int
	motes      bool
}

// The strand's motions' times: its coming in, and the light over a file chosen.
const (
	strandUnroll = 1100 * time.Millisecond
	strandFlash  = 520 * time.Millisecond
)

// easeOut3 is v eased out, as a cubic: quick, then slowing to its end.
func easeOut3(v float32) float32 { v = 1 - clamp01f(v); return 1 - v*v*v }

// easeInOut3 is v eased in and out, as a cubic: slow from its start, quick in its middle, slow to its end.
func easeInOut3(v float32) float32 {
	v = clamp01f(v)
	if v < 0.5 {
		return 4 * v * v * v
	}
	w := -2*v + 2
	return 1 - w*w*w/2
}

// paintStrand paints the strand about the chosen file's middle mx, my, the strand at at among n files, each file in
// tints of its kind: a glow behind the chosen file; its blades from the farthest to the nearest, each a pane of glass
// lit at its two ends and clear between them, as lit as it faces the light, its back a deeper blue, the chosen file's
// white and of its color; and its two edges, threads of light along the blades' ends that wind about each other with
// the twist. Over the cross's bar, above ceil, it fades out. drift sways the strand about itself, all but the chosen
// file, as the wave moves under it.
func paintStrand(p *ui.Painter, g strandGeom, at, drift float32, n int, tints []ui.Color, mo strandMotion, mx, my, ceil, z float32) {
	from, to := strandSpan(g)
	type shown struct {
		pts       [4][2]float32
		z         float32
		lit, side ui.Color
		angle     float32
		edge      ui.Color
	}
	var blades []shown
	step := float32(1.0 / (strandBlades + strandSpace))
	// the glow behind the chosen file: where the strand is at the nearest file's middle, in its color
	if near := int(math.Round(float64(at))); near >= 0 && near < n {
		s := float32(near) - at
		if k := strandLift(s) * strandOpen(0, g.reveal) * (1 + 0.7*(1-mo.flash)); k > 0.01 {
			cx, cy, cz := strandCenter(s*g.fileLen(), g)
			if x, y, f, ok := strandProject([3]float32{cx, cy, cz}, g); ok {
				r := g.half * 2.6 * f
				col := tints[near].Mix(crossInk, 0.35)
				p.FillRadialGradient(ui.Rect{X: mx + x - r, Y: my + y - r, W: 2 * r, H: 2 * r}, ui.RadialGradient{Radius: r,
					Stops: []ui.GradientStop{{Color: col.Alpha(min(0.5, 0.3*k)), At: 0}, {Color: col.Alpha(0.1 * k), At: 0.45}, {Color: col.Alpha(0), At: 1}}}, r)
			}
		}
	}
	// the blades: the file they are of and their place in it, along the strand from the chosen file's middle
	first := int(math.Floor(float64(at+from))) - 1
	last := int(math.Ceil(float64(at + to)))
	for file := first; file <= last; file++ {
		s := float32(file) - at
		lift := strandLift(s)
		real := file >= 0 && file < n
		tint := crossInk
		if real {
			tint = tints[file]
		}
		for k := range strandBlades {
			u := s + (float32(k)-(strandBlades-1)/2)*step
			if u < from || u > to {
				continue
			}
			l := u * g.fileLen()
			bl := strandBladeAt(l, drift, z, g)
			var sh shown
			fog := float32(1)
			ok := true
			for j, q := range bl.pts {
				x, y, f, in := strandProject(q, g)
				if !in {
					ok = false
					break
				}
				sh.pts[j] = [2]float32{mx + x, my + y}
				fog = min(fog, strandFog(f))
			}
			fog *= strandOpen(u, g.reveal)
			if !ok || fog <= 0.01 {
				continue
			}
			// over the bar, it fades out
			hi := min(min(sh.pts[0][1], sh.pts[1][1]), min(sh.pts[2][1], sh.pts[3][1]))
			fog *= clamp01f((hi - ceil + 40*z) / (80 * z))
			if fog <= 0.01 {
				continue
			}
			sh.z = bl.z
			lit := bl.lit
			col := ui.RGB(214, 228, 255)
			alpha := 0.1 + 0.34*lit
			if bl.face < 0 { // its back: a deeper blue
				col = ui.RGB(110, 140, 240)
				alpha *= 0.7
			}
			if !real {
				alpha *= 0.4
			}
			if lift > 0 { // the chosen file's: white, a little of its kind's color
				col = col.Mix(crossInk.Mix(tint, 0.34), lift)
				alpha += (0.72 - alpha) * lift
			}
			glint := float32(0) // the light running over a file just chosen, from its left to its right
			if file == mo.row && mo.flash < 1 {
				band := -0.75 + 1.5*easeOut3(mo.flash)
				d := (u - s - band) / 0.17
				glint = float32(math.Exp(-float64(d*d))) * (1 - mo.flash*0.5)
				alpha += (1 - alpha) * 0.8 * glint
				col = col.Mix(crossInk, 0.85*glint)
			}
			if file == mo.hover && file != mo.row { // under the pointer: a little lit
				alpha += 0.12
			}
			alpha *= fog
			sh.lit = col.Alpha(min(1, alpha*1.5))
			sh.side = col.Alpha(alpha * 0.35)
			// the line from one end of the blade to the other, on the window
			ax, ay := (sh.pts[0][0]+sh.pts[1][0])/2, (sh.pts[0][1]+sh.pts[1][1])/2
			bx, by := (sh.pts[2][0]+sh.pts[3][0])/2, (sh.pts[2][1]+sh.pts[3][1])/2
			sh.angle = float32(math.Atan2(float64(ax-bx), float64(by-ay)) * 180 / math.Pi)
			sh.edge = ui.RGBA(255, 255, 255, min(1, (0.3+0.5*lit+0.2*lift+0.6*glint)*fog))
			blades = append(blades, sh)
		}
	}
	slices.SortStableFunc(blades, func(x, y shown) int {
		switch {
		case x.z < y.z:
			return -1
		case x.z > y.z:
			return 1
		}
		return 0
	})
	var path ui.Path
	for _, b := range blades {
		path.Reset().MoveTo(b.pts[0][0], b.pts[0][1]).LineTo(b.pts[1][0], b.pts[1][1]).
			LineTo(b.pts[2][0], b.pts[2][1]).LineTo(b.pts[3][0], b.pts[3][1]).Close()
		p.FillPathGradient(&path, ui.LinearGradient{Angle: b.angle, Stops: []ui.GradientStop{
			{Color: b.lit, At: 0}, {Color: b.side, At: 0.3}, {Color: b.side, At: 0.7}, {Color: b.lit, At: 1}}})
		// its two ends, lit
		p.StrokePolyline([][2]float32{b.pts[0], b.pts[1]}, 1.2, b.edge)
		p.StrokePolyline([][2]float32{b.pts[2], b.pts[3]}, 1.2, b.edge)
	}
	paintStrandEdges(p, g, at, drift, n, mx, my, ceil, z, from, to)
	if mo.motes {
		paintStrandMotes(p, g, drift, mx, my, ceil, z, from, to)
	}
}

// strandMoteCount is how many motes of light drift along the strand.
const strandMoteCount = 46

// paintStrandMotes paints motes of light drifting along the strand from from to to files from the chosen one, each at
// its own pace and its own place across it, a little off its face, twinkling, as the wave's specks do.
func paintStrandMotes(p *ui.Painter, g strandGeom, drift, mx, my, ceil, z, from, to float32) {
	t := float64(p.Now().UnixMilli()%1_000_000) / 1000
	span := float64(to - from)
	for i := range strandMoteCount {
		h := func(k int) float64 { // a fixed number from 0 to 1 for the mote and k
			v := math.Sin(float64(i*97+k*31)+0.5) * 43758.5453
			return v - math.Floor(v)
		}
		pace := 0.06 + 0.1*h(1) // files a second, toward the far end
		u := float32(math.Mod(h(2)*span+t*pace, span)) + from
		across := float32(h(3)*2 - 1)
		cen, _, w, half := strandFrame(u*g.fileLen(), drift, z, g)
		q := add3(cen, scale3(w, across*half*1.05))
		q[2] += float32(h(4)*2-1) * 14 * z
		x, y, f, ok := strandProject(q, g)
		if !ok {
			continue
		}
		x, y = mx+x, my+y
		twinkle := float32(0.5 + 0.5*math.Sin(t*(1.5+2*h(5))+6.28*h(6)))
		k := strandFog(f) * clamp01f((y-ceil+40*z)/(80*z)) * clamp01f(min(u-from, to-u)/1.5) * strandOpen(u, g.reveal) * (0.25 + 0.75*twinkle)
		if k < 0.02 {
			continue
		}
		r := (0.9 + 1.3*float32(h(7))) * z * max(0.6, min(1.6, f))
		glow := r * 4
		p.FillRadialGradient(ui.Rect{X: x - glow, Y: y - glow, W: 2 * glow, H: 2 * glow}, ui.RadialGradient{Radius: glow,
			Stops: []ui.GradientStop{{Color: ui.RGBA(200, 220, 255, 0.3*k), At: 0}, {Color: ui.RGBA(200, 220, 255, 0), At: 1}}}, glow)
		p.Fill(ui.Rect{X: x - r, Y: y - r, W: 2 * r, H: 2 * r}, ui.RGBA(255, 255, 255, 0.85*k), r)
	}
}

// paintStrandEdges paints the strand's two edges from from to to files from the chosen one: threads of light along
// it, where its blades end and through the room between files, followed in small steps so that they curve as the
// strand twists and swells, never cornered, and wind about each other.
func paintStrandEdges(p *ui.Painter, g strandGeom, at, drift float32, n int, mx, my, ceil, z, from, to float32) {
	var edges [2][][3]float32 // each edge's points on the window, with how much of it is seen
	stepU := g.pitch / 3 / g.fileLen()
	lightDir := norm3([3]float32{-0.35, -0.7, 0.62})
	for u := from; u <= to; u += stepU {
		l := u * g.fileLen()
		cen, t, w, half := strandFrame(l, drift, z, g)
		lit := abs32(dot3(cross3(w, t), lightDir))
		file := int(math.Round(float64(u + at)))
		k := 0.45 + 0.55*lit
		if file < 0 || file >= n {
			k *= 0.55
		}
		open := strandOpen(u, g.reveal)
		for e := range 2 {
			q := add3(cen, scale3(w, float32(1-2*e)*half))
			x, y, f, ok := strandProject(q, g)
			if !ok {
				edges[e] = append(edges[e], [3]float32{0, 0, -1})
				continue
			}
			x, y = mx+x, my+y
			edges[e] = append(edges[e], [3]float32{x, y, k * open * strandFog(f) * clamp01f((y-ceil+40*z)/(80*z))})
		}
	}
	// in runs of a few steps, each as bright as its middle: one stroke a run, not one a step
	const run = 4
	for _, edge := range edges {
		for i := 0; i+1 < len(edge); i += run {
			j := min(len(edge)-1, i+run)
			k := edge[(i+j)/2][2]
			pts := make([][2]float32, 0, run+1)
			for _, e := range edge[i : j+1] {
				if e[2] < 0 {
					pts = pts[:0]
					break
				}
				pts = append(pts, [2]float32{e[0], e[1]})
			}
			if k < 0.01 || len(pts) < 2 {
				continue
			}
			p.StrokePolyline(pts, 3.5, ui.RGBA(170, 200, 255, 0.08*k))
			p.StrokePolyline(pts, 1.1, ui.RGBA(255, 255, 255, 0.5*k))
		}
	}
}

// paintStrandPosts paints the posts over the files near the chosen one, the strand about mx, my turned by drift: a
// thread of light up from the strand's upper edge at the file's middle and a diamond at its top, the chosen file's
// larger, filled and glowing in its kind's color, the others hollow and as faint as they are far.
func paintStrandPosts(p *ui.Painter, g strandGeom, posts []strandMark, drift float32, tints []ui.Color, mo strandMotion, mx, my, z float32) {
	var path ui.Path
	for _, m := range posts {
		on := strandLift(m.s)
		fog := strandPostFog(m) * strandOpen(m.s+0.5*sign32(m.s), g.reveal)
		if m.i == mo.hover && m.i != mo.row {
			fog = min(1, fog*1.6)
		}
		if fog <= 0.01 {
			continue
		}
		// from the strand's upper edge: the highest corner of the file's middle blade
		base := m.by
		bl := strandBladeAt(m.s*g.fileLen(), drift, z, g)
		for _, q := range bl.pts {
			if _, y, _, ok := strandProject(q, g); ok {
				base = min(base, my+y)
			}
		}
		if base > m.ty {
			p.StrokePolyline([][2]float32{{m.tx, base}, {m.tx, m.ty}}, 1, ui.RGBA(255, 255, 255, (0.22+0.5*on)*fog))
		}
		r := (4.5 + 3.5*on) * z * max(0.7, min(1.2, m.f))
		if m.i == mo.row && mo.flash < 1 { // chosen: it swells and gives off a ring of light
			pop := float32(math.Sin(math.Pi * float64(min(1, mo.flash*2.2))))
			r *= 1 + 0.55*pop
			ring := r * (1.3 + 4.5*easeOut3(mo.flash))
			var circle ui.Path
			circle.Circle(m.tx, m.ty, ring)
			p.StrokePath(&circle, 1.2, tints[m.i].Mix(crossInk, 0.5).Alpha(0.6*(1-mo.flash)*fog))
		}
		path.Reset().MoveTo(m.tx, m.ty-r).LineTo(m.tx+r, m.ty).LineTo(m.tx, m.ty+r).LineTo(m.tx-r, m.ty).Close()
		if on > 0.01 {
			glow := r * 4
			p.FillRadialGradient(ui.Rect{X: m.tx - glow, Y: m.ty - glow, W: 2 * glow, H: 2 * glow}, ui.RadialGradient{Radius: glow,
				Stops: []ui.GradientStop{{Color: tints[m.i].Mix(crossInk, 0.4).Alpha(0.55 * on * fog), At: 0}, {Color: tints[m.i].Alpha(0), At: 1}}}, glow)
			p.FillPath(&path, crossInk.Alpha(on*fog))
		}
		p.StrokePath(&path, 1.2, ui.RGBA(255, 255, 255, (0.55+0.45*on)*fog))
	}
}

// strandInfo is what is said of the chosen item it, at x, y at the left of the strand, whose chosen file's middle is
// at mx: its picture, and beside it, as the PS3 wrote the chosen row's, where it is among the n, its name, large and
// lit, and under it a file's kind, size, folder and when it was put in, or another item's line; a line of light runs
// from under its name to the chosen file's post.
func (a *app) strandInfo(c *ui.Context, it crossItem, at, n int, x, y, mx float32, post *strandMark, mo strandMotion, z, tz float32) {
	width := max(120*z, mx-x-70*z)
	ui.Row(c.Key("strand-info")).Absolute().Left(x).Top(y).Width(width).Gap(16 * z).AlignItems(ui.Start).IgnoreInput(true).
		Children(func() {
			ui.Box(c.Key("strand-info-glyph:" + it.key)).Shrink(0).
				Transition(ui.ElementTransition{Duration: 200 * time.Millisecond, Ease: ui.EaseOut, Enter: &ui.Motion{Scale: 0.85, Opacity: 0}}).
				Children(func() { a.crossGlyph(c, it, 62*z) })
			ui.Column(c.Key("strand-info:" + it.key)).Gap(5 * tz).MinWidth(0).Grow(1).Shrink(1).
				Transition(ui.ElementTransition{Duration: 200 * time.Millisecond, Ease: ui.EaseOut, Enter: &ui.Motion{X: -10, Opacity: 0}}).
				Children(func() {
					ui.Text(c, itoa(at+1)+" / "+itoa(n)).FontSize(11.5 * tz).FontWeight(600).TextColor(crossInk.Alpha(0.5)).
						FontFeatures("tnum").LetterSpacing(0.6).NoWrap()
					ui.Text(c, it.label).FontSize(stepped(24*tz, 0.5)).FontWeight(600).TextColor(crossInk).MaxLines(1).
						MinWidth(0).TextShadow(0, 0, 10, crossBloom(1, 0.55))
					v, file := a.vaultEntry(strings.TrimPrefix(it.key, "file:"))
					if !file || !strings.HasPrefix(it.key, "file:") {
						if it.sub != "" {
							ui.Text(c, it.sub).FontSize(13.5 * tz).TextColor(crossInk.Alpha(0.72)).MaxLines(2)
						}
						return
					}
					bits := []string{vaultType(v.Name), bytesText(v.Size)}
					if v.Group != "" {
						bits = append(bits, v.Group)
					}
					ui.Text(c, strings.Join(bits, "  ·  ")).FontSize(13.5 * tz).FontWeight(500).TextColor(crossInk.Alpha(0.78)).MaxLines(1)
					ui.Text(c, locales.FilesAddedAgo(ago(v.Added, a.clock()))).FontSize(12.5 * tz).TextColor(crossInk.Alpha(0.55)).MaxLines(1)
				})
		})
	if post == nil {
		return
	}
	// the line of light from under the name to the chosen file's post, fading in from the left
	lx, ly := x+78*z, y+62*z
	ui.Box(c.Key("strand-info-line")).Absolute().Left(0).Top(0).Right(0).Bottom(0).PassThrough().
		Draw(func(p *ui.Painter, _ ui.Rect) {
			if post.tx-lx < 20*z {
				return
			}
			// drawn out from the name toward the post as a file is chosen, and as the strand comes in
			reach := easeOut3(min(mo.flash*1.4, mo.in*1.2))
			var line ui.Path
			line.MoveTo(lx, ly).LineTo(post.tx-30*z, ly).LineTo(post.tx-12*z, post.ty).Trim(0, reach)
			p.StrokePath(&line, 3, ui.RGBA(170, 200, 255, 0.08))
			p.StrokePath(&line, 1, ui.RGBA(255, 255, 255, 0.42))
		})
}

// The small vector arithmetic of the strand.

func add3(a, b [3]float32) [3]float32 { return [3]float32{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func sub3(a, b [3]float32) [3]float32 { return [3]float32{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func scale3(a [3]float32, k float32) [3]float32 {
	return [3]float32{a[0] * k, a[1] * k, a[2] * k}
}
func dot3(a, b [3]float32) float32 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func cross3(a, b [3]float32) [3]float32 {
	return [3]float32{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func norm3(a [3]float32) [3]float32 {
	l := float32(math.Sqrt(float64(dot3(a, a))))
	if l == 0 {
		return a
	}
	return scale3(a, 1/l)
}

// sign32 is v's sign: -1, 0 or 1.
func sign32(v float32) float32 {
	switch {
	case v < 0:
		return -1
	case v > 0:
		return 1
	}
	return 0
}
