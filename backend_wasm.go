//go:build js && wasm

package crossal

import "github.com/mokiat/wasmal"

// NewAudioContext creates a new AudioContext. On WASM this is
// backed by the browser's Web Audio API through wasmal.
func NewAudioContext(options AudioContextOptions) AudioContext {
	return newWasmContext(wasmal.NewAudioContext(toWasmalOptions(options)))
}

func toWasmalOptions(options AudioContextOptions) wasmal.AudioContextOptions {
	result := wasmal.AudioContextOptions{
		SampleRate: options.SampleRate,
	}
	if options.LatencyHint.isSet {
		if options.LatencyHint.category != "" {
			result.LatencyHint = wasmal.LatencyHintCategory(
				wasmal.AudioContextLatencyCategory(options.LatencyHint.category))
		} else {
			result.LatencyHint = wasmal.LatencyHintSeconds(options.LatencyHint.seconds)
		}
	}
	return result
}

// --- promises ---

type wasmVoidPromise struct {
	inner wasmal.Promise[struct{}]
}

func (p *wasmVoidPromise) Then(cb func(struct{})) CleanupFunc {
	return CleanupFunc(p.inner.Then(cb))
}

func (p *wasmVoidPromise) Catch(cb func(err error)) CleanupFunc {
	return CleanupFunc(p.inner.Catch(cb))
}

type wasmBufferPromise struct {
	inner wasmal.Promise[wasmal.AudioBuffer]
}

func (p *wasmBufferPromise) Then(cb func(AudioBuffer)) CleanupFunc {
	return CleanupFunc(p.inner.Then(func(buffer wasmal.AudioBuffer) {
		cb(wrapBuffer(buffer))
	}))
}

func (p *wasmBufferPromise) Catch(cb func(err error)) CleanupFunc {
	return CleanupFunc(p.inner.Catch(cb))
}

// --- param / buffer / array ---

type wasmParam struct {
	inner wasmal.AudioParam
}

func wrapParam(param wasmal.AudioParam) AudioParam {
	if param == nil {
		return nil
	}
	return &wasmParam{inner: param}
}

func (p *wasmParam) wasmalParam() wasmal.AudioParam { return p.inner }

func (p *wasmParam) Value() float32        { return p.inner.Value() }
func (p *wasmParam) SetValue(v float32)    { p.inner.SetValue(v) }
func (p *wasmParam) DefaultValue() float32 { return p.inner.DefaultValue() }
func (p *wasmParam) MinValue() float32     { return p.inner.MinValue() }
func (p *wasmParam) MaxValue() float32     { return p.inner.MaxValue() }

func (p *wasmParam) SetValueAtTime(value float32, startTime float64) {
	p.inner.SetValueAtTime(value, startTime)
}

func (p *wasmParam) LinearRampToValueAtTime(value float32, endTime float64) {
	p.inner.LinearRampToValueAtTime(value, endTime)
}

func (p *wasmParam) ExponentialRampToValueAtTime(value float32, endTime float64) {
	p.inner.ExponentialRampToValueAtTime(value, endTime)
}

func (p *wasmParam) SetTargetAtTime(target float32, startTime float64, timeConstant float32) {
	p.inner.SetTargetAtTime(target, startTime, timeConstant)
}

func (p *wasmParam) CancelScheduledValues(cancelTime float64) {
	p.inner.CancelScheduledValues(cancelTime)
}

func (p *wasmParam) CancelAndHoldAtTime(cancelTime float64) {
	p.inner.CancelAndHoldAtTime(cancelTime)
}

type wasmFloat32Array struct {
	inner wasmal.Float32Array
}

func (a *wasmFloat32Array) Get(index int) float32        { return a.inner.Get(index) }
func (a *wasmFloat32Array) Set(index int, value float32) { a.inner.Set(index, value) }
func (a *wasmFloat32Array) CopyFrom(data []float32)      { a.inner.CopyFrom(data) }

type wasmBuffer struct {
	inner wasmal.AudioBuffer
}

func wrapBuffer(buffer wasmal.AudioBuffer) AudioBuffer {
	if buffer == nil {
		return nil
	}
	return &wasmBuffer{inner: buffer}
}

