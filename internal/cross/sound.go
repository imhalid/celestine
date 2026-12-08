package cross

import (
	"math"
	"math/cmplx"
	"math/rand/v2"
)

// The cross's sounds, after the PS3's own and made the same way as iBox's (MIT, LICENSE-ibox): made here, no file
// and no console's own. A move is a tiny bright tick, a click ringing high; going back the same tick, lower and
// softer; a value kept a short pure ping; a refusal a low beep that bounces; what comes in a bell chord of a root
// and its fifth in octaves, played up. Each is of layers, a click, a ping, a bell or a breath, all in one short room
// and in stereo, with no hiss and no aliasing. Render makes one as samples.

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

// level is what every cue is made louder by at its end: the layers are written quiet, each to the others.
const level = 1.7

// partial is a partial of a timbre: its frequency's ratio to the note's, its level, and how long it lasts, relative.
type partial struct{ ratio, level, decay float64 }

// The timbres: pure a sine alone, the ping's; bell strong on its octaves, as the PS3's trophy rings, with a voice a
// little off it so that its tail shimmers; beep a sine with a little of its octave, the refusal's; soft for a warm
// note under the others.
var (
	pure = []partial{{1, 1, 1}}
	bell = []partial{{1, 1, 1}, {1.003, 0.35, 1}, {2, 0.55, 0.7}, {4, 0.22, 0.45}, {3, 0.06, 0.3}}
	beep = []partial{{1, 1, 1}, {2, 0.08, 0.6}}
	soft = []partial{{1, 1, 1}, {2, 0.1, 0.45}}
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

// The notes used, in Hz: D major's, as the strand's bells and the chords are in it; the ping is its G, high, as the
// PS3's is near it, and the refusal's beep its C, the note out of the key.
const (
	d4, a4, d5, fs5, a5, d6, a6, d7, g6, g7, c6 = 293.66, 440, 587.33, 739.99, 880, 1174.66, 1760, 2349.32,
		1567.98, 3135.96, 1046.5
)

func note(f, at, dur, gain float64, t []partial) voice {
	return voice{freq: f, at: at, dur: dur, gain: gain, timbre: t, attack: 0.004}
}

// ping is a short pure tone that starts at once: the PS3's sound of a thing done.
func ping(f, at, dur, gain float64) voice {
	return voice{freq: f, at: at, dur: dur, gain: gain, timbre: pure, attack: 0.0015}
}

// click is the PS3's tick: a grain of noise through a narrow band at f, which rings, under a sine at f that dies in a
// few milliseconds, so that it is bright and clean, never a hiss. The band is narrow and lets little through: the
// noise is made louder for it.
func click(at, gain, f float64) []voice {
	return []voice{
		{noise: true, at: at, dur: 0.026, gain: gain * 2, filter: bandpass, freq: f, q: 7, attack: 0.0008},
		{freq: f, at: at, dur: 0.02, gain: gain * 0.25, timbre: pure, attack: 0.0006},
	}
}

// body is a small low knock, the feel of pressing on something.
func body(at, gain, from, to float64) voice {
	return voice{freq: to, from: from / to, glide: 0.045, at: at, dur: 0.085, gain: gain, timbre: soft, attack: 0.004}
}

// whoosh is a breath of air sliding from one frequency to another.
func whoosh(at, dur, from, to, gain float64) voice {
	return voice{noise: true, at: at, dur: dur, gain: gain, filter: bandpass, freq: from, slideTo: to, q: 1.2, attack: dur * 0.35}
}

// bounced is the refusal's beep at f and its bounces, each fainter, as the PS3's dies away.
func bounced(f, gain float64) []voice {
	vs := []voice{note(f, 0, 0.13, gain, beep)}
	for i, g := range []float64{0.32, 0.16, 0.07} {
		vs = append(vs, note(f, 0.15+0.11*float64(i), 0.1, gain*g, beep))
	}
	return vs
}

// layers puts voices and lists of them together, as one cue's.
func layers(parts ...any) []voice {
	var vs []voice
	for _, p := range parts {
		switch p := p.(type) {
		case voice:
			vs = append(vs, p)
		case []voice:
			vs = append(vs, p...)
		}
	}
	return vs
}

// voices are each cue's layers.
var voices = [CueCount][]voice{
	CueMove:  layers(click(0, 0.11, 6800)),
	CueLimit: layers(click(0, 0.07, 3400), body(0, 0.07, 200, 110), note(c6, 0, 0.05, 0.03, beep)),
	CueTab:   layers(click(0, 0.12, 6300), body(0, 0.03, 220, 130)),
	CueBack:  layers(click(0, 0.08, 6450), note(a5, 0.004, 0.09, 0.01, soft)),
	CueOpen: layers(click(0, 0.11, 6800), whoosh(0, 0.18, 500, 2400, 0.022), ping(g7, 0.012, 0.08, 0.05),
		note(d5, 0.012, 0.16, 0.035, soft)),
	CueClose: layers(click(0, 0.08, 6450), whoosh(0, 0.14, 2200, 600, 0.018), note(a4, 0.01, 0.14, 0.035, soft)),
	CueEnter: layers(click(0, 0.1, 6800), whoosh(0, 0.26, 350, 2600, 0.04), body(0, 0.06, 190, 105),
		note(d5, 0.02, 0.3, 0.045, bell), note(a5, 0.07, 0.32, 0.045, bell), note(d6, 0.12, 0.42, 0.04, bell)),
	CueConfirm: layers(click(0, 0.1, 6800), ping(g7, 0.006, 0.1, 0.075), ping(g6, 0.006, 0.12, 0.03),
		note(d5, 0.006, 0.2, 0.014, soft)),
	CueOn:   layers(click(0, 0.1, 6800), ping(g7, 0.006, 0.075, 0.06), body(0, 0.05, 240, 130)),
	CueOff:  layers(click(0, 0.08, 5600), ping(d7, 0.006, 0.07, 0.05), body(0, 0.05, 170, 95)),
	CueMenu: layers(click(0, 0.1, 6800), click(0.045, 0.08, 5600), note(d5, 0.045, 0.14, 0.03, soft)),
	CueHome: layers(whoosh(0, 0.2, 2400, 500, 0.025), note(a5, 0, 0.18, 0.04, bell), note(fs5, 0.06, 0.2, 0.042, bell),
		note(d5, 0.12, 0.42, 0.05, bell), note(d4, 0.12, 0.3, 0.03, soft)),
	CueDelete: layers(whoosh(0, 0.1, 1400, 400, 0.02), bounced(c6, 0.075), body(0, 0.08, 150, 80)),
	CueStrand: layers(note(d5, 0, 0.5, 0.05, bell)),
	CueUnroll: layers(whoosh(0, 0.42, 300, 2600, 0.03), note(d5, 0.02, 0.6, 0.05, bell), note(d6, 0.02, 0.5, 0.03, bell),
		note(d7, 0.06, 0.4, 0.02, pure), note(a5, 0.1, 0.7, 0.05, bell), note(a6, 0.1, 0.5, 0.025, bell)),
}

// wet is how much of a cue goes to the room: little for what is repeated, more for what happens.
var wet = [CueCount]float64{CueStrand: 0.22, CueUnroll: 0.24, CueMove: 0.05, CueLimit: 0.05, CueTab: 0.06, CueBack: 0.05,
	CueConfirm: 0.12, CueHome: 0.16, CueEnter: 0.16, CueDelete: 0.14}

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
		l := level * hs.run(ls.run(d+w*scale*left[i]))
		r := level * hs2.run(ls2.run(d+w*scale*right[i]))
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
