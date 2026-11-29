//go:build !(js && wasm)

package crossal

import (
	"math"
	"testing"
)

// Engine backend tests. Contexts run headless (the engine's
// NoDevice mode) and are pumped with readPCMFrames, so no
// audio device is opened and nothing is played.

func headlessContext(t *testing.T) *nativeContext {
	t.Helper()
	ctx := NewAudioContext(AudioContextOptions{}).(*nativeContext)
	ctx.headless = true
	resumed := false
	ctx.Resume().Then(func(struct{}) { resumed = true })
	if !resumed {
		t.Fatal("headless Resume did not resolve")
	}
	t.Cleanup(func() { ctx.Close() })
	return ctx
}

func peakRange(samples []float32, fromFrame, toFrame int) float64 {
	peak := 0.0
	for i := fromFrame; i < toFrame && i*2+1 < len(samples); i++ {
		for _, v := range samples[i*2 : i*2+2] {
			if a := math.Abs(float64(v)); a > peak {
				peak = a
			}
		}
	}
	return peak
}

func TestEngineGainChain(t *testing.T) {
	ctx := headlessContext(t)

	buffer := ctx.CreateBuffer(2, 4800, 48000)
	fill := make([]float32, 4800)
	for i := range fill {
		fill[i] = 0.5
	}
	buffer.CopyToChannel(fill, 0, 0)
	buffer.CopyToChannel(fill, 1, 0)

	source := ctx.CreateBufferSource()
	source.SetBuffer(buffer)
	gain := ctx.CreateGain()
	gain.Gain().SetValue(0.5)
	source.ConnectToNode(gain)
	gain.ConnectToNode(ctx.Destination())
	source.Start(0)

	out := ctx.readPCMFrames(4800)
	// The tail must be settled at 0.5 * 0.5 = 0.25.
	for i := 4800 - 256; i < 4800; i++ {
		if math.Abs(float64(out[i*2]-0.25)) > 2e-3 {
			t.Fatalf("frame %d: got %v, want 0.25", i, out[i*2])
		}
	}
	if got := ctx.CurrentTime(); math.Abs(got-4800.0/48000.0) > 0.01 {
		t.Fatalf("current time: got %v, want ~0.1", got)
	}
}

func TestEngineOscillator(t *testing.T) {
	ctx := headlessContext(t)

	osc := ctx.CreateOscillator()
	osc.ConnectToNode(ctx.Destination())
	osc.Start(0)

	out := ctx.readPCMFrames(4800)

	crossings := 0
	peak := 0.0
	for i := 0; i < 4800; i++ {
		v := float64(out[i*2])
		if math.Abs(v) > peak {
			peak = math.Abs(v)
		}
		if i > 0 && (out[(i-1)*2] < 0) != (out[i*2] < 0) {
			crossings++
		}
	}
	// 440 Hz over 0.1 s: about 88 zero crossings.
	if crossings < 80 || crossings > 96 {
		t.Fatalf("zero crossings: got %d, want ~88", crossings)
	}
	if peak < 0.9 {
		t.Fatalf("peak: got %v, want ~1", peak)
	}
}

func TestEngineBufferSourceEnd(t *testing.T) {
	ctx := headlessContext(t)

	buffer := ctx.CreateBuffer(1, 64, 48000)
	fill := make([]float32, 64)
	for i := range fill {
		fill[i] = 1
	}
	buffer.CopyToChannel(fill, 0, 0)

	ended := false
	source := ctx.CreateBufferSource()
	source.SetBuffer(buffer)
	source.SetOnEnded(func() { ended = true })
	source.ConnectToNode(ctx.Destination())
	source.Start(0)

	out := ctx.readPCMFrames(512)
	if peak := peakRange(out, 8, 56); peak < 0.99 {
		t.Fatalf("peak during playback: got %v, want 1", peak)
	}
	if peak := peakRange(out, 200, 512); peak != 0 {
		t.Fatalf("peak after end: got %v, want 0", peak)
	}
	if !ended {
		t.Fatal("onEnded was not called")
	}
}