func unwrapBuffer(buffer AudioBuffer) wasmal.AudioBuffer {
	if buffer == nil {
		return nil
	}
	return buffer.(*wasmBuffer).inner
}

func (b *wasmBuffer) SampleRate() float32      { return b.inner.SampleRate() }
func (b *wasmBuffer) Length() uint32           { return b.inner.Length() }
func (b *wasmBuffer) Duration() float64        { return b.inner.Duration() }
func (b *wasmBuffer) NumberOfChannels() uint32 { return b.inner.NumberOfChannels() }

func (b *wasmBuffer) GetChannelData(channel uint32) Float32Array {
	return &wasmFloat32Array{inner: b.inner.GetChannelData(channel)}
}

func (b *wasmBuffer) CopyToChannel(source []float32, channel, bufferOffset uint32) {
	b.inner.CopyToChannel(source, channel, bufferOffset)
}

// --- node base ---

type wasmNode struct {
	inner wasmal.AudioNode
}

func (n *wasmNode) wasmalNode() wasmal.AudioNode { return n.inner }

func unwrapNode(node AudioNode) wasmal.AudioNode {
	if node == nil {
		return nil
	}
	return node.(interface{ wasmalNode() wasmal.AudioNode }).wasmalNode()
}

func unwrapParam(param AudioParam) wasmal.AudioParam {
	if param == nil {
		return nil
	}
	return param.(interface{ wasmalParam() wasmal.AudioParam }).wasmalParam()
}

func (n *wasmNode) Context() BaseAudioContext {
	return &wasmBaseContext{inner: n.inner.Context()}
}

func (n *wasmNode) NumberOfInputs() uint32  { return n.inner.NumberOfInputs() }
func (n *wasmNode) NumberOfOutputs() uint32 { return n.inner.NumberOfOutputs() }

func (n *wasmNode) ConnectToNode(destination AudioNode) {
	n.inner.ConnectToNode(unwrapNode(destination))
}

func (n *wasmNode) ConnectToParam(destination AudioParam) {
	n.inner.ConnectToParam(unwrapParam(destination))
}

func (n *wasmNode) Disconnect() { n.inner.Disconnect() }

func (n *wasmNode) DisconnectFromNode(destination AudioNode) {
	n.inner.DisconnectFromNode(unwrapNode(destination))
}

func (n *wasmNode) DisconnectFromParam(destination AudioParam) {
	n.inner.DisconnectFromParam(unwrapParam(destination))
}

// --- contexts ---

type wasmBaseContext struct {
	inner wasmal.BaseAudioContext
}

func (c *wasmBaseContext) Destination() AudioDestinationNode {
	dest := c.inner.Destination()
	return &wasmDestination{wasmNode: wasmNode{inner: dest}, inner: dest}
}

func (c *wasmBaseContext) SampleRate() float32  { return c.inner.SampleRate() }
func (c *wasmBaseContext) CurrentTime() float64 { return c.inner.CurrentTime() }

func (c *wasmBaseContext) Listener() AudioListener {
	return &wasmListener{inner: c.inner.Listener()}
}

func (c *wasmBaseContext) State() AudioContextState {
	return AudioContextState(c.inner.State())
}

func (c *wasmBaseContext) CreateBiquadFilter() BiquadFilterNode {
	node := c.inner.CreateBiquadFilter()
	return &wasmBiquadFilter{wasmNode: wasmNode{inner: node}, inner: node}
}

func (c *wasmBaseContext) CreateBuffer(numChannels, length uint32, sampleRate float32) AudioBuffer {
	return wrapBuffer(c.inner.CreateBuffer(numChannels, length, sampleRate))
}

func (c *wasmBaseContext) CreateBufferSource() AudioBufferSourceNode {
	node := c.inner.CreateBufferSource()
	return &wasmBufferSource{wasmNode: wasmNode{inner: node}, inner: node}
}

func (c *wasmBaseContext) CreateConvolver() ConvolverNode {
	node := c.inner.CreateConvolver()
	return &wasmConvolver{wasmNode: wasmNode{inner: node}, inner: node}
}

func (c *wasmBaseContext) CreateDelay(maxDelayTime float64) DelayNode {
	node := c.inner.CreateDelay(maxDelayTime)
	return &wasmDelay{wasmNode: wasmNode{inner: node}, inner: node}
}

