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

// The files on the cross lie along a strand in 3D: a ribbon of tiles of glass, twisted, that runs across the window
// in perspective. The chosen tile is at its front, square on to the viewer and lit; those after it go off to the
// right and away, turning along the twist until they are seen edge on, and the few before it go off to the left the
// same way. A glass panel under the chosen tile says what it is: its name, its kind, its size and its date, as the
// PS3's line of information did. The keys of the column move the choice, and the strand glides on a spring to bring
// the tile chosen to the front; with reduced motion or the shader effects off it stands still, in 3D all the same.
//
// The tiles are elements in MyGo's 3D: each is laid out in one box, about the camera's point, and its transform turns
// it about the strand (the twist), then about the vertical (the strand's heading), moves it to where it is along the
// strand and sees it in perspective from that point, so that every tile is seen by the one camera. They are built from
// the farthest to the nearest, which draws them back to front, and only those near the chosen one are built at all.

// strandGeom is the strand's size: a tile's side at the chosen one's depth, how far apart the tiles are along the
// strand in tiles' sides, and how far in front of the chosen tile the viewer is, all in DIPs.
type strandGeom struct {
	tile, gap, dist float32
}

// strandGeomAt is the strand's size at the cross's zoom z (cross.Zoom).
func strandGeomAt(z float32) strandGeom { return strandGeom{tile: 132 * z, gap: 1.1, dist: 900 * z} }

// The strand's shape: how far it turns away from the viewer after the chosen tile and before it (degrees, at most)
// and over how many tiles, and how far a tile twists about it (degrees, at most) and over how many tiles. The twist
// comes short of a right angle: the tiles far along are seen nearly edge on, never from behind, their names mirrored.
const (
	strandAfterTurn  = 58
	strandAfterSpan  = 2.2
	strandBeforeTurn = 60
	strandBeforeSpan = 1.2
	strandTwistMost  = 76
	strandTwistSpan  = 2.6
	// strandRise is how far the strand climbs for each tile's length along it, after the chosen tile, and strandFall
	// how far it drops before it: it sweeps across the window from low on the left to high on the right.
	strandRise = 0.14
	strandFall = 0.22
	// strandAhead and strandBehind are how many tiles after the chosen one and before it are built: those past them
	// have faded out (strandFade).
	strandAhead  = 10.5
	strandBehind = 2.6
)

// strandPose is a tile's place on the strand: its middle (x, y, z) in DIPs from the chosen tile's, z toward the
// viewer; its heading (yaw), degrees about the vertical, its right side going away for positive ones; its twist,
// degrees about the strand, its top going away for positive ones; and how square on to the viewer it is, from 0 edge on
// to 1.
type strandPose struct {
	x, y, z    float32
	yaw, twist float32
	face       float32
}

// strandHeading is the strand's heading s tiles along it from the chosen tile, in degrees: square on at the chosen one,
// turning away to either side of it.
func strandHeading(s float32) float32 {
	if s >= 0 {
		return strandAfterTurn * tanh32(s/strandAfterSpan)
	}
	return -strandBeforeTurn * tanh32(-s/strandBeforeSpan)
}

// strandTwist is how far a tile s tiles along the strand is twisted about it, in degrees: none at the chosen one, the
// tiles after it their tops going away and those before it their bottoms.
func strandTwist(s float32) float32 { return strandTwistMost * tanh32(s/strandTwistSpan) }

// strandAt is the pose of the tile s tiles along the strand from the chosen one, s a fraction while it glides: its
// middle is where the strand, followed from the chosen tile in short steps along its heading, has come to.
func strandAt(s float32, g strandGeom) strandPose {
	steps := int(math.Ceil(float64(abs32(s)) / 0.125))
	var x, z float64
	if steps > 0 {
		ds := float64(s) / float64(steps)
		for k := range steps {
			yaw := float64(strandHeading(float32((float64(k)+0.5)*ds))) * math.Pi / 180
			x += math.Cos(yaw) * ds
			z -= math.Sin(yaw) * ds
		}
	}
	step := float64(g.tile * g.gap)
	y := -strandRise * float64(s)
	if s < 0 {
		y = -strandFall * float64(s)
	}
	p := strandPose{x: float32(x * step), y: float32(y * step), z: float32(z * step), yaw: strandHeading(s), twist: strandTwist(s)}
	p.face = float32(math.Cos(float64(p.yaw)*math.Pi/180) * math.Cos(float64(p.twist)*math.Pi/180))
	return p
}

// transform is MyGo's transform of a tile at p, laid out about the camera's point, the chosen tile's middle dx, dy
// from it: twisted, turned to its heading, moved along the strand and seen from dist in front of the point.
func (p strandPose) transform(dx, dy, dist float32) ui.Transform {
	return ui.RotationX(p.twist).Then(ui.RotationY(p.yaw)).Then(ui.Translation3D(p.x+dx, p.y+dy, p.z)).Then(ui.Perspective(dist))
}

