package cross

import (
	"math"
	"slices"
	"testing"
	"time"
)

func at(h, m int, month time.Month) time.Time {
	return time.Date(2026, month, 3, h, m, 0, 0, time.Local)
}

func TestNightPart(t *testing.T) {
	for _, c := range []struct {
		h    int
		want float32
	}{{1, 1}, {12, 0}, {18, 0}, {23, 1}} {
		if got := NightPart(at(c.h, 0, time.December)); got != c.want {
			t.Errorf("NightPart at %d:00 = %v, want %v", c.h, got, c.want)
		}
	}
	if k := NightPart(at(19, 25, time.December)); k < 0.2 || k > 0.8 {
		t.Errorf("NightPart at 19:25 = %v, want it on its way", k)
	}
}

func TestGroundColoring(t *testing.T) {
	if len(Colorings) != 13 {
		t.Fatalf("%d colorings, want 13", len(Colorings))
	}
	if Ground(0, at(12, 0, time.December)) != Ground(99, at(12, 0, time.March)) || Ground(0, at(12, 0, time.May)) == Ground(12, at(12, 0, time.May)) {
		t.Error("the wave's own coloring, and an unknown one, is not Midnight")
	}
	if Ground(Month, at(12, 0, time.December)) != Ground(12, at(12, 0, time.December)) {
		t.Error("the month's coloring in December is not the twelfth")
	}
	if Ground(Month, at(12, 0, time.January)) != Ground(1, at(12, 0, time.December)) {
		t.Error("the month's coloring in January is not the first")
	}
	for _, v := range Ground(0, at(12, 0, time.June)) {
		if v > 0.45 {
			t.Fatalf("Midnight has a color of %v: not dark", v)
		}
	}
	// Twilight has a number of its own, after the month's, and is violet: more red and blue in it than green
	if Shimmer != Month+1 || Ground(Shimmer, at(12, 0, time.May)) == Ground(0, at(12, 0, time.May)) {
		t.Error("Twilight is not the coloring after the month's")
	}
	if g := Ground(Shimmer, at(12, 0, time.May)); g[12] <= g[13] || g[14] <= g[13] {
		t.Errorf("Twilight's middle is %v: not violet", g[12:])
	}
	day, night := Ground(8, at(12, 0, time.May)), Ground(8, at(1, 0, time.May))
	if day == night {
		t.Error("the ground is the same by day and by night")
	}
	for _, v := range day {
		if v < 0 || v > 1 {
			t.Fatalf("a color of the ground is %v, out of 0 to 1", v)
		}
	}
}

func TestGlide(t *testing.T) {
	var from, to [15]float32
	for i := range to {
		to[i] = 1
	}
	half := Glide(from, to, 450*time.Millisecond)
	if half[0] <= 0 || half[0] >= 1 {
		t.Errorf("a step of 450 ms glides to %v, want between", half[0])
	}
	if Glide(from, to, time.Hour) != Glide(from, to, 200*time.Millisecond) {
		t.Error("a long step glides further than 200 ms")
	}
}

func TestClock(t *testing.T) {
	var c Clock
	t0 := time.Unix(1000, 0)
	if c.Tick(t0) != Start+Frame {
		t.Error("the first tick is not a frame from the start")
	}
	if c.Tick(t0.Add(40*time.Millisecond)) != Start+Frame+40*time.Millisecond {
		t.Error("a tick does not move the clock by the time since the last")
	}
	if c.Tick(t0.Add(time.Hour)) != Start+2*Frame+40*time.Millisecond {
		t.Error("a tick after the wave was still jumps")
	}
}

