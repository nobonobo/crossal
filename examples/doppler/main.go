// Command doppler stages a car pass-by you can hear: a
// synthesized engine loop whose playback rate (pitch),
// gain (loudness) and stereo pan all follow the pass-by
// geometry, so the pitch drops as the car passes, exactly
// as the Doppler formula predicts. The car passes once in
// each direction. Best with headphones.
//
// The effect is computed from the physics here, not from
// PannerNode: crossal's native backend has no 3D panner
// yet, and this way both backends produce the same sound.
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
	total        = 28.0
	speedOfSound = 343.0
	vehicleSpeed = 28.0 // m/s, about 100 km/h
	closest      = 8.0  // meters from the listener at the pass
)

// passes are the two pass-bys: center time and direction
// (+1 sweeps the pan left to right, -1 right to left).
var passes = []struct {
	center float64
	dir    float64
}{
	{7, 1},
	{21, -1},
}

func main() {
	utils.OnPlay(play)
	utils.KeepAlive()
}

// model evaluates the pass-by at time t: the playback-rate
// ratio from the Doppler formula, the distance gain, and
// the stereo pan.
func model(t float64) (ratio, gain, pan float64) {
	p := passes[0]
	if t >= 14 {
		p = passes[1]
	}
	x := p.dir * vehicleSpeed * (t - p.center)
	dist := math.Sqrt(x*x + closest*closest)
	// Radial velocity: the rate of change of the distance.
	vr := vehicleSpeed * vehicleSpeed * (t - p.center) / dist
	ratio = speedOfSound / (speedOfSound + vr)
	gain = 14 / dist
	if gain > 1 {
		gain = 1
	}
	if gain < 0.05 {
		gain = 0.05
	}
	gain *= 0.85
	pan = x / dist * 0.9
	return ratio, gain, pan
}

func play() {
	ctx := crossal.NewAudioContext(crossal.AudioContextOptions{})
	if _, err := utils.Wait(ctx.Resume()); err != nil {
		fmt.Println("resume:", err)
		return
	}
	t0 := ctx.CurrentTime() + 0.1

	source := ctx.CreateBufferSource()
	source.SetBuffer(engine(ctx))
	source.SetLoop(true)
	distGain := ctx.CreateGain()
	panner := ctx.CreateStereoPanner()
	master := ctx.CreateGain()
	master.Gain().SetValue(0.9)
	source.ConnectToNode(distGain)
	distGain.ConnectToNode(panner)
	panner.ConnectToNode(master)
	master.ConnectToNode(ctx.Destination())
	source.Start(t0)
	source.Stop(t0 + total)

	// Automate all three parameters from the model, in
	// 0.1 s linear-ramp steps.
	rate := source.PlaybackRate()
	gp := distGain.Gain()
	pn := panner.Pan()
	r, g, p := model(0)
	rate.SetValueAtTime(float32(r), t0)
	gp.SetValueAtTime(float32(g), t0)
	pn.SetValueAtTime(float32(p), t0)
	steps := int(total / 0.1)
	for k := 1; k <= steps; k++ {
		t := float64(k) * 0.1
		r, g, p := model(t)
		rate.LinearRampToValueAtTime(float32(r), t0+t)
		gp.LinearRampToValueAtTime(float32(g), t0+t)
		pn.LinearRampToValueAtTime(float32(p), t0+t)
	}

	fmt.Printf("doppler: two pass-bys at %.0f km/h, closest %.0fm\n",
		vehicleSpeed*3.6, closest)
	fmt.Println("pitch ratio: +8.9% approaching, -7.5% receding")
	finish(ctx, t0, total)
}

// engine synthesizes a one-second seamless loop of a rough
// engine hum: twelve harmonics of 80 Hz, which completes
// exactly 80 cycles per loop.
func engine(ctx crossal.AudioContext) crossal.AudioBuffer {
	sr := float64(ctx.SampleRate())
	length := uint32(sr)
	samples := make([]float32, length)
	for i := range samples {
		t := float64(i) / sr
		v := 0.0
		for k := 1; k <= 12; k++ {
			v += math.Sin(2*math.Pi*80*float64(k)*t) / float64(k)
		}
		samples[i] = float32(v * 0.35)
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