func TestEngineStereoPanner(t *testing.T) {
	render := func(pan float32) []float32 {
		ctx := headlessContext(t)
		buffer := ctx.CreateBuffer(1, 4800, 48000)
		fill := make([]float32, 4800)
		for i := range fill {
			fill[i] = 1
		}
		buffer.CopyToChannel(fill, 0, 0)
		source := ctx.CreateBufferSource()
		source.SetBuffer(buffer)
		panner := ctx.CreateStereoPanner()
		panner.Pan().SetValue(pan)
		source.ConnectToNode(panner)
		panner.ConnectToNode(ctx.Destination())
		source.Start(0)
		return ctx.readPCMFrames(4800)
	}

	// Assertions use a steady region near the tail; the pan
	// law itself is miniaudio's.
	steady := func(out []float32) (left, right float32) {
		return out[(4800-100)*2], out[(4800-100)*2+1]
	}

	left, right := steady(render(-1))
	if math.Abs(float64(left-1)) > 0.01 || math.Abs(float64(right)) > 0.01 {
		t.Fatalf("pan -1: got (%v, %v), want (1, 0)", left, right)
	}
	left, right = steady(render(1))
	if math.Abs(float64(left)) > 0.01 || math.Abs(float64(right-1)) > 0.01 {
		t.Fatalf("pan 1: got (%v, %v), want (0, 1)", left, right)
	}
	left, right = steady(render(0))
	if math.Abs(float64(left-right)) > 0.01 || left < 0.5 {
		t.Fatalf("pan 0: got (%v, %v), want equal levels", left, right)
	}
}

func TestEngineBiquadLowpass(t *testing.T) {
	ctx := headlessContext(t)

	// A 12 kHz sine through a 500 Hz lowpass must be
	// attenuated hard; the same source direct must not be.
	buffer := ctx.CreateBuffer(1, 4800, 48000)
	fill := make([]float32, 4800)
	for i := range fill {
		fill[i] = float32(0.8 * math.Sin(2*math.Pi*12000*float64(i)/48000))
	}
	buffer.CopyToChannel(fill, 0, 0)

	source := ctx.CreateBufferSource()
	source.SetBuffer(buffer)
	filter := ctx.CreateBiquadFilter()
	filter.Frequency().SetValue(500)
	source.ConnectToNode(filter)
	filter.ConnectToNode(ctx.Destination())
	source.Start(0)

	out := ctx.readPCMFrames(4800)
	if peak := peakRange(out, 2400, 4800); peak > 0.08 {
		t.Fatalf("lowpass peak: got %v, want < 0.08", peak)
	}
}

func TestParamValueAt(t *testing.T) {
	p := newNativeParam(0, -1, 1)
	p.SetValueAtTime(0, 0)
	p.LinearRampToValueAtTime(1, 0.1)
	if got := p.valueAt(0.05); math.Abs(float64(got-0.5)) > 1e-6 {
		t.Fatalf("linear ramp midpoint: got %v, want 0.5", got)
	}
	if got := p.valueAt(0.2); got != 1 {
		t.Fatalf("linear ramp end: got %v, want 1", got)
	}

	p2 := newNativeParam(0, -1, 1)
	p2.SetTargetAtTime(1, 0, 0.1)
	want := 1 - math.Exp(-1)
	if got := p2.valueAt(0.1); math.Abs(float64(got)-want) > 1e-5 {
		t.Fatalf("set target: got %v, want %v", got, want)
	}
}

// windowFreq estimates the average frequency of the left
// channel over one window by counting zero crossings.
func windowFreq(samples []float32, frames int) float64 {
	crossings := 0
	for i := 1; i < frames; i++ {
		if (samples[(i-1)*2] < 0) != (samples[i*2] < 0) {
			crossings++
		}
	}
	return float64(crossings) / 2 * 48000 / float64(frames)
}

func TestEnginePitchGlideTracking(t *testing.T) {
	ctx := headlessContext(t)

	osc := ctx.CreateOscillator()
	osc.Frequency().SetValueAtTime(200, 0)
	osc.Frequency().SetTargetAtTime(1400, 0, 0.05)
	osc.ConnectToNode(ctx.Destination())
	osc.Start(0)

	// Pump in render-quantum reads and estimate the
	// frequency in 1024-frame windows along the glide.
	const window = 1024
	var pending []float32
	checked := 0
	for pumped := 0; pumped < 14400; pumped += 128 {
		pending = append(pending, ctx.readPCMFrames(128)...)
		for len(pending) >= window*2 {
			center := (float64(pumped-len(pending)/2) + window/2) / 48000
			if center > 0.04 && center < 0.22 {
				ideal := 1400 - 1200*math.Exp(-center/0.05)
				got := windowFreq(pending, window)
				if math.Abs(got-ideal)/ideal > 0.12 {
					t.Fatalf("glide at %.3fs: got %.0f Hz, want ~%.0f Hz", center, got, ideal)
				}
				checked++
			}
			pending = pending[window*2:]
		}
	}
	if checked == 0 {
		t.Fatal("no glide windows were checked")
	}
}