func TestSpeck(t *testing.T) {
	a, b := SpeckAt(3, 10), SpeckAt(3, 10)
	if a != b {
		t.Error("a speck is not where it was at the same time")
	}
	if a == SpeckAt(4, 10) {
		t.Error("two specks are in one place")
	}
	for i := range Specks {
		s := SpeckAt(i, 123.4)
		if s.X < -1.1 || s.X > 1.1 || s.Light < 0 || s.Light > 1.12 || s.Size < 1.6 || s.Size > 5 {
			t.Fatalf("speck %d is %+v", i, s)
		}
	}
}

// TestToned checks that the colorings are brought down to Twilight's tone and no further: none brighter than it, a
// bright one darker than it was with its hue kept, and Black, darker already, as it was.
func TestToned(t *testing.T) {
	for i, c := range Colorings {
		got := Of(i+1, at(12, 0, time.May))
		for _, f := range [2][2]Field{{got.Day, Twilight.Day}, {got.Night, Twilight.Night}} {
			if b := brightness(f[0]); b > brightness(f[1])+0.5 {
				t.Errorf("coloring %d has a brightness of %v, more than Twilight's %v", i+1, b, brightness(f[1]))
			}
		}
		if brightness(c.Day) <= brightness(Twilight.Day) && got.Day != c.Day {
			t.Errorf("coloring %d, no brighter than Twilight, was changed", i+1)
		}
	}
	violet := Of(9, at(12, 0, time.May)).Day[4]
	if was := Colorings[8].Day[4]; violet[0] >= was[0] || violet[2] <= violet[1] || violet[0] <= violet[1] {
		t.Errorf("Violet's middle is %v from %v: not darker, or no longer violet", violet, was)
	}
	if Of(13, at(12, 0, time.May)) != Colorings[12] {
		t.Error("Black was changed")
	}
	if Of(Shimmer, at(12, 0, time.May)) != Twilight {
		t.Error("Twilight was changed")
	}
}

// TestScenes checks that the scenes are numbered after Twilight and are no colorings of the wave.
func TestScenes(t *testing.T) {
	if Aurora != Shimmer+1 || Last != Aurora+len(scenes)-1 {
		t.Fatalf("the scenes are %d to %d, after Twilight's %d", Aurora, Last, Shimmer)
	}
	for n := 0; n <= Last+1; n++ {
		if IsScene(n) != (n >= Aurora && n <= Last) {
			t.Errorf("IsScene(%d) = %v", n, IsScene(n))
		}
	}
	if Of(Lagoon, at(12, 0, time.May)) == Midnight {
		t.Error("a scene has no field of its own")
	}
}

func TestWindow(t *testing.T) {
	for _, c := range []struct{ row, total, from, to int }{{0, 3, 0, 3}, {500, 2000, 495, 510}, {1999, 2000, 1994, 2000}} {
		if from, to := Window(c.row, c.total); from != c.from || to != c.to {
			t.Errorf("Window(%d, %d) = %d, %d, want %d, %d", c.row, c.total, from, to, c.from, c.to)
		}
	}
}

func TestSlot(t *testing.T) {
	if Slot(4, 4) != 0 || Slot(6, 4) != 2 {
		t.Error("the chosen row and those after it are not under the bar in order")
	}
	if Slot(3, 4) >= -2 {
		t.Error("the row before the chosen one does not jump over the bar")
	}
}

func TestOrigin(t *testing.T) {
	if x, _ := Origin(400, 300); x != 240*Zoom(400) {
		t.Errorf("a small window's column is at %v, want %v", x, 240*Zoom(400))
	}
	if x, _ := Origin(4000, 300); x != 544 {
		t.Errorf("a wide window's column is at %v, want 544", x)
	}
	if _, y := Origin(1000, 1000); y != 230 {
		t.Errorf("the bar is at %v, want 230", y)
	}
}