// strandProject is where the point lx, ly of a tile at p, from its middle in its own plane, shows, from the camera's
// point, as transform puts it; ok is false for a point behind the viewer.
func strandProject(p strandPose, lx, ly, dx, dy, dist float32) (x, y float32, ok bool) {
	st, ct := math.Sincos(float64(p.twist) * math.Pi / 180)
	sy, cy := math.Sincos(float64(p.yaw) * math.Pi / 180)
	// the twist, about the horizontal: the top goes away for a positive one (ui.RotationX)
	x1, y1, z1 := float64(lx), ct*float64(ly), st*float64(ly)
	// the heading, about the vertical: the right side goes away for a positive one (ui.RotationY)
	x2, z2 := cy*x1+sy*z1, -sy*x1+cy*z1
	// along the strand, then seen in perspective (ui.Perspective)
	x3, y3, z3 := x2+float64(p.x+dx), y1+float64(p.y+dy), z2+float64(p.z)
	w := 1 - z3/float64(dist)
	if w <= 1e-3 {
		return 0, 0, false
	}
	return float32(x3 / w), float32(y3 / w), true
}

// strandWindow is the tiles built of total, the strand at at (the chosen one's place, a fraction while it glides),
// from (included) to (excluded): those not faded out, so that a vault of thousands of files costs what one of twenty
// does.
func strandWindow(at float32, total int) (from, to int) {
	from = max(0, int(math.Floor(float64(at-strandBehind)))+1)
	to = min(total, int(math.Ceil(float64(at+strandAhead))))
	return from, max(from, to)
}

// strandFade is how much of a tile s tiles along the strand shows: whole near the chosen one, fading out toward the
// ends of the window, where it is no longer built.
func strandFade(s float32) float32 {
	if s >= 0 {
		return clamp01f((strandAhead - s) / 2.5)
	}
	return clamp01f((strandBehind + s) / 1.3)
}

// strandOrder is the order the tiles at poses are drawn in: the farthest first, so that the nearer cover them.
func strandOrder(poses []strandPose) []int {
	out := make([]int, len(poses))
	for i := range out {
		out[i] = i
	}
	slices.SortStableFunc(out, func(x, y int) int {
		switch {
		case poses[x].z < poses[y].z:
			return -1
		case poses[x].z > poses[y].z:
			return 1
		}
		return 0
	})
	return out
}

// strandGlide is the strand gliding to bring the tile chosen to the front: a spring, settling with a little give.
var strandGlide = ui.Animation{Spring: ui.SpringOptions{Duration: 460 * time.Millisecond, Bounce: 0.1}}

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

// filesStrand draws the column of the files, items with row chosen, as the strand, in a cross w by h whose fixed point
// is ox, oy at zoom z. click is a tile's click, more its right click, and step moves the choice, as the keys do. It
// returns how many tiles it built.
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
	g := strandGeomAt(z)
	tz := cross.TextZoom(z)
	// the chosen tile's middle, under the bar where the chosen row is, and the camera's point, up and to the right of
	// it, where the strand goes
	cx, cy := ox, oy+cross.ItemTop*z+g.tile/2
	vx, vy := cx+0.55*max(0, w-cx), cy-70*z
	dx, dy := cx-vx, cy-vy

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
	from, to := strandWindow(at, len(items))
	poses := make([]strandPose, to-from)
	for i := range poses {
		poses[i] = strandAt(float32(from+i)-at, g)
	}
	box.Children(func() {
		strandRails(c, float32(from)-at-0.5, float32(to-1)-at+0.5, g, vx, vy, dx, dy)
		for _, k := range strandOrder(poses) {
			i := from + k
			s := float32(i) - at
			if i == row { // the chosen tile's bloom, behind it and over those behind it
				a.strandBloom(c, poses[k], g, vx, vy, dx, dy, 1-min(1, abs32(s)))
			}
			a.strandTile(c, items[i], i == row, s, poses[k], g, vx, vy, dx, dy, tz, func() { click(i) }, func() { more(i) })
		}
		if row < len(items) {
			a.strandInfo(c, items[row], row, len(items), cx-g.tile/2, cy+g.tile/2+26*z, w, tz)
		}
	})
	return to - from
}