func (c *wasmBaseContext) CreateDynamicsCompressor() DynamicsCompressorNode {
	node := c.inner.CreateDynamicsCompressor()
	return &wasmCompressor{wasmNode: wasmNode{inner: node}, inner: node}
}

func (c *wasmBaseContext) CreateGain() GainNode {
	node := c.inner.CreateGain()
	return &wasmGain{wasmNode: wasmNode{inner: node}, inner: node}
}

func (c *wasmBaseContext) CreateIIRFilter(feedforward, feedback []float64) IIRFilterNode {
	node := c.inner.CreateIIRFilter(feedforward, feedback)
	return &wasmIIRFilter{wasmNode: wasmNode{inner: node}, inner: node}
}

func (c *wasmBaseContext) CreateOscillator() OscillatorNode {
	node := c.inner.CreateOscillator()
	return &wasmOscillator{wasmNode: wasmNode{inner: node}, inner: node}
}

func (c *wasmBaseContext) CreatePanner() PannerNode {
	node := c.inner.CreatePanner()
	return &wasmPanner{wasmNode: wasmNode{inner: node}, inner: node}
}

func (c *wasmBaseContext) CreateStereoPanner() StereoPannerNode {
	node := c.inner.CreateStereoPanner()
	return &wasmStereoPanner{wasmNode: wasmNode{inner: node}, inner: node}
}

func (c *wasmBaseContext) DecodeAudioData(data []byte) Promise[AudioBuffer] {
	return &wasmBufferPromise{inner: c.inner.DecodeAudioData(data)}
}

type wasmContext struct {
	wasmBaseContext
	inner wasmal.AudioContext
}

// NewAudioContext stores the wasmal context in both the embedded
// base adapter and the concrete field.
func newWasmContext(inner wasmal.AudioContext) *wasmContext {
	return &wasmContext{
		wasmBaseContext: wasmBaseContext{inner: inner},
		inner:           inner,
	}
}

func (c *wasmContext) BaseLatency() float64   { return c.inner.BaseLatency() }
func (c *wasmContext) OutputLatency() float64 { return c.inner.OutputLatency() }

func (c *wasmContext) Close() Promise[struct{}] {
	return &wasmVoidPromise{inner: c.inner.Close()}
}

func (c *wasmContext) Resume() Promise[struct{}] {
	return &wasmVoidPromise{inner: c.inner.Resume()}
}

func (c *wasmContext) Suspend() Promise[struct{}] {
	return &wasmVoidPromise{inner: c.inner.Suspend()}
}

// --- listener ---

type wasmListener struct {
	inner wasmal.AudioListener
}

func (l *wasmListener) PositionX() AudioParam { return wrapParam(l.inner.PositionX()) }
func (l *wasmListener) PositionY() AudioParam { return wrapParam(l.inner.PositionY()) }
func (l *wasmListener) PositionZ() AudioParam { return wrapParam(l.inner.PositionZ()) }
func (l *wasmListener) ForwardX() AudioParam  { return wrapParam(l.inner.ForwardX()) }
func (l *wasmListener) ForwardY() AudioParam  { return wrapParam(l.inner.ForwardY()) }
func (l *wasmListener) ForwardZ() AudioParam  { return wrapParam(l.inner.ForwardZ()) }
func (l *wasmListener) UpX() AudioParam       { return wrapParam(l.inner.UpX()) }
func (l *wasmListener) UpY() AudioParam       { return wrapParam(l.inner.UpY()) }
func (l *wasmListener) UpZ() AudioParam       { return wrapParam(l.inner.UpZ()) }

func (l *wasmListener) SetPosition(x, y, z float32) {
	l.inner.SetPosition(x, y, z)
}

func (l *wasmListener) SetOrientation(x, y, z, xUp, yUp, zUp float32) {
	l.inner.SetOrientation(x, y, z, xUp, yUp, zUp)
}

// --- nodes ---

type wasmDestination struct {
	wasmNode
	inner wasmal.AudioDestinationNode
}

func (n *wasmDestination) MaxChannelCount() uint32 { return n.inner.MaxChannelCount() }

