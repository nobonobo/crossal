//go:build !(js && wasm)

package crossal

import "math"

// The native renderer: a pull-model graph evaluator.
//
// Rendering proceeds in quanta of renderQuantum frames,
// matching the Web Audio render quantum. The output device
// callback pulls frames from the context; each quantum, the
// destination node's inputs are rendered recursively, with
// per-quantum memoization so a node feeding several others
// renders only once.
//
// Phase 1 scope: Destination (sum), Gain, Oscillator and
// AudioBufferSourceNode produce sound. Other node types pass
// their input through unchanged until their DSP lands in
// Phase 2/3.

const renderQuantum = 128

// renderer is implemented by every native node type.
type renderer interface {
	AudioNode

	// render writes frames stereo-interleaved frames into out.
	render(rs *renderState, out []float32, frames int)
}

type renderState struct {
	ctx      *nativeContext
	time     float64 // start time of this quantum, in seconds
	quantum  uint64  // quantum counter, for memoization
	visiting map[renderer]bool
}

// baseNode exposes the shared node state to the renderer.
func (n *nativeNode) baseNode() *nativeNode { return n }

func (n *nativeNode) outputBuffer(frames int) []float32 {
	if cap(n.outBuf) < frames*2 {
		n.outBuf = make([]float32, frames*2)
	}
	return n.outBuf[:frames*2]
}

func (n *nativeNode) inputBuffer(frames int) []float32 {
	if cap(n.inBuf) < frames*2 {
		n.inBuf = make([]float32, frames*2)
	}
	return n.inBuf[:frames*2]
}

// pullInputs renders and sums all nodes connected to n into
// n's input buffer and returns it.
func (n *nativeNode) pullInputs(rs *renderState, frames int) []float32 {
	buf := n.inputBuffer(frames)
	for i := range buf {
		buf[i] = 0
	}
	for _, input := range n.inputs {
		child, ok := input.(renderer)
		if !ok || rs.visiting[child] {
			continue
		}
		rs.visiting[child] = true
		tmp := child.(interface{ baseNode() *nativeNode }).baseNode().outputBuffer(frames)
		child.render(rs, tmp, frames)
		delete(rs.visiting, child)
		for i := 0; i < frames*2; i++ {
			buf[i] += tmp[i]
		}
	}
	return buf
}

// render is the default node behavior: pass the summed input
// through. Processing nodes override it.
func (n *nativeNode) render(rs *renderState, out []float32, frames int) {
	if n.renderedQuantum == rs.quantum && n.renderedFrames == frames {
		copy(out, n.outputBuffer(frames))
		return
	}
	in := n.pullInputs(rs, frames)
	copy(n.outputBuffer(frames), in)
	copy(out, in)
	n.renderedQuantum = rs.quantum
	n.renderedFrames = frames
}

// renderFrames renders frames stereo-interleaved frames of the
// context graph into out, advancing the context clock. It is
// called by the output device callback and by tests.
func (c *nativeContext) renderFrames(out []float32, frames int) {
	rs := &renderState{
		ctx:      c,
		visiting: make(map[renderer]bool),
	}
	done := 0
	for done < frames {
		chunk := frames - done
		if chunk > renderQuantum {
			chunk = renderQuantum
		}
		rs.time = float64(c.framesRendered) / float64(c.sampleRate)
		c.quantumCounter++
		rs.quantum = c.quantumCounter
		c.destination.render(rs, out[done*2:(done+chunk)*2], chunk)
		c.framesRendered += uint64(chunk)
		done += chunk
	}
}

// --- AudioParam automation evaluation ---

// valueAt evaluates the parameter at time t (in seconds),
// applying the scheduled automation events.
//
// The intrinsic value (set by SetValue) is the starting point,
// as if set at time zero. Events are evaluated in time order.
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
