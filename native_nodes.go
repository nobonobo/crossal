//go:build !(js && wasm)

package crossal

import (
	"math"

	"github.com/nobonobo/miniaudio"
)

// Native node types. The graph bookkeeping lives in
// nativeNode; how a started source's chain is realized on
// the miniaudio Engine lives in engine_native.go. Convolver
// and IIRFilter are still value holders only: miniaudio has
// no equivalent for them, so their audio passes through.
// DynamicsCompressor is the Phase 3 exception implemented
// in crossal itself (see compressor_native.go).

type nativeGain struct {
	nativeNode
	gain *nativeParam
}

var _ GainNode = (*nativeGain)(nil)

func (n *nativeGain) Gain() AudioParam { return n.gain }

// --- scheduled sources ---

type nativeScheduledSource struct {
	startTime  float64
	stopTime   float64
	stopSet    bool
	started    bool
	onEnded    func()
	endedFired bool
}

func (s *nativeScheduledSource) Start(when float64) {
	s.startTime = when
	s.started = true
	s.endedFired = false
}

func (s *nativeScheduledSource) Stop(when float64) {
	s.stopTime = when
	s.stopSet = true
}

func (s *nativeScheduledSource) fireEnded() {
	if !s.endedFired && s.onEnded != nil {
		s.endedFired = true
		s.onEnded()
	}
}

func (s *nativeScheduledSource) SetOnEnded(onEnded func()) CleanupFunc {
	s.onEnded = onEnded
	return func() {}
}

type nativeOscillator struct {
	nativeNode
	nativeScheduledSource
	typ       OscillatorType
	frequency *nativeParam
	detune    *nativeParam
	eng       *sourceEngineState
}

var _ OscillatorNode = (*nativeOscillator)(nil)

func (n *nativeOscillator) Type() OscillatorType     { return n.typ }
func (n *nativeOscillator) SetType(t OscillatorType) { n.typ = t }
func (n *nativeOscillator) Frequency() AudioParam    { return n.frequency }
func (n *nativeOscillator) Detune() AudioParam       { return n.detune }

// Start shadows the scheduled-source Start to materialize
// the oscillator's sound on the engine.
func (n *nativeOscillator) Start(when float64) {
	n.nativeScheduledSource.Start(when)
	if n.eng == nil {
		n.eng = &sourceEngineState{owner: n, sched: &n.nativeScheduledSource, kind: sourceOscillator}
	}
	n.ctx.registerSource(n.eng)
}

// Stop shadows the scheduled-source Stop to forward the
// schedule to the engine sound.
func (n *nativeOscillator) Stop(when float64) {
	n.nativeScheduledSource.Stop(when)
	n.ctx.applyStop(n.eng)
}

// waveform evaluates one oscillator sample at the given phase
// in radians. It is used to bake the oscillator wavetables
// (see engine_native.go), not to render audio.
func waveform(typ OscillatorType, phase float64) float64 {
	switch typ {
	case OscillatorTypeSquare:
		if math.Sin(phase) >= 0 {
			return 1
		}
		return -1
	case OscillatorTypeSawtooth:
		cycle := phase / (2 * math.Pi)
		return 2 * (cycle - math.Floor(cycle+0.5))
	case OscillatorTypeTriangle:
		return 2*math.Abs(2*(phase/(2*math.Pi)-math.Floor(phase/(2*math.Pi)+0.5))) - 1
	default: // sine (and custom, until PeriodicWave exists)
		return math.Sin(phase)
	}
}

type nativeBufferSource struct {
	nativeNode
	nativeScheduledSource
	buffer       AudioBuffer
	playbackRate *nativeParam
	detune       *nativeParam
	loop         bool
	loopStart    float64
	loopEnd      float64
	startOffset  float64
	eng          *sourceEngineState
}

var _ AudioBufferSourceNode = (*nativeBufferSource)(nil)