type wasmGain struct {
	wasmNode
	inner wasmal.GainNode
}

func (n *wasmGain) Gain() AudioParam { return wrapParam(n.inner.Gain()) }

type wasmOscillator struct {
	wasmNode
	inner wasmal.OscillatorNode
}

func (n *wasmOscillator) Type() OscillatorType { return OscillatorType(n.inner.Type()) }
func (n *wasmOscillator) SetType(t OscillatorType) {
	n.inner.SetType(wasmal.OscillatorType(t))
}
func (n *wasmOscillator) Frequency() AudioParam { return wrapParam(n.inner.Frequency()) }
func (n *wasmOscillator) Detune() AudioParam    { return wrapParam(n.inner.Detune()) }
func (n *wasmOscillator) Start(when float64)    { n.inner.Start(when) }
func (n *wasmOscillator) Stop(when float64)     { n.inner.Stop(when) }

func (n *wasmOscillator) SetOnEnded(onEnded func()) CleanupFunc {
	return CleanupFunc(n.inner.SetOnEnded(onEnded))
}

type wasmBufferSource struct {
	wasmNode
	inner wasmal.AudioBufferSourceNode
}

func (n *wasmBufferSource) Buffer() AudioBuffer { return wrapBuffer(n.inner.Buffer()) }
func (n *wasmBufferSource) SetBuffer(buffer AudioBuffer) {
	n.inner.SetBuffer(unwrapBuffer(buffer))
}
func (n *wasmBufferSource) PlaybackRate() AudioParam { return wrapParam(n.inner.PlaybackRate()) }
func (n *wasmBufferSource) Detune() AudioParam       { return wrapParam(n.inner.Detune()) }
func (n *wasmBufferSource) Loop() bool               { return n.inner.Loop() }
func (n *wasmBufferSource) SetLoop(loop bool)        { n.inner.SetLoop(loop) }
func (n *wasmBufferSource) LoopStart() float64       { return n.inner.LoopStart() }
func (n *wasmBufferSource) SetLoopStart(v float64)   { n.inner.SetLoopStart(v) }
func (n *wasmBufferSource) LoopEnd() float64         { return n.inner.LoopEnd() }
func (n *wasmBufferSource) SetLoopEnd(v float64)     { n.inner.SetLoopEnd(v) }
func (n *wasmBufferSource) Start(when float64)       { n.inner.Start(when) }
func (n *wasmBufferSource) Stop(when float64)        { n.inner.Stop(when) }

func (n *wasmBufferSource) StartOffset(when, offset float64) {
	n.inner.StartOffset(when, offset)
}

func (n *wasmBufferSource) StartOffsetDuration(when, offset, duration float64) {
	n.inner.StartOffsetDuration(when, offset, duration)
}

func (n *wasmBufferSource) SetOnEnded(onEnded func()) CleanupFunc {
	return CleanupFunc(n.inner.SetOnEnded(onEnded))
}

type wasmBiquadFilter struct {
	wasmNode
	inner wasmal.BiquadFilterNode
}

func (n *wasmBiquadFilter) Type() BiquadFilterType { return BiquadFilterType(n.inner.Type()) }
func (n *wasmBiquadFilter) SetType(t BiquadFilterType) {
	n.inner.SetType(wasmal.BiquadFilterType(t))
}
func (n *wasmBiquadFilter) Frequency() AudioParam { return wrapParam(n.inner.Frequency()) }
func (n *wasmBiquadFilter) Detune() AudioParam    { return wrapParam(n.inner.Detune()) }
func (n *wasmBiquadFilter) Q() AudioParam         { return wrapParam(n.inner.Q()) }
func (n *wasmBiquadFilter) Gain() AudioParam      { return wrapParam(n.inner.Gain()) }

type wasmDelay struct {
	wasmNode
	inner wasmal.DelayNode
}

func (n *wasmDelay) DelayTime() AudioParam { return wrapParam(n.inner.DelayTime()) }

type wasmConvolver struct {
	wasmNode
	inner wasmal.ConvolverNode
}

