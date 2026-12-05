package cross

import (
	"math"
	"math/cmplx"
	"math/rand/v2"
)

// The cross's sounds, after iBox's (MIT, LICENSE-ibox): made here, no file and no console's own, a family tuned to D
// major's pentatonic scale. Each is of layers: a felt touch (a short breath of noise), a low body that gives the feel
// of a press, then one note or more, warm (glass, wood, a chime), all in one short room. Render makes one as samples.

// Cue is one of the cross's sounds.
type Cue int

// The cues, from the most discreet to the most present.
const (
	CueMove    Cue = iota // a row or a value passed to
	CueLimit              // a key that goes nowhere: the end of the column, of the bar
	CueTab                // another category
	CueBack               // out of a folder
	CueOpen               // a folder or a panel opened
	CueClose              // a panel left as it was
	CueEnter              // a screen opened
	CueConfirm            // a value kept
	CueOn                 // a switch turned on
	CueOff                // and off
	CueMenu               // a row's menu
	CueHome               // back to the cross
	CueDelete             // to the trash
	CueStrand             // a file passed to on the files' strand: a bell, pitched by the file's kind (StrandNote)
	CueUnroll             // the files' strand coming in: a breath rising and bells climbing the scale
	CueCount
)

// Rate is the samples' rate, a second's frames.
const Rate = 48000

// partial is a partial of a timbre: its frequency's ratio to the note's, its level, and how long it lasts, relative.
type partial struct{ ratio, level, decay float64 }

// The timbres: glass clear and round; the chime glass with a voice a little off it, which makes its tail shimmer; warm
// with an octave under it; wood short, on its octave down; soft for what goes back and closes.
var (
	glass = []partial{{1, 1, 1}, {2, 0.2, 0.5}, {2.76, 0.07, 0.3}}
	chime = []partial{{1, 1, 1}, {1.004, 0.4, 1}, {2, 0.18, 0.55}, {2.76, 0.08, 0.35}}
	warm  = []partial{{1, 1, 1}, {0.5, 0.3, 0.8}, {2, 0.2, 0.5}, {3, 0.06, 0.3}}
	wood  = []partial{{1, 1, 1}, {0.5, 0.2, 0.5}, {4, 0.12, 0.2}}
	soft  = []partial{{1, 1, 1}, {2, 0.1, 0.45}}
)

// voice is a layer of a cue: a note of a timbre, gliding into its frequency from from times it, or a breath of noise
// through a filter, which slides to slideTo.
type voice struct {
	noise         bool
	at, dur, gain float64
	attack        float64
	freq          float64
	timbre        []partial
	from, glide   float64
	filter        int // a noise's: lowpass, highpass, bandpass
	slideTo, q    float64
}

const (
	lowpass = iota
	highpass
	bandpass
)

// The notes of D major's pentatonic scale used, in Hz.
const (
	d4, fs4, a4, b4, d5, e5, fs5, a5, b5, d6 = 293.66, 369.99, 440, 493.88, 587.33, 659.26, 739.99, 880, 987.77, 1174.66
)

func note(f, at, dur, gain float64, t []partial) voice {
	return voice{freq: f, at: at, dur: dur, gain: gain, timbre: t, attack: 0.004}
}

func gliding(v voice, from, glide float64) voice { v.from, v.glide = from, glide; return v }

// tick is a touch: a grain of felt breath, never hissing, that marks the start.
func tick(at, gain, f float64) voice {
	return voice{noise: true, at: at, dur: 0.016, gain: gain, filter: bandpass, freq: f, q: 0.9, attack: 0.003}
}

// body is a small low knock, the feel of pressing on something.
func body(at, gain, from, to float64) voice {
	return voice{freq: to, from: from / to, glide: 0.045, at: at, dur: 0.085, gain: gain, timbre: soft, attack: 0.004}
}

// whoosh is a breath of air sliding from one frequency to another.
func whoosh(at, dur, from, to, gain float64) voice {
	return voice{noise: true, at: at, dur: dur, gain: gain, filter: bandpass, freq: from, slideTo: to, q: 1.2, attack: dur * 0.35}
}

