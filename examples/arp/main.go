// Command arp plays a synthesized arpeggio: two detuned
// oscillators share one frequency automation track (with
// exponential glides between notes) over a triangle bass
// line, following an Am–F–C–G progression twice.
//
// The same code runs natively (on miniaudio) and on the web
// (on wasmal / Web Audio).
package main

import (
	"fmt"
	"math"

	"github.com/nobonobo/crossal"
	"github.com/nobonobo/crossal/utils"
)

const bpm = 132.0

// chords holds the lead tones of each bar as MIDI notes;
// roots holds the bass note of each bar.
var (
	chords = [][4]float64{
		{57, 60, 64, 69}, // Am
		{53, 57, 60, 65}, // F
		{60, 64, 67, 72}, // C
		{55, 59, 62, 67}, // G
	}
	roots   = []float64{45, 41, 48, 43}
	pattern = []int{0, 1, 2, 3, 2, 1, 2, 3}
)

func main() {
	utils.OnPlay(play)
	utils.KeepAlive()
}

func freq(midi float64) float32 {
	return float32(440 * math.Pow(2, (midi-69)/12))
}

func play() {
	ctx := crossal.NewAudioContext(crossal.AudioContextOptions{})
	if _, err := utils.Wait(ctx.Resume()); err != nil {
		fmt.Println("resume:", err)
		return
	}
	t0 := ctx.CurrentTime() + 0.1
	stepDur := 60 / bpm / 2 // eighth notes
	steps := len(pattern) * len(chords) * 2
	total := float64(steps) * stepDur

	master := ctx.CreateGain()
	master.Gain().SetValue(0.9)
	master.ConnectToNode(ctx.Destination())

	// The note sequence, as frequencies.
	seq := make([]float64, 0, steps)
	for rep := 0; rep < 2; rep++ {
		for _, chord := range chords {
			for _, idx := range pattern {
				seq = append(seq, float64(freq(chord[idx])))
			}
		}
	}

	// Two lead oscillators on the same automation track.
	saw := ctx.CreateOscillator()
	saw.SetType(crossal.OscillatorTypeSawtooth)
	sawGain := ctx.CreateGain()
	saw.ConnectToNode(sawGain)
	sawGain.ConnectToNode(master)
	scheduleLead(saw, sawGain, seq, t0, stepDur, 0.16)

	square := ctx.CreateOscillator()
	square.SetType(crossal.OscillatorTypeSquare)
	square.Detune().SetValue(8)
	squareGain := ctx.CreateGain()
	square.ConnectToNode(squareGain)
	squareGain.ConnectToNode(master)
	scheduleLead(square, squareGain, seq, t0, stepDur, 0.07)

	// Bass: one oscillator stepping through the roots.
	bass := ctx.CreateOscillator()
	bass.SetType(crossal.OscillatorTypeTriangle)
	bassGain := ctx.CreateGain()
	bass.ConnectToNode(bassGain)
	bassGain.ConnectToNode(master)
	barDur := stepDur * float64(len(pattern))
	for i := 0; i < len(roots)*2; i++ {
		t := t0 + float64(i)*barDur
		bass.Frequency().SetValueAtTime(freq(roots[i%len(roots)]), t)
		bassGain.Gain().SetValueAtTime(0.3, t)
		bassGain.Gain().ExponentialRampToValueAtTime(0.08, t+barDur*0.9)
	}

	for _, osc := range []crossal.OscillatorNode{saw, square, bass} {
		osc.Start(t0)
		osc.Stop(t0 + total + 0.1)
	}

	fmt.Printf("arp: Am F C G x2, %.0f BPM, %.1fs\n", bpm, total)
	finish(ctx, t0, total)
}

// scheduleLead writes the frequency automation (with a short
// exponential glide into each note) and the per-note gain
// envelope for one lead voice.
func scheduleLead(osc crossal.OscillatorNode, g crossal.GainNode, seq []float64, t0, stepDur float64, peak float32) {
	f := osc.Frequency()
	gp := g.Gain()
	for i, fr := range seq {
		t := t0 + float64(i)*stepDur
		if i == 0 {
			f.SetValueAtTime(float32(fr), t)
		} else {
			f.SetValueAtTime(float32(seq[i-1]), t-0.06)
			f.ExponentialRampToValueAtTime(float32(fr), t)
		}
		gp.SetValueAtTime(peak, t)
		gp.ExponentialRampToValueAtTime(0.04, t+stepDur*0.95)
	}
}

// finish waits until the performance is over: a silent tail
// source, connected through a muted gain so the renderer
// pulls it, ends at t0+duration and utils.Monitor waits for
// its onended.
func finish(ctx crossal.AudioContext, t0, duration float64) {
	silent := ctx.CreateBuffer(1, 1, ctx.SampleRate())
	tail := ctx.CreateBufferSource()
	tail.SetBuffer(silent)
	mute := ctx.CreateGain()
	mute.Gain().SetValue(0)
	tail.ConnectToNode(mute)
	mute.ConnectToNode(ctx.Destination())
	tail.Start(t0 + duration)
	utils.Monitor(ctx, tail, duration)
}