func (n *wasmConvolver) Buffer() AudioBuffer { return wrapBuffer(n.inner.Buffer()) }
func (n *wasmConvolver) SetBuffer(buffer AudioBuffer) {
	n.inner.SetBuffer(unwrapBuffer(buffer))
}
func (n *wasmConvolver) Normalize() bool     { return n.inner.Normalize() }
func (n *wasmConvolver) SetNormalize(v bool) { n.inner.SetNormalize(v) }

type wasmCompressor struct {
	wasmNode
	inner wasmal.DynamicsCompressorNode
}

func (n *wasmCompressor) Threshold() AudioParam { return wrapParam(n.inner.Threshold()) }
func (n *wasmCompressor) Knee() AudioParam      { return wrapParam(n.inner.Knee()) }
func (n *wasmCompressor) Ratio() AudioParam     { return wrapParam(n.inner.Ratio()) }
func (n *wasmCompressor) Reduction() float32    { return n.inner.Reduction() }
func (n *wasmCompressor) Attack() AudioParam    { return wrapParam(n.inner.Attack()) }
func (n *wasmCompressor) Release() AudioParam   { return wrapParam(n.inner.Release()) }

type wasmIIRFilter struct {
	wasmNode
	inner wasmal.IIRFilterNode
}

type wasmPanner struct {
	wasmNode
	inner wasmal.PannerNode
}

func (n *wasmPanner) PanningModel() PanningModelType {
	return PanningModelType(n.inner.PanningModel())
}
func (n *wasmPanner) SetPanningModel(m PanningModelType) {
	n.inner.SetPanningModel(wasmal.PanningModelType(m))
}
func (n *wasmPanner) PositionX() AudioParam    { return wrapParam(n.inner.PositionX()) }
func (n *wasmPanner) PositionY() AudioParam    { return wrapParam(n.inner.PositionY()) }
func (n *wasmPanner) PositionZ() AudioParam    { return wrapParam(n.inner.PositionZ()) }
func (n *wasmPanner) OrientationX() AudioParam { return wrapParam(n.inner.OrientationX()) }
func (n *wasmPanner) OrientationY() AudioParam { return wrapParam(n.inner.OrientationY()) }
func (n *wasmPanner) OrientationZ() AudioParam { return wrapParam(n.inner.OrientationZ()) }

func (n *wasmPanner) SetPosition(x, y, z float32)    { n.inner.SetPosition(x, y, z) }
func (n *wasmPanner) SetOrientation(x, y, z float32) { n.inner.SetOrientation(x, y, z) }

func (n *wasmPanner) DistanceModel() DistanceModelType {
	return DistanceModelType(n.inner.DistanceModel())
}
func (n *wasmPanner) SetDistanceModel(m DistanceModelType) {
	n.inner.SetDistanceModel(wasmal.DistanceModelType(m))
}
func (n *wasmPanner) RefDistance() float64        { return n.inner.RefDistance() }
func (n *wasmPanner) SetRefDistance(v float64)    { n.inner.SetRefDistance(v) }
func (n *wasmPanner) MaxDistance() float64        { return n.inner.MaxDistance() }
func (n *wasmPanner) SetMaxDistance(v float64)    { n.inner.SetMaxDistance(v) }
func (n *wasmPanner) RolloffFactor() float64      { return n.inner.RolloffFactor() }
func (n *wasmPanner) SetRolloffFactor(v float64)  { n.inner.SetRolloffFactor(v) }
func (n *wasmPanner) ConeInnerAngle() float64     { return n.inner.ConeInnerAngle() }
func (n *wasmPanner) SetConeInnerAngle(v float64) { n.inner.SetConeInnerAngle(v) }
func (n *wasmPanner) ConeOuterAngle() float64     { return n.inner.ConeOuterAngle() }
func (n *wasmPanner) SetConeOuterAngle(v float64) { n.inner.SetConeOuterAngle(v) }
func (n *wasmPanner) ConeOuterGain() float64      { return n.inner.ConeOuterGain() }
func (n *wasmPanner) SetConeOuterGain(v float64)  { n.inner.SetConeOuterGain(v) }

type wasmStereoPanner struct {
	wasmNode
	inner wasmal.StereoPannerNode
}

func (n *wasmStereoPanner) Pan() AudioParam { return wrapParam(n.inner.Pan()) }