// strandTile is the tile of item it, s tiles along the strand at pose p, chosen when on: a pane of glass about its
// picture, its name along its foot, lit the more the nearer it is to the front, dimmed as it turns away.
func (a *app) strandTile(c *ui.Context, it crossItem, on bool, s float32, p strandPose, g strandGeom, vx, vy, dx, dy, tz float32, click, more func()) {
	fade := strandFade(s)
	if fade <= 0.01 {
		return
	}
	k := 1 - min(1, abs32(s)) // its light: whole at the front
	side := g.tile
	el := ui.Column(c.Key("strand-tile:"+it.key)).Absolute().Left(vx-side/2).Top(vy-side/2).Width(side).Height(side).
		Transform(p.transform(dx, dy, g.dist)).Radius(side*0.2).AlignItems(ui.Center).Justify(ui.Center).Gap(6*tz).
		Padding(0, 10*tz).Opacity(fade).Role(ui.RoleButton).Label(it.label).Cursor(ui.CursorPointer).
		LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: ui.RGBA(255, 255, 255, 0.13+0.17*k), At: 0}, {Color: ui.RGBA(255, 255, 255, 0.04+0.05*k), At: 0.55},
			{Color: ui.RGBA(255, 255, 255, 0.07+0.09*k), At: 1}}}).
		Border(1, ui.RGBA(255, 255, 255, 0.2+0.45*k))
	var litAt time.Time
	if on {
		cs := &a.pane().crossState
		if cs.crossLit != it.key {
			cs.crossLit, cs.crossLitAt = it.key, c.Now()
		}
		litAt = cs.crossLitAt
	}
	shade := 0.5 * (1 - p.face) // turned away from the light, it darkens
	el.DrawOver(func(pt *ui.Painter, r ui.Rect) {
		in := r.W * 0.16
		pt.FillGradient(ui.Rect{X: r.X + in, Y: r.Y, W: r.W - 2*in, H: 1}, lightLine(0.4+0.5*k), 0)
		pt.FillGradient(ui.Rect{X: r.X + in, Y: r.Y + r.H - 1, W: r.W - 2*in, H: 1}, lightLine(0.12+0.2*k), 0)
		if shade > 0.01 {
			pt.Fill(r, ui.RGBA(4, 8, 20, shade), r.W*0.2)
		}
		if on {
			paintTileSheen(pt, r, pt.Now().Sub(litAt))
		}
	})
	el.Children(func() {
		a.crossGlyph(c, it, side*0.46)
		ui.Text(c, it.label).FontSize(stepped(12.5*tz, 0.5)).FontWeight(560).TextColor(crossInk.Alpha(0.72 + 0.28*k)).
			MaxLines(1).MaxWidth(side - 20*tz)
	})
	if el.Clicked() {
		click()
	}
	if it.menu != nil && el.RightClicked() {
		more()
	}
}

// strandRailAt is how far from the strand's middle its two rails run, in tiles' sides: a little past the tiles' edges.
const strandRailAt = 0.6

// strandRail is a rail of the strand, side -1 its upper and 1 its lower, from s0 to s1 tiles along it: the points it
// shows at, from the camera's point, in short steps, each with how much of it shows there.
func strandRail(side, s0, s1 float32, g strandGeom, dx, dy float32) (pts [][3]float32) {
	for s := s0; s <= s1+1e-3; s += 0.2 {
		p := strandAt(s, g)
		if x, y, ok := strandProject(p, 0, side*strandRailAt*g.tile, dx, dy, g.dist); ok {
			ends := clamp01f(min(s-s0, s1-s) / 0.8) // it fades in and out at its ends, not cut
			pts = append(pts, [3]float32{x, y, ends * strandFade(s) * (0.35 + 0.65*abs32(p.face))})
		}
	}
	return pts
}

// strandRails draws the strand's two rails, from s0 to s1 tiles along it: thin lines of light along the tiles' upper
// and lower edges, a little past them, that twist with them and show the strand as one ribbon between the tiles and
// beyond them, fading out with them.
func strandRails(c *ui.Context, s0, s1 float32, g strandGeom, vx, vy, dx, dy float32) {
	rails := [2][][3]float32{strandRail(-1, s0, s1, g, dx, dy), strandRail(1, s0, s1, g, dx, dy)}
	ui.Box(c.Key("strand-rails")).Absolute().Left(0).Top(0).Right(0).Bottom(0).PassThrough().
		Draw(func(p *ui.Painter, _ ui.Rect) {
			for _, rail := range rails {
				for i := 1; i < len(rail); i++ {
					a, b := rail[i-1], rail[i]
					k := (a[2] + b[2]) / 2
					if k < 0.01 {
						continue
					}
					seg := [][2]float32{{vx + a[0], vy + a[1]}, {vx + b[0], vy + b[1]}}
					p.StrokePolyline(seg, 3.5, ui.RGBA(190, 210, 255, 0.08*k))
					p.StrokePolyline(seg, 1.2, ui.RGBA(255, 255, 255, 0.45*k))
				}
			}
		})
}