func (n *nativeBufferSource) Buffer() AudioBuffer { return n.buffer }
func (n *nativeBufferSource) SetBuffer(buffer AudioBuffer) {
	n.buffer = buffer
}
func (n *nativeBufferSource) PlaybackRate() AudioParam { return n.playbackRate }
func (n *nativeBufferSource) Detune() AudioParam       { return n.detune }
func (n *nativeBufferSource) Loop() bool               { return n.loop }
func (n *nativeBufferSource) SetLoop(loop bool)        { n.loop = loop }
func (n *nativeBufferSource) LoopStart() float64       { return n.loopStart }
func (n *nativeBufferSource) SetLoopStart(v float64)   { n.loopStart = v }
func (n *nativeBufferSource) LoopEnd() float64         { return n.loopEnd }
func (n *nativeBufferSource) SetLoopEnd(v float64)     { n.loopEnd = v }

// Start shadows the scheduled-source Start to materialize
// the source's sound on the engine.
func (n *nativeBufferSource) Start(when float64) {
	n.nativeScheduledSource.Start(when)
	if n.eng == nil {
		n.eng = &sourceEngineState{owner: n, sched: &n.nativeScheduledSource, kind: sourceBuffer}
	}
	if buffer, ok := n.buffer.(*nativeBuffer); ok && buffer != nil {
		n.eng.bufferRate = buffer.sampleRate
	}
	n.ctx.registerSource(n.eng)
}

// Stop shadows the scheduled-source Stop to forward the
// schedule to the engine sound.
func (n *nativeBufferSource) Stop(when float64) {
	n.nativeScheduledSource.Stop(when)
	n.ctx.applyStop(n.eng)
}

func (n *nativeBufferSource) StartOffset(when, offset float64) {
	n.startOffset = offset
	n.Start(when)
}

func (n *nativeBufferSource) StartOffsetDuration(when, offset, duration float64) {
	n.startOffset = offset
	// A duration is a stop at when+duration; record it
	// before Start materializes the sound so the schedule
	// is part of the sound's setup.
	n.stopTime = when + duration
	n.stopSet = true
	n.Start(when)
}

// --- processing nodes ---

type nativeBiquadFilter struct {
	nativeNode
	typ       BiquadFilterType
	frequency *nativeParam
	detune    *nativeParam
	q         *nativeParam
	gain      *nativeParam

	// Engine-side state (see engine_native.go).
	engineNode  *miniaudio.BiquadNode
	appliedSet  bool
	appliedType BiquadFilterType
	appliedFreq float64
	appliedQ    float64
	appliedGain float64
}

var _ BiquadFilterNode = (*nativeBiquadFilter)(nil)

func (n *nativeBiquadFilter) Type() BiquadFilterType     { return n.typ }
func (n *nativeBiquadFilter) SetType(t BiquadFilterType) { n.typ = t }
func (n *nativeBiquadFilter) Frequency() AudioParam      { return n.frequency }
func (n *nativeBiquadFilter) Detune() AudioParam         { return n.detune }
func (n *nativeBiquadFilter) Q() AudioParam              { return n.q }
func (n *nativeBiquadFilter) Gain() AudioParam           { return n.gain }

type nativeDelay struct {
	nativeNode
	delayTime *nativeParam
	maxDelay  float64

	// Engine-side state (see engine_native.go).
	engineNode        *miniaudio.DelayNode
	materializedDelay float64
}

var _ DelayNode = (*nativeDelay)(nil)

func (n *nativeDelay) DelayTime() AudioParam { return n.delayTime }

type nativeConvolver struct {
	nativeNode
	buffer    AudioBuffer
	normalize bool
}

var _ ConvolverNode = (*nativeConvolver)(nil)

func (n *nativeConvolver) Buffer() AudioBuffer { return n.buffer }
func (n *nativeConvolver) SetBuffer(buffer AudioBuffer) {
	n.buffer = buffer
}
func (n *nativeConvolver) Normalize() bool     { return n.normalize }
func (n *nativeConvolver) SetNormalize(v bool) { n.normalize = v }

type nativeCompressor struct {
	nativeNode
	threshold *nativeParam
	knee      *nativeParam
	ratio     *nativeParam
	attack    *nativeParam
	release   *nativeParam

	// Engine-side state (see compressor_native.go).
	engineNode *miniaudio.ProcessNode
	dsp        *compressorDSP
}