func TestEnginePitchStepLands(t *testing.T) {
	ctx := headlessContext(t)

	osc := ctx.CreateOscillator()
	osc.Frequency().SetValueAtTime(200, 0)
	osc.Frequency().SetValueAtTime(1000, 0.1)
	osc.ConnectToNode(ctx.Destination())
	osc.Start(0)

	var all []float32
	for pumped := 0; pumped < 9600; pumped += 128 {
		all = append(all, ctx.readPCMFrames(128)...)
	}
	// Between 0.13 s and 0.17 s the step must have landed:
	// the slewing may soften the edge but not smear it.
	segment := all[int(0.13*48000)*2:]
	if got := windowFreq(segment, 1920); got < 800 || got > 1200 {
		t.Fatalf("step landing: got %.0f Hz, want ~1000 Hz", got)
	}
}

func TestEngineGainStepIsRamped(t *testing.T) {
	ctx := headlessContext(t)

	osc := ctx.CreateOscillator()
	osc.Frequency().SetValueAtTime(440, 0)
	gainNode := ctx.CreateGain()
	gainNode.Gain().SetValueAtTime(1, 0)
	gainNode.Gain().SetValueAtTime(0, 0.1)
	osc.ConnectToNode(gainNode)
	gainNode.ConnectToNode(ctx.Destination())
	osc.Start(0)

	// The engine's volume smoothing must turn the abrupt
	// gain step into a per-sample ramp: several blocks with
	// intermediate peaks, then silence.
	intermediate := 0
	var lastPeak float32
	for pumped := 0; pumped < 9600; pumped += 128 {
		block := ctx.readPCMFrames(128)
		var peak float32
		for i := 0; i < 128; i++ {
			if v := block[i*2]; v > peak {
				peak = v
			} else if -v > peak {
				peak = -v
			}
		}
		if pumped >= 4800 {
			if peak > 0.03 && peak < 0.72 {
				intermediate++
			}
			lastPeak = peak
		}
	}
	if intermediate < 2 {
		t.Fatalf("gain step was not ramped: only %d intermediate blocks", intermediate)
	}
	if lastPeak > 0.03 {
		t.Fatalf("gain step did not settle: last peak %v", lastPeak)
	}
}

func peakOfCrossal(samples []float32) float64 {
	peak := 0.0
	for _, v := range samples {
		if a := math.Abs(float64(v)); a > peak {
			peak = a
		}
	}
	return peak
}

func TestEngineCompressorLimits(t *testing.T) {
	ctx := headlessContext(t)

	osc := ctx.CreateOscillator()
	osc.Frequency().SetValueAtTime(440, 0)
	comp := ctx.CreateDynamicsCompressor()
	comp.Threshold().SetValue(-24)
	comp.Knee().SetValue(0)
	comp.Ratio().SetValue(12)
	comp.Attack().SetValue(0.003)
	comp.Release().SetValue(0.25)
	osc.ConnectToNode(comp)
	comp.ConnectToNode(ctx.Destination())
	osc.Start(0)

	var tail []float32
	for pumped := 0; pumped < 19200; pumped += 128 {
		block := ctx.readPCMFrames(128)
		if pumped >= 14400 {
			tail = append(tail, block...)
		}
	}
	// 0 dB in, threshold -24 dB, ratio 12: the static curve
	// gives -24 + 24/12 = -22 dB out, a peak of about 0.08.
	if peak := peakOfCrossal(tail); peak < 0.05 || peak > 0.12 {
		t.Fatalf("compressed peak: got %v, want ~0.08", peak)
	}
	if red := comp.Reduction(); red < -25 || red > -19 {
		t.Fatalf("reduction: got %v dB, want ~-22 dB", red)
	}
}

func TestEngineCompressorPassesQuiet(t *testing.T) {
	ctx := headlessContext(t)

	osc := ctx.CreateOscillator()
	osc.Frequency().SetValueAtTime(440, 0)
	gainNode := ctx.CreateGain()
	gainNode.Gain().SetValue(0.05)
	comp := ctx.CreateDynamicsCompressor()
	comp.Threshold().SetValue(-24)
	comp.Knee().SetValue(0)
	osc.ConnectToNode(gainNode)
	gainNode.ConnectToNode(comp)
	comp.ConnectToNode(ctx.Destination())
	osc.Start(0)

	var tail []float32
	for pumped := 0; pumped < 9600; pumped += 128 {
		block := ctx.readPCMFrames(128)
		if pumped >= 4800 {
			tail = append(tail, block...)
		}
	}
	// -26 dB in is below the -24 dB threshold: no reduction.
	if peak := peakOfCrossal(tail); peak < 0.04 || peak > 0.06 {
		t.Fatalf("quiet peak: got %v, want ~0.05", peak)
	}
	if red := comp.Reduction(); red < -1 {
		t.Fatalf("quiet reduction: got %v dB, want ~0 dB", red)
	}
}
