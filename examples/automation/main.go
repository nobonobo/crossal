// Command automation is a guided tour of AudioParam
// automation on a single sustained tone: linear and
// exponential ramps, setTarget approaches used as tremolo
// and siren, value staircases, and a CancelScheduledValues
// that audibly cuts a scheduled blip train in half.
//
// The same code runs natively (on miniaudio) and on the web
// (on wasmal / Web Audio).
package main

import (
	"fmt"

	"github.com/nobonobo/crossal"
	"github.com/nobonobo/crossal/utils"
)

const total = 24.0

func main() {
	utils.OnPlay(play)
	utils.KeepAlive()
}

func play() {
	ctx := crossal.NewAudioContext(crossal.AudioContextOptions{})
	if _, err := utils.Wait(ctx.Resume()); err != nil {
		fmt.Println("resume:", err)
		return
	}
	t0 := ctx.CurrentTime() + 0.1

	osc := ctx.CreateOscillator()
	osc.SetType(crossal.OscillatorTypeSine)
	g := ctx.CreateGain()
	g.Gain().SetValue(0)
	osc.ConnectToNode(g)
	g.ConnectToNode(ctx.Destination())
	osc.Start(t0)
	osc.Stop(t0 + total + 0.2)

	f := osc.Frequency()
	gp := g.Gain()

	// 0–4s: linear ramps. Gain swells in while the pitch
	// climbs an octave.
	fmt.Println("0-4s   linear ramps: gain swell, pitch 220 -> 440")
	f.SetValueAtTime(220, t0)
	f.LinearRampToValueAtTime(440, t0+4)
	gp.LinearRampToValueAtTime(0.7, t0+4)

	// 4–9s: an exponential pitch drop, and a tremolo made of
	// setTarget approaches alternating between two gains.
	fmt.Println("4-9s   exponential ramp down + setTarget tremolo")
	f.ExponentialRampToValueAtTime(110, t0+9)
	for k := 0; k < 12; k++ {
		target := float32(0.25)
		if k%2 == 0 {
			target = 0.7
		}
		gp.SetTargetAtTime(target, t0+4+float64(k)*0.4, 0.06)
	}

	// 9–14s: a siren. setTarget on the frequency, alternating
	// between two pitches with a short time constant.
	fmt.Println("9-14s  setTarget siren: 330 <-> 494 Hz")
	gp.SetTargetAtTime(0.6, t0+9, 0.1)
	for k := 0; k < 10; k++ {
		target := float32(330)
		if k%2 == 1 {
			target = 494
		}
		f.SetTargetAtTime(target, t0+9+float64(k)*0.5, 0.05)
	}

	// 14–19s: staircases. Plain setValueAtTime steps on both
	// frequency and gain.
	fmt.Println("14-19s setValueAtTime staircases")
	scale := []float32{220, 261.63, 329.63, 392, 523.25}
	for k, note := range scale {
		t := t0 + 14 + float64(k)
		f.SetValueAtTime(note, t)
		gp.SetValueAtTime(0.65-float32(k)*0.08, t)
	}

	// 19–24s: ten blips are scheduled, then everything at or
	// after 21.5s is cancelled, so only five are heard and
	// the gain holds at the last kept value.
	fmt.Println("19-24s blip train, half removed by CancelScheduledValues")
	f.SetValueAtTime(660, t0+19)
	for k := 0; k < 10; k++ {
		t := t0 + 19 + float64(k)*0.5
		gp.SetValueAtTime(0.75, t)
		gp.SetValueAtTime(0.05, t+0.2)
	}
	gp.CancelScheduledValues(t0 + 21.5)

	fmt.Printf("automation tour: %.0fs\n", total)
	finish(ctx, t0, total)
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