// voices are each cue's layers.
var voices = [CueCount][]voice{
	CueMove:  {tick(0, 0.016, 1900), note(d5, 0, 0.065, 0.07, wood)},
	CueLimit: {tick(0, 0.022, 1600), body(0, 0.1, 210, 115), gliding(note(a4, 0, 0.09, 0.085, warm), 1.18, 0.022)},
	CueTab:   {tick(0, 0.018, 1900), note(fs5, 0, 0.06, 0.08, wood), note(a5, 0.04, 0.13, 0.085, wood)},
	CueBack:  {note(a5, 0, 0.12, 0.09, soft), note(d5, 0.055, 0.22, 0.11, warm), body(0.055, 0.05, 190, 105)},
	CueOpen: {whoosh(0, 0.2, 400, 1800, 0.03), note(a4, 0, 0.14, 0.085, warm), note(d5, 0.045, 0.16, 0.09, warm),
		note(a5, 0.09, 0.36, 0.105, glass)},
	CueClose: {whoosh(0, 0.14, 1700, 500, 0.022), note(a5, 0, 0.1, 0.07, soft), note(d5, 0.04, 0.12, 0.085, soft),
		note(a4, 0.08, 0.2, 0.1, warm)},
	CueEnter: {whoosh(0, 0.22, 350, 2000, 0.05), body(0, 0.08, 190, 105), note(d5, 0, 0.12, 0.09, warm),
		note(a5, 0.05, 0.14, 0.09, glass), note(d6, 0.1, 0.32, 0.08, glass)},
	CueConfirm: {tick(0, 0.025, 1900), body(0, 0.08, 190, 105), note(d5, 0, 0.18, 0.1, warm), note(fs5, 0.05, 0.2, 0.1, chime),
		note(a5, 0.1, 0.4, 0.115, chime), note(d6, 0.1, 0.4, 0.04, soft)},
	CueOn: {tick(0, 0.03, 1700), body(0, 0.09, 240, 130), note(fs5, 0, 0.08, 0.085, warm), note(b5, 0.045, 0.22, 0.11, glass)},
	CueOff: {tick(0, 0.022, 1300), note(b5, 0, 0.08, 0.075, soft), note(fs5, 0.045, 0.2, 0.095, warm),
		body(0.045, 0.07, 170, 95)},
	CueMenu: {tick(0, 0.022, 1900), body(0, 0.09, 220, 120), note(b4, 0, 0.1, 0.085, warm), note(e5, 0.04, 0.12, 0.085, glass),
		note(b5, 0.08, 0.26, 0.07, soft)},
	CueHome: {note(a5, 0, 0.1, 0.08, glass), note(fs5, 0.05, 0.12, 0.085, glass), note(d5, 0.1, 0.34, 0.11, warm),
		note(d4, 0.1, 0.3, 0.05, soft), body(0.1, 0.08, 190, 105)},
	CueDelete: {whoosh(0, 0.1, 1200, 400, 0.025), note(fs4, 0, 0.1, 0.11, warm), note(d4, 0.06, 0.22, 0.12, warm),
		body(0.06, 0.11, 150, 80)},
	CueStrand: {note(d5, 0, 0.42, 0.06, chime), note(d6, 0.004, 0.2, 0.018, glass)},
	CueUnroll: {whoosh(0, 0.42, 300, 2600, 0.035), note(d5, 0.04, 0.3, 0.06, chime), note(fs5, 0.1, 0.3, 0.06, chime),
		note(a5, 0.16, 0.32, 0.06, chime), note(d6, 0.22, 0.5, 0.065, chime)},
}

// wet is how much of a cue goes to the room: little for what is repeated, more for what happens.
var wet = [CueCount]float64{CueStrand: 0.2, CueUnroll: 0.22, CueMove: 0.04, CueLimit: 0.05, CueTab: 0.07, CueConfirm: 0.16, CueHome: 0.14, CueEnter: 0.14}

// Drift is how far, in cents, a cue played again and again goes off its pitch, each time at random, so as not to
// tire: the moves most.
var Drift = [CueCount]float64{CueMove: 14, CueLimit: 14, CueTab: 8, CueOn: 5, CueOff: 5, CueBack: 5}

// StrandNote is how many semitones over D the bell of the files' strand rings for a file of kind (the app's file
// kinds, in their order: other, key, script, config, image, document, data, archive), on D major's pentatonic scale,
// so that a run along the strand plays a tune of what is in it.
func StrandNote(kind int) float64 {
	notes := [...]float64{0, 7, 2, 4, 9, 12, 14, -3}
	if kind < 0 || kind >= len(notes) {
		return 0
	}
	return notes[kind]
}

