//go:build !(js && wasm)

package crossal

import "math"

// --- AudioParam ---

type paramEventKind int

const (
	paramEventSetValue paramEventKind = iota
	paramEventLinearRamp
	paramEventExponentialRamp
	paramEventSetTarget
	paramEventCancel
	paramEventCancelAndHold
)

// paramEvent is one scheduled automation event. Events are
// recorded now and evaluated by valueAt when the engine
// backend applies automation (see engine_native.go).
type paramEvent struct {
	kind         paramEventKind
	value        float32
	time         float64
	timeConstant float32
}

type nativeParam struct {
	value    float32
	def      float32
	min, max float32
	events   []paramEvent
}

func newNativeParam(def, min, max float32) *nativeParam {
	return &nativeParam{value: def, def: def, min: min, max: max}
}

var _ AudioParam = (*nativeParam)(nil)

func (p *nativeParam) Value() float32 { return p.value }

func (p *nativeParam) SetValue(value float32) { p.value = value }

func (p *nativeParam) DefaultValue() float32 { return p.def }
func (p *nativeParam) MinValue() float32     { return p.min }
func (p *nativeParam) MaxValue() float32     { return p.max }

func (p *nativeParam) SetValueAtTime(value float32, startTime float64) {
	p.events = append(p.events, paramEvent{kind: paramEventSetValue, value: value, time: startTime})
}

func (p *nativeParam) LinearRampToValueAtTime(value float32, endTime float64) {
	p.events = append(p.events, paramEvent{kind: paramEventLinearRamp, value: value, time: endTime})
}

func (p *nativeParam) ExponentialRampToValueAtTime(value float32, endTime float64) {
	p.events = append(p.events, paramEvent{kind: paramEventExponentialRamp, value: value, time: endTime})
}

func (p *nativeParam) SetTargetAtTime(target float32, startTime float64, timeConstant float32) {
	p.events = append(p.events, paramEvent{
		kind: paramEventSetTarget, value: target, time: startTime, timeConstant: timeConstant,
	})
}

func (p *nativeParam) CancelScheduledValues(cancelTime float64) {
	kept := p.events[:0]
	for _, event := range p.events {
		if event.time < cancelTime {
			kept = append(kept, event)
		}
	}
	p.events = append(kept, paramEvent{kind: paramEventCancel, time: cancelTime})
}

func (p *nativeParam) CancelAndHoldAtTime(cancelTime float64) {
	p.events = append(p.events, paramEvent{kind: paramEventCancelAndHold, time: cancelTime})
}

// --- AudioNode base ---

// nativeNode is the shared base of the native node types. It
// records the graph connections in both directions: nodes
// holds the outgoing edges (for the public API) and inputs
// the incoming ones. The engine backend resolves chains from
// these records (see engine_native.go).
type nativeNode struct {
	ctx        *nativeContext
	numInputs  uint32
	numOutputs uint32
	nodes      []AudioNode
	params     []AudioParam
	inputs     []AudioNode

	// owner is the concrete node value (set by the Create*
	// constructors), used as this node's identity in the
	// connection graph.
	owner AudioNode
}

// baseNode exposes the shared node state.
func (n *nativeNode) baseNode() *nativeNode { return n }

func (n *nativeNode) Context() BaseAudioContext { return n.ctx }
func (n *nativeNode) NumberOfInputs() uint32    { return n.numInputs }
func (n *nativeNode) NumberOfOutputs() uint32   { return n.numOutputs }

func (n *nativeNode) addInput(source AudioNode) {
	for _, other := range n.inputs {
		if other == source {
			return
		}
	}
	n.inputs = append(n.inputs, source)
}

func (n *nativeNode) removeInput(source AudioNode) {
	for i, other := range n.inputs {
		if other == source {
			n.inputs = append(n.inputs[:i], n.inputs[i+1:]...)
			return
		}
	}
}

func (n *nativeNode) ConnectToNode(destination AudioNode) {
	for _, other := range n.nodes {
		if other == destination {
			return
		}
	}
	n.nodes = append(n.nodes, destination)
	if target, ok := destination.(interface{ addInput(AudioNode) }); ok && n.owner != nil {
		target.addInput(n.owner)
	}
	if n.ctx != nil {
		n.ctx.graphChanged()
	}
}

func (n *nativeNode) ConnectToParam(destination AudioParam) {
	for _, other := range n.params {
		if other == destination {
			return
		}
	}
	n.params = append(n.params, destination)
}

func (n *nativeNode) Disconnect() {
	for _, destination := range n.nodes {
		if target, ok := destination.(interface{ removeInput(AudioNode) }); ok && n.owner != nil {
			target.removeInput(n.owner)
		}
	}
	n.nodes = nil
	n.params = nil
	if n.ctx != nil {
		n.ctx.graphChanged()
	}
}

func (n *nativeNode) DisconnectFromNode(destination AudioNode) {
	for i, other := range n.nodes {
		if other == destination {
			n.nodes = append(n.nodes[:i], n.nodes[i+1:]...)
			if target, ok := destination.(interface{ removeInput(AudioNode) }); ok && n.owner != nil {
				target.removeInput(n.owner)
			}
			if n.ctx != nil {
				n.ctx.graphChanged()
			}
			return
		}
	}
}

func (n *nativeNode) DisconnectFromParam(destination AudioParam) {
	for i, other := range n.params {
		if other == destination {
			n.params = append(n.params[:i], n.params[i+1:]...)
			return
		}
	}
}

// --- AudioBuffer ---

type nativeFloat32Array struct {
	data []float32
}

func (a *nativeFloat32Array) Get(index int) float32        { return a.data[index] }
func (a *nativeFloat32Array) Set(index int, value float32) { a.data[index] = value }
func (a *nativeFloat32Array) CopyFrom(data []float32)      { copy(a.data, data) }