// TestZoom: the cross is whole in a wide window and smaller in a narrow one, never below a phone's; its column stays
// right of the window's edge by more than a row's picture.
func TestZoom(t *testing.T) {
	if Zoom(1400) != 1 || Zoom(900) != 1 {
		t.Fatal("the cross is not whole in a wide window")
	}
	if z := Zoom(600); z >= 1 || z <= 0.62 {
		t.Fatalf("at 600 wide the zoom is %v", z)
	}
	if Zoom(320) != 0.62 {
		t.Fatalf("at 320 wide the zoom is %v", Zoom(320))
	}
	for _, w := range []float32{320, 375, 600, 900, 1400} {
		x, _ := Origin(w, 800)
		if z := Zoom(w); x-ItemLead*z < 0 {
			t.Fatalf("at %v wide a row starts left of the window: %v", w, x-ItemLead*z)
		}
	}
}

// TestCrossing: a row is whole under the bar and above it, and fades as it goes behind it, least in its middle,
// never out of sight, the more the nearer the middle.
func TestCrossing(t *testing.T) {
	for _, c := range []struct{ s, want float32 }{{0, 1}, {3, 1}, {-1 - BarGap, 1}, {-4, 1}, {-(1 + BarGap) / 2, CrossingLeast}} {
		if got := Crossing(c.s); abs(got-c.want) > 1e-6 {
			t.Errorf("Crossing(%v) = %v, want %v", c.s, got, c.want)
		}
	}
	last := float32(1)
	for s := float32(-0.1); s > -(1+BarGap)/2; s -= 0.1 {
		v := Crossing(s)
		if v <= 0 || v >= last {
			t.Errorf("Crossing(%v) = %v after %v: not fading smoothly", s, v, last)
		}
		last = v
	}
}

// TestRender: every cue is made, heard and never past full scale, the same each time; the fft's convolution is the
// plain one's.
func TestRender(t *testing.T) {
	for cue := range CueCount {
		s := Render(cue)
		peak := 0.0
		for _, v := range s {
			if v != v {
				t.Fatalf("cue %d has NaN", cue)
			}
			peak = max(peak, math.Abs(float64(v)))
		}
		if len(s) == 0 || len(s)%2 != 0 || peak < 0.02 || peak >= 1 {
			t.Errorf("cue %d: %d samples, peak %.3f", cue, len(s), peak)
		}
		if again := Render(cue); !slices.Equal(again, s) {
			t.Errorf("cue %d is not the same made again", cue)
		}
	}
	x, h := []float64{1, 2, 3, 0.5}, []float64{0.5, -1, 0.25}
	got := convolve(x, h)
	for i := range len(x) + len(h) - 1 {
		want := 0.0
		for j := range h {
			if k := i - j; k >= 0 && k < len(x) {
				want += x[k] * h[j]
			}
		}
		if math.Abs(got[i]-want) > 1e-9 {
			t.Fatalf("convolve[%d] = %v, want %v", i, got[i], want)
		}
	}
}

// TestCoin: the task's coin is read from its model: four parts' triangles, as wide as forma made it. Rendered, its
// open face shows in front, its middle the well of night, and its done one, emerald, once it is turned over.
func TestCoin(t *testing.T) {
	m := Coin()
	if len(m.Tris) < 200 || m.Width < 0.019 || m.Width > 0.021 {
		t.Fatalf("%d triangles, %v wide", len(m.Tris), m.Width)
	}
	cv := NewCanvas(64)
	at := func(x, y int) [4]uint8 {
		i := cv.Img.PixOffset(x, y)
		return [4]uint8(cv.Img.Pix[i : i+4])
	}
	m.Render(cv, 0, 0)
	if mid := at(32, 32); mid[3] != 255 || mid[2] < mid[0]+20 || mid[0] > 120 {
		t.Fatalf("the open face's middle is %v, not the well", mid)
	}
	if corner := at(0, 0); corner[3] != 0 {
		t.Fatalf("its corner is painted: %v", corner)
	}
	m.Render(cv, 180, 0)
	if side := at(16, 32); side[1] < side[0]+60 {
		t.Fatalf("the done face is %v, not emerald", side)
	}
}