// Render makes cue: its samples at Rate, two channels interleaved, in [-1, 1].
func Render(cue Cue) []float32 {
	vs := voices[cue]
	end := 0.0
	for _, v := range vs {
		end = max(end, v.at+v.dur+0.03)
	}
	n := int(end * Rate)
	dry := make([]float64, n)
	rng := rand.New(rand.NewPCG(uint64(cue)+1, 7))
	for _, v := range vs {
		if v.noise {
			addNoise(dry, v, rng)
		} else {
			addTone(dry, v)
		}
	}
	// the room: a short one, the same for all, a little apart on each side
	w := wet[cue]
	if w == 0 {
		w = 0.11
	}
	irL, irR := roomImpulse(rand.New(rand.NewPCG(11, 3))), roomImpulse(rand.New(rand.NewPCG(13, 5)))
	scale := roomScale(irL, irR)
	left, right := convolve(dry, irL), convolve(dry, irR)
	out := make([]float32, 2*len(left))
	ls, hs := shelf(220, 2.5, false), shelf(4500, -3.5, true) // warmth: a little more low, a little less high
	ls2, hs2 := ls, hs
	for i := range left {
		d := 0.0
		if i < n {
			d = dry[i]
		}
		l := hs.run(ls.run(d + w*scale*left[i]))
		r := hs2.run(ls2.run(d + w*scale*right[i]))
		out[2*i], out[2*i+1] = float32(max(-1, min(1, l))), float32(max(-1, min(1, r)))
	}
	return out
}

// addTone adds note v's partials, sines, to buf: each rises in v.attack to its level and dies away, exponentially.
func addTone(buf []float64, v voice) {
	attack := v.attack
	if attack == 0 {
		attack = 0.004
	}
	for _, p := range v.timbre {
		f := v.freq * p.ratio
		if f > 11000 {
			continue
		}
		dur := max(v.dur*p.decay, attack+0.012)
		g := v.gain * p.level
		phase := 0.0
		start := int(v.at * Rate)
		for i := 0; i < int(dur*Rate) && start+i < len(buf); i++ {
			t := float64(i) / Rate
			fr := f
			if v.from != 0 && v.from != 1 {
				fr = f * math.Pow(v.from, 1-min(1, t/max(v.glide, 1e-3)))
			}
			phase += 2 * math.Pi * fr / Rate
			var e float64
			if t < attack {
				e = g * t / attack
			} else {
				e = g * math.Pow(0.0001/g, (t-attack)/(dur-attack))
			}
			buf[start+i] += e * math.Sin(phase)
		}
	}
}

// addNoise adds v's breath to buf: white noise through its filter, sliding, rising and dying away exponentially.
func addNoise(buf []float64, v voice, rng *rand.Rand) {
	attack := v.attack
	if attack == 0 {
		attack = 0.003
	}
	dur := max(v.dur, attack+0.01)
	q := v.q
	if q == 0 {
		q = 0.7
	}
	var bq biquad
	start := int(v.at * Rate)
	for i := 0; i < int(dur*Rate) && start+i < len(buf); i++ {
		t := float64(i) / Rate
		if i%16 == 0 {
			f := v.freq
			if v.slideTo != 0 {
				f = v.freq * math.Pow(v.slideTo/v.freq, min(1, t/v.dur))
			}
			bq.set(v.filter, f, q)
		}
		var e float64
		if t < attack {
			e = 0.0001 * math.Pow(v.gain/0.0001, t/attack)
		} else {
			e = v.gain * math.Pow(0.0001/v.gain, (t-attack)/(dur-attack))
		}
		buf[start+i] += e * bq.run(rng.Float64()*2-1)
	}
}

// biquad is a second order filter, after the Audio EQ Cookbook, as the web's audio has them.
type biquad struct{ b0, b1, b2, a1, a2, x1, x2, y1, y2 float64 }

// set makes the filter of kind at f Hz: q is a bandpass's width, and a lowpass's or a highpass's resonance in dB.
func (b *biquad) set(kind int, f, q float64) {
	w := 2 * math.Pi * min(f, Rate/2-100) / Rate
	cw, sw := math.Cos(w), math.Sin(w)
	if kind != bandpass {
		q = math.Pow(10, q/20)
	}
	alpha := sw / (2 * q)
	var b0, b1, b2 float64
	switch kind {
	case lowpass:
		b0, b1, b2 = (1-cw)/2, 1-cw, (1-cw)/2
	case highpass:
		b0, b1, b2 = (1+cw)/2, -(1 + cw), (1+cw)/2
	default:
		b0, b1, b2 = alpha, 0, -alpha
	}
	a0 := 1 + alpha
	b.b0, b.b1, b.b2, b.a1, b.a2 = b0/a0, b1/a0, b2/a0, -2*cw/a0, (1-alpha)/a0
}