type nativeBuffer struct {
	sampleRate float32
	length     uint32
	channels   [][]float32
}

func newNativeBuffer(numChannels, length uint32, sampleRate float32) *nativeBuffer {
	channels := make([][]float32, numChannels)
	for i := range channels {
		channels[i] = make([]float32, length)
	}
	return &nativeBuffer{sampleRate: sampleRate, length: length, channels: channels}
}

var _ AudioBuffer = (*nativeBuffer)(nil)

func (b *nativeBuffer) SampleRate() float32 { return b.sampleRate }
func (b *nativeBuffer) Length() uint32      { return b.length }

func (b *nativeBuffer) Duration() float64 {
	return float64(b.length) / float64(b.sampleRate)
}

func (b *nativeBuffer) NumberOfChannels() uint32 { return uint32(len(b.channels)) }

func (b *nativeBuffer) GetChannelData(channel uint32) Float32Array {
	return &nativeFloat32Array{data: b.channels[channel]}
}

func (b *nativeBuffer) CopyToChannel(source []float32, channel, bufferOffset uint32) {
	copy(b.channels[channel][bufferOffset:], source)
}

// --- AudioParam automation evaluation ---

// valueAt evaluates the parameter at time t (in seconds),
// applying the scheduled automation events. The engine
// backend calls it from the process callback to push values
// onto engine objects; it renders no audio itself.
//
// The intrinsic value (set by SetValue) is the starting
// point, as if set at time zero. Events are evaluated in
// time order.
func (p *nativeParam) valueAt(t float64) float32 {
	if len(p.events) == 0 {
		return p.value
	}

	events := append([]paramEvent(nil), p.events...)
	for i := 1; i < len(events); i++ {
		for j := i; j > 0 && events[j].time < events[j-1].time; j-- {
			events[j], events[j-1] = events[j-1], events[j]
		}
	}

	lastTime := 0.0
	lastValue := float64(p.value)
	for i, event := range events {
		if t < event.time {
			// Inside the transition toward this event.
			switch event.kind {
			case paramEventLinearRamp:
				if event.time == lastTime {
					return float32(event.value)
				}
				ratio := (t - lastTime) / (event.time - lastTime)
				return float32(lastValue + (float64(event.value)-lastValue)*ratio)
			case paramEventExponentialRamp:
				if event.time == lastTime || lastValue == 0 || event.value == 0 {
					return float32(lastValue)
				}
				ratio := (t - lastTime) / (event.time - lastTime)
				return float32(lastValue * math.Pow(float64(event.value)/lastValue, ratio))
			default:
				return float32(lastValue)
			}
		}
		// t is at or past this event.
		switch event.kind {
		case paramEventSetValue, paramEventLinearRamp, paramEventExponentialRamp:
			lastValue = float64(event.value)
			lastTime = event.time
		case paramEventSetTarget:
			if i == len(events)-1 {
				return float32(float64(event.value) +
					(lastValue-float64(event.value))*
						math.Exp(-(t-event.time)/float64(event.timeConstant)))
			}
			// The approach continues until the next event:
			// advance along the curve to that event's time.
			nextTime := events[i+1].time
			lastValue = float64(event.value) +
				(lastValue-float64(event.value))*
					math.Exp(-(nextTime-event.time)/float64(event.timeConstant))
			lastTime = nextTime
		case paramEventCancel, paramEventCancelAndHold:
			return float32(lastValue)
		}
	}
	return float32(lastValue)
}

// --- Destination / Listener ---

type nativeDestination struct {
	nativeNode
}

var _ AudioDestinationNode = (*nativeDestination)(nil)

func (n *nativeDestination) MaxChannelCount() uint32 { return 2 }

type nativeListener struct {
	positionX, positionY, positionZ *nativeParam
	forwardX, forwardY, forwardZ    *nativeParam
	upX, upY, upZ                   *nativeParam
}

func newNativeListener(ctx *nativeContext) *nativeListener {
	param := func(def float32) *nativeParam {
		return newNativeParam(def, -3.4028235e38, 3.4028235e38)
	}
	return &nativeListener{
		positionX: param(0), positionY: param(0), positionZ: param(0),
		forwardX: param(0), forwardY: param(0), forwardZ: param(-1),
		upX: param(0), upY: param(1), upZ: param(0),
	}
}

var _ AudioListener = (*nativeListener)(nil)

func (l *nativeListener) PositionX() AudioParam { return l.positionX }
func (l *nativeListener) PositionY() AudioParam { return l.positionY }
func (l *nativeListener) PositionZ() AudioParam { return l.positionZ }
func (l *nativeListener) ForwardX() AudioParam  { return l.forwardX }
func (l *nativeListener) ForwardY() AudioParam  { return l.forwardY }
func (l *nativeListener) ForwardZ() AudioParam  { return l.forwardZ }
func (l *nativeListener) UpX() AudioParam       { return l.upX }
func (l *nativeListener) UpY() AudioParam       { return l.upY }
func (l *nativeListener) UpZ() AudioParam       { return l.upZ }

func (l *nativeListener) SetPosition(x, y, z float32) {
	l.positionX.SetValue(x)
	l.positionY.SetValue(y)
	l.positionZ.SetValue(z)
}

func (l *nativeListener) SetOrientation(x, y, z, xUp, yUp, zUp float32) {
	l.forwardX.SetValue(x)
	l.forwardY.SetValue(y)
	l.forwardZ.SetValue(z)
	l.upX.SetValue(xUp)
	l.upY.SetValue(yUp)
	l.upZ.SetValue(zUp)
}