var _ DynamicsCompressorNode = (*nativeCompressor)(nil)

func (n *nativeCompressor) Threshold() AudioParam { return n.threshold }
func (n *nativeCompressor) Knee() AudioParam      { return n.knee }
func (n *nativeCompressor) Ratio() AudioParam     { return n.ratio }
func (n *nativeCompressor) Attack() AudioParam    { return n.attack }
func (n *nativeCompressor) Release() AudioParam   { return n.release }

// Reduction returns the compressor's current gain reduction
// in dB (zero or negative), as computed by the DSP on the
// audio thread. It is 0 while the node is not realized on
// the engine.
func (n *nativeCompressor) Reduction() float32 {
	if n.dsp == nil {
		return 0
	}
	return float32(math.Float64frombits(n.dsp.reduction.Load()))
}

type nativeIIRFilter struct {
	nativeNode
	feedforward []float64
	feedback    []float64
}

var _ IIRFilterNode = (*nativeIIRFilter)(nil)

type nativePanner struct {
	nativeNode
	panningModel  PanningModelType
	distanceModel DistanceModelType
	refDistance   float64
	maxDistance   float64
	rolloffFactor float64
	coneInner     float64
	coneOuter     float64
	coneOuterGain float64
	positionX     *nativeParam
	positionY     *nativeParam
	positionZ     *nativeParam
	orientationX  *nativeParam
	orientationY  *nativeParam
	orientationZ  *nativeParam
}

var _ PannerNode = (*nativePanner)(nil)

func (n *nativePanner) PanningModel() PanningModelType { return n.panningModel }
func (n *nativePanner) SetPanningModel(m PanningModelType) {
	n.panningModel = m
}
func (n *nativePanner) PositionX() AudioParam    { return n.positionX }
func (n *nativePanner) PositionY() AudioParam    { return n.positionY }
func (n *nativePanner) PositionZ() AudioParam    { return n.positionZ }
func (n *nativePanner) OrientationX() AudioParam { return n.orientationX }
func (n *nativePanner) OrientationY() AudioParam { return n.orientationY }
func (n *nativePanner) OrientationZ() AudioParam { return n.orientationZ }

func (n *nativePanner) SetPosition(x, y, z float32) {
	n.positionX.SetValue(x)
	n.positionY.SetValue(y)
	n.positionZ.SetValue(z)
}

func (n *nativePanner) SetOrientation(x, y, z float32) {
	n.orientationX.SetValue(x)
	n.orientationY.SetValue(y)
	n.orientationZ.SetValue(z)
}

func (n *nativePanner) DistanceModel() DistanceModelType { return n.distanceModel }
func (n *nativePanner) SetDistanceModel(m DistanceModelType) {
	n.distanceModel = m
}
func (n *nativePanner) RefDistance() float64       { return n.refDistance }
func (n *nativePanner) SetRefDistance(v float64)   { n.refDistance = v }
func (n *nativePanner) MaxDistance() float64       { return n.maxDistance }
func (n *nativePanner) SetMaxDistance(v float64)   { n.maxDistance = v }
func (n *nativePanner) RolloffFactor() float64     { return n.rolloffFactor }
func (n *nativePanner) SetRolloffFactor(v float64) { n.rolloffFactor = v }
func (n *nativePanner) ConeInnerAngle() float64    { return n.coneInner }
func (n *nativePanner) SetConeInnerAngle(v float64) {
	n.coneInner = v
}
func (n *nativePanner) ConeOuterAngle() float64     { return n.coneOuter }
func (n *nativePanner) SetConeOuterAngle(v float64) { n.coneOuter = v }
func (n *nativePanner) ConeOuterGain() float64      { return n.coneOuterGain }
func (n *nativePanner) SetConeOuterGain(v float64)  { n.coneOuterGain = v }

type nativeStereoPanner struct {
	nativeNode
	pan *nativeParam
}

var _ StereoPannerNode = (*nativeStereoPanner)(nil)

func (n *nativeStereoPanner) Pan() AudioParam { return n.pan }