func (b *biquad) run(x float64) float64 {
	y := b.b0*x + b.b1*b.x1 + b.b2*b.x2 - b.a1*b.y1 - b.a2*b.y2
	b.x2, b.x1, b.y2, b.y1 = b.x1, x, b.y1, y
	return y
}

// shelf is a shelving filter at f Hz, gain dB louder (or quieter), of what is over f when high, under it when not.
func shelf(f, gain float64, high bool) biquad {
	A := math.Pow(10, gain/40)
	w := 2 * math.Pi * f / Rate
	cw, sw := math.Cos(w), math.Sin(w)
	alpha := sw / 2 * math.Sqrt2 // a slope of 1
	sa := 2 * math.Sqrt(A) * alpha
	var b0, b1, b2, a0, a1, a2 float64
	if high {
		b0, b1, b2 = A*((A+1)+(A-1)*cw+sa), -2*A*((A-1)+(A+1)*cw), A*((A+1)+(A-1)*cw-sa)
		a0, a1, a2 = (A+1)-(A-1)*cw+sa, 2*((A-1)-(A+1)*cw), (A+1)-(A-1)*cw-sa
	} else {
		b0, b1, b2 = A*((A+1)-(A-1)*cw+sa), 2*A*((A-1)-(A+1)*cw), A*((A+1)-(A-1)*cw-sa)
		a0, a1, a2 = (A+1)+(A-1)*cw+sa, -2*((A-1)+(A+1)*cw), (A+1)+(A-1)*cw-sa
	}
	return biquad{b0: b0 / a0, b1: b1 / a0, b2: b2 / a0, a1: a1 / a0, a2: a2 / a0}
}

// roomImpulse is the room's answer, 0.42 seconds of it: softened noise, no hiss in its tail, dying away fast.
func roomImpulse(rng *rand.Rand) []float64 {
	n := int(Rate * 0.42)
	ir := make([]float64, n)
	low := 0.0
	for i := range ir {
		t := float64(i) / float64(n)
		low += (rng.Float64()*2 - 1 - low) * 0.35
		ir[i] = low * (1 - t) * (1 - t) * math.Exp(-5*t)
	}
	return ir
}

// roomScale is what the room's answer is multiplied by, as the web's audio normalizes a convolver's.
func roomScale(irs ...[]float64) float64 {
	sum, n := 0.0, 0
	for _, ir := range irs {
		for _, v := range ir {
			sum += v * v
		}
		n += len(ir)
	}
	return 0.00125 / math.Sqrt(sum/float64(n)) * 44100 / Rate
}

// convolve is x through the answer h, by Fourier transforms: len(x)+len(h)-1 samples.
func convolve(x, h []float64) []float64 {
	n := len(x) + len(h) - 1
	size := 1
	for size < n {
		size *= 2
	}
	a, b := make([]complex128, size), make([]complex128, size)
	for i, v := range x {
		a[i] = complex(v, 0)
	}
	for i, v := range h {
		b[i] = complex(v, 0)
	}
	fft(a, false)
	fft(b, false)
	for i := range a {
		a[i] *= b[i]
	}
	fft(a, true)
	out := make([]float64, n)
	for i := range out {
		out[i] = real(a[i]) / float64(size)
	}
	return out
}

// fft transforms a in place, its length a power of two; back, the other way, not divided by the length.
func fft(a []complex128, back bool) {
	n := len(a)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			a[i], a[j] = a[j], a[i]
		}
	}
	sign := -1.0
	if back {
		sign = 1
	}
	for size := 2; size <= n; size <<= 1 {
		w := cmplx.Rect(1, sign*2*math.Pi/float64(size))
		for start := 0; start < n; start += size {
			wk := complex(1, 0)
			for k := 0; k < size/2; k++ {
				u, v := a[start+k], a[start+k+size/2]*wk
				a[start+k], a[start+k+size/2] = u+v, u-v
				wk *= w
			}
		}
	}
}
