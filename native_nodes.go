//go:build !(js && wasm)

package crossal

import "math"

// Native node types. Gain, Oscillator and BufferSource render
// real samples (Phase 1); the rest pass audio through until
// their DSP lands in Phase 2/3 (see docs/design.md).

type nativeGain struct {
	nativeNode
	gain *nativeParam
}

var _ GainNode = (*nativeGain)(nil)

func (n *nativeGain) Gain() AudioParam { return n.gain }

func (n *nativeGain) render(rs *renderState, out []float32, frames int) {
	if n.renderedQuantum == rs.quantum && n.renderedFrames == frames {
		copy(out, n.outputBuffer(frames))
		return
	}
	in := n.pullInputs(rs, frames)
	buf := n.outputBuffer(frames)
	gain := n.gain.valueAt(rs.time)
	for i := 0; i < frames*2; i++ {
		buf[i] = in[i] * gain
	}
	copy(out, buf)
	n.renderedQuantum = rs.quantum
	n.renderedFrames = frames
}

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

// activeAt reports whether the source is sounding at time t,
// and updates the ended callback when the stop time passes.
func (s *nativeScheduledSource) activeAt(t float64) bool {
	if !s.started || t < s.startTime {
		return false
	}
	if s.stopSet && t >= s.stopTime {
		s.fireEnded()
		return false
	}
	return true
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
	phase     float64
}

var _ OscillatorNode = (*nativeOscillator)(nil)

func (n *nativeOscillator) Type() OscillatorType     { return n.typ }
func (n *nativeOscillator) SetType(t OscillatorType) { n.typ = t }
func (n *nativeOscillator) Frequency() AudioParam    { return n.frequency }
func (n *nativeOscillator) Detune() AudioParam       { return n.detune }

// Start shadows the scheduled-source Start to reset the
// oscillator phase.
func (n *nativeOscillator) Start(when float64) {
	n.nativeScheduledSource.Start(when)
	n.phase = 0
}

func (n *nativeOscillator) render(rs *renderState, out []float32, frames int) {
	if n.renderedQuantum == rs.quantum && n.renderedFrames == frames {
		copy(out, n.outputBuffer(frames))
		return
	}
	buf := n.outputBuffer(frames)
	for i := range buf {
		buf[i] = 0
	}
	sampleRate := float64(rs.ctx.sampleRate)
	for i := 0; i < frames; i++ {
		t := rs.time + float64(i)/sampleRate
		if !n.activeAt(t) {
			continue
		}
		freq := float64(n.frequency.valueAt(t)) *
			math.Pow(2, float64(n.detune.valueAt(t))/1200)
		n.phase += 2 * math.Pi * freq / sampleRate
		v := float32(waveform(n.typ, n.phase))
		buf[i*2] = v
		buf[i*2+1] = v
	}
	copy(out, buf)
	n.renderedQuantum = rs.quantum
	n.renderedFrames = frames
}

// waveform evaluates one oscillator sample at the given phase
// in radians.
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
	hasDuration  bool
	duration     float64

	// Renderer state: playPos is the read position in buffer
	// frames, advanced per rendered frame.
	playPos float64
	posInit bool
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

// Start shadows the scheduled-source Start to reset the
// read position.
func (n *nativeBufferSource) Start(when float64) {
	n.nativeScheduledSource.Start(when)
	n.posInit = false
}

func (n *nativeBufferSource) StartOffset(when, offset float64) {
	n.Start(when)
	n.startOffset = offset
}

func (n *nativeBufferSource) StartOffsetDuration(when, offset, duration float64) {
	n.Start(when)
	n.startOffset = offset
	n.hasDuration = true
	n.duration = duration
}

func (n *nativeBufferSource) render(rs *renderState, out []float32, frames int) {
	if n.renderedQuantum == rs.quantum && n.renderedFrames == frames {
		copy(out, n.outputBuffer(frames))
		return
	}
	buf := n.outputBuffer(frames)
	for i := range buf {
		buf[i] = 0
	}
	buffer, ok := n.buffer.(*nativeBuffer)
	if ok && buffer != nil && n.started {
		if !n.posInit {
			n.playPos = n.startOffset * float64(buffer.sampleRate)
			n.posInit = true
		}
		sampleRate := float64(rs.ctx.sampleRate)
		rate := float64(n.playbackRate.valueAt(rs.time)) *
			math.Pow(2, float64(n.detune.valueAt(rs.time))/1200)
		step := rate * float64(buffer.sampleRate) / sampleRate
		loopStart := n.loopStart * float64(buffer.sampleRate)
		loopEnd := n.loopEnd * float64(buffer.sampleRate)
		if loopEnd <= loopStart {
			loopEnd = float64(buffer.length)
		}
		length := float64(buffer.length)
		for i := 0; i < frames; i++ {
			t := rs.time + float64(i)/sampleRate
			if !n.activeAt(t) {
				continue
			}
			if n.hasDuration && t-n.startTime >= n.duration {
				n.fireEnded()
				continue
			}
			if n.playPos >= length {
				if n.loop && loopEnd > loopStart {
					span := loopEnd - loopStart
					n.playPos = loopStart + math.Mod(n.playPos-loopStart, span)
				} else {
					n.fireEnded()
					continue
				}
			}
			if n.loop && n.playPos >= loopEnd && loopEnd > loopStart {
				n.playPos = loopStart + math.Mod(n.playPos-loopStart, loopEnd-loopStart)
			}
			buf[i*2] = buffer.sampleAt(0, n.playPos)
			buf[i*2+1] = buffer.sampleAt(1, n.playPos)
			n.playPos += step
		}
	}
	copy(out, buf)
	n.renderedQuantum = rs.quantum
	n.renderedFrames = frames
}

// --- processing nodes ---

type nativeBiquadFilter struct {
	nativeNode
	typ       BiquadFilterType
	frequency *nativeParam
	detune    *nativeParam
	q         *nativeParam
	gain      *nativeParam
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
}

var _ DynamicsCompressorNode = (*nativeCompressor)(nil)

func (n *nativeCompressor) Threshold() AudioParam { return n.threshold }
func (n *nativeCompressor) Knee() AudioParam      { return n.knee }
func (n *nativeCompressor) Ratio() AudioParam     { return n.ratio }
func (n *nativeCompressor) Reduction() float32    { return 0 }
func (n *nativeCompressor) Attack() AudioParam    { return n.attack }
func (n *nativeCompressor) Release() AudioParam   { return n.release }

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