// strandBloom is the chosen tile's bloom, k from 0 to 1 as it comes to the front: a soft white light behind it, about
// its middle as the strand shows it.
func (a *app) strandBloom(c *ui.Context, p strandPose, g strandGeom, vx, vy, dx, dy, k float32) {
	if k <= 0.01 {
		return
	}
	x, y, ok := strandProject(p, 0, 0, dx, dy, g.dist)
	if !ok {
		return
	}
	r := g.tile * 1.15
	ui.Box(c.Key("strand-bloom")).Absolute().Left(vx + x - r).Top(vy + y - r).Width(2 * r).Height(2 * r).PassThrough().
		Draw(func(pt *ui.Painter, b ui.Rect) {
			pt.FillRadialGradient(b, ui.RadialGradient{Radius: r, Stops: []ui.GradientStop{
				{Color: ui.RGBA(255, 255, 255, 0.3*k), At: 0}, {Color: ui.RGBA(220, 232, 255, 0.12*k), At: 0.45},
				{Color: ui.RGBA(255, 255, 255, 0), At: 1}}}, r)
		})
}

// paintTileSheen paints over the chosen tile in r what passes over it, since it was chosen: a band of light across it
// once, and a star at its top corner as it is chosen and now and then after, as on the chosen row (paintRowSheen).
func paintTileSheen(p *ui.Painter, r ui.Rect, since time.Duration) {
	if !rowLightMoves() {
		return
	}
	busy := false
	if since < rowSheen {
		busy = true
		u := float32(since) / float32(rowSheen)
		e := 1 - (1-u)*(1-u)*(1-u)
		bw := r.W * 0.5
		x := r.X - bw + (r.W+2*bw)*e
		if fade := float32(math.Sin(math.Pi * float64(u))); fade > 0.005 {
			p.Clip(r, r.W*0.2, func() { paintSoftBand(p, x, r.Y+r.H/2, bw, r.H*0.9, 0.24*fade) })
		}
	}
	t := since - 120*time.Millisecond
	switch {
	case t < 0:
		busy = true
	case t%rowGlintEvery < rowGlint:
		busy = true
		u := float64(t%rowGlintEvery) / float64(rowGlint)
		paintGlint(p, r.X+r.W*0.86, r.Y+r.H*0.14, r.W*0.16*float32(math.Sin(math.Pi*u)), float32(45*u))
	}
	if busy {
		p.AnimationFrameRate(60)
	} else {
		p.After(rowGlintEvery - t%rowGlintEvery)
	}
}

// strandInfo is the panel of glass under the chosen tile, at x, y in a cross w wide: what it is, as the PS3's line of
// information said it. A file's name, its kind and size, its folder and when it was put in; another tile's name and
// what is said under it on the column. Where it is among the n tiles is at its right.
func (a *app) strandInfo(c *ui.Context, it crossItem, at, n int, x, y, w, tz float32) {
	pw := min(440*tz, max(0, w-x-24))
	panel := ui.Column(c.Key("strand-info")).Absolute().Left(x).Top(y).Width(pw).Padding(12*tz, 16*tz).Gap(8 * tz).
		IgnoreInput(true)
	xmbPanel(panel).Children(func() {
		ui.Column(c.Key("strand-info:" + it.key)).Gap(7 * tz).MinWidth(0).
			Transition(ui.ElementTransition{Duration: 180 * time.Millisecond, Ease: ui.EaseOut, Enter: &ui.Motion{Y: 6, Opacity: 0}}).
			Children(func() {
				ui.Row(c).Gap(10).AlignItems(ui.Center).MinWidth(0).Children(func() {
					ui.Text(c, it.label).FontSize(stepped(19*tz, 0.5)).FontWeight(600).TextColor(crossInk).MaxLines(1).
						MinWidth(0).Shrink(1).Grow(1).TextShadow(0, 0, 6, crossBloom(1, 0.5))
					ui.Text(c, itoa(at+1)+" / "+itoa(n)).FontSize(12 * tz).TextColor(crossInk.Alpha(0.55)).
						FontFeatures("tnum").NoWrap().Shrink(0)
				})
				v, file := a.vaultEntry(strings.TrimPrefix(it.key, "file:"))
				if !file || !strings.HasPrefix(it.key, "file:") {
					if it.sub != "" {
						ui.Text(c, it.sub).FontSize(13.5 * tz).TextColor(crossInk.Alpha(0.78)).MaxLines(2)
					}
					return
				}
				ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
					xmbBadge(c.Key("info-type"), vaultType(v.Name), crossInk)
					xmbBadge(c.Key("info-size"), bytesText(v.Size), crossInk)
					if v.Group != "" {
						xmbBadge(c.Key("info-group"), v.Group, crossInk)
					}
				})
				ui.Text(c, locales.FilesAddedAgo(ago(v.Added, a.clock()))).FontSize(13 * tz).TextColor(crossInk.Alpha(0.72)).MaxLines(1)
			})
	})
}

// tanh32 is v's hyperbolic tangent.
func tanh32(v float32) float32 { return float32(math.Tanh(float64(v))) }
