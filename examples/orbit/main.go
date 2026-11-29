// Command orbit loops a synthesized plucked melody through
// a StereoPanner whose pan is automated to circle left and
// right (three orbits in 24 seconds), over a quiet unpanned
// bass drone for contrast. Best with headphones.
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

const (
	total  = 24.0
	period = 8.0 // seconds per orbit
)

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

	master := ctx.CreateGain()
	master.Gain().SetValue(0.85)
	master.ConnectToNode(ctx.Destination())

	// The orbiting melody.
	source := ctx.CreateBufferSource()
	source.SetBuffer(melody(ctx))
	source.SetLoop(true)
	panner := ctx.CreateStereoPanner()
	source.ConnectToNode(panner)
	panner.ConnectToNode(master)
	source.Start(t0)
	source.Stop(t0 + total)

	// Pan automation: a sine approximated by linear ramps,
	// one full circle per period.
	pan := panner.Pan()
	pan.SetValueAtTime(0, t0)
	const segments = 60
	for k := 1; k <= segments; k++ {
		t := t0 + total*float64(k)/segments
		v := float32(math.Sin(2 * math.Pi * (t - t0) / period))
		pan.LinearRampToValueAtTime(v, t)
	}

	// The drone stays in the center.
	drone := ctx.CreateOscillator()
	drone.SetType(crossal.OscillatorTypeSine)
	drone.Frequency().SetValue(110)
	droneGain := ctx.CreateGain()
	droneGain.Gain().SetValue(0.1)
	drone.ConnectToNode(droneGain)
	droneGain.ConnectToNode(master)
	drone.Start(t0)
	drone.Stop(t0 + total)

	fmt.Printf("orbit: %.0fs, one circle every %.0fs (headphones recommended)\n", total, period)
	finish(ctx, t0, total)
}

// melody synthesizes a four-second mono buffer of plucked
// pentatonic notes (sine plus a decaying second harmonic).
func melody(ctx crossal.AudioContext) crossal.AudioBuffer {
	sr := float64(ctx.SampleRate())
	length := uint32(4 * sr)
	samples := make([]float32, length)
	phrase := []struct{ midi, at float64 }{
		{69, 0}, {72, 0.5}, {76, 1.0}, {74, 1.5},
		{72, 2.0}, {69, 2.5}, {67, 3.0}, {69, 3.5},
	}
	for _, note := range phrase {
		f := 440 * math.Pow(2, (note.midi-69)/12)
		start := int(note.at * sr)
		for i := 0; start+i < int(length); i++ {
			tau := float64(i) / sr
			if tau > 1.2 {
				break
			}
			env := 0.8 * math.Exp(-3.5*tau)
			v := math.Sin(2*math.Pi*f*tau) + 0.35*math.Sin(4*math.Pi*f*tau)
			samples[start+i] += float32(env * v)
		}
	}
	buffer := ctx.CreateBuffer(1, length, ctx.SampleRate())
	buffer.GetChannelData(0).CopyFrom(samples)
	return buffer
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
