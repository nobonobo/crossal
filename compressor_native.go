//go:build !(js && wasm)

package crossal

import (
	"math"
	"sync/atomic"

	"github.com/nobonobo/miniaudio"
)

// The DynamicsCompressor DSP. This is the one effect crossal
// implements itself (Phase 3): miniaudio provides no
// compressor, so the processing runs in Go inside a wrapper
// ProcessNode inserted into the source's chain.
//
// The algorithm follows the Web Audio model: a linked peak
// detector over both channels, the spec's static curve with a
// soft knee, and one-pole attack/release smoothing of the
// gain in the dB domain.

type compressorDSP struct {
	sampleRate float64

	// Parameters in Web Audio units. Written by applyToNode
	// from the engine's process callback and read by process
	// on the audio thread; both run within the same engine
	// read, so plain fields suffice. Only reduction crosses
	// to arbitrary reader goroutines.
	threshold float64 // dB
	knee      float64 // dB
	ratio     float64
	attack    float64 // seconds
	release   float64 // seconds

	envDB     float64       // smoothed gain, dB, always <= 0
	reduction atomic.Uint64 // envDB as float64 bits, for Reduction()
}

func (d *compressorDSP) process(_ any, in, out []float32, frameCount uint32) {
	attackCoef := timeConstantCoef(d.attack, d.sampleRate)
	releaseCoef := timeConstantCoef(d.release, d.sampleRate)
	env := d.envDB
	for i := uint32(0); i < frameCount; i++ {
		l := float64(in[i*2])
		r := float64(in[i*2+1])
		det := math.Max(math.Abs(l), math.Abs(r))
		target := compressorGainDB(det, d.threshold, d.knee, d.ratio)
		if target < env {
			env += (target - env) * attackCoef
		} else {
			env += (target - env) * releaseCoef
		}
		g := math.Pow(10, env/20)
		out[i*2] = float32(l * g)
		out[i*2+1] = float32(r * g)
	}
	d.envDB = env
	d.reduction.Store(math.Float64bits(env))
}

// timeConstantCoef converts a time constant in seconds into
// a per-sample one-pole coefficient.
func timeConstantCoef(tau, sampleRate float64) float64 {
	if tau <= 0 {
		return 1
	}
	return 1 - math.Exp(-1/(tau*sampleRate))
}

// compressorGainDB is the Web Audio static curve: the gain
// in dB (zero or negative) for a detector amplitude.
func compressorGainDB(det, threshold, knee, ratio float64) float64 {
	if det <= 1e-9 {
		return 0
	}
	detDB := 20 * math.Log10(det)
	switch {
	case knee > 0 && detDB > threshold-knee/2 && detDB < threshold+knee/2:
		x := detDB - threshold + knee/2
		return (1/ratio - 1) * x * x / (2 * knee)
	case detDB <= threshold:
		return 0
	default:
		outDB := threshold + (detDB-threshold)/ratio
		return outDB - detDB
	}
}

// --- engine wiring (fxCarrier) ---

func (n *nativeCompressor) ensureNode(c *nativeContext) *miniaudio.Node {
	if n.engineNode != nil {
		return n.engineNode.Node()
	}
	dsp := &compressorDSP{sampleRate: float64(c.sampleRate)}
	node := miniaudio.NewProcessNode(c.engine.NodeGraph(), 2, dsp.process, nil)
	if node == nil {
		return nil
	}
	n.dsp = dsp
	n.engineNode = node
	c.fxNodes = append(c.fxNodes, n)
	n.applyToNode(c, c.CurrentTime())
	return node.Node()
}

func (n *nativeCompressor) closeNode() {
	if n.engineNode != nil {
		n.engineNode.Close()
		n.engineNode = nil
	}
	n.dsp = nil
}

// applyToNode pushes the current automation values of the
// compressor's parameters into the DSP state.
func (n *nativeCompressor) applyToNode(c *nativeContext, t float64) {
	if n.dsp == nil {
		return
	}
	n.dsp.threshold = float64(n.threshold.valueAt(t))
	n.dsp.knee = float64(n.knee.valueAt(t))
	n.dsp.ratio = float64(n.ratio.valueAt(t))
	n.dsp.attack = float64(n.attack.valueAt(t))
	n.dsp.release = float64(n.release.valueAt(t))
}
