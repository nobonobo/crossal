//go:build !(js && wasm)

package crossal

import (
	"math"

	"github.com/nobonobo/miniaudio"
)

// The Engine-backed native renderer.
//
// There is no Go-side sample rendering anymore: every started
// source becomes a miniaudio Sound on the context's Engine,
// and the crossal connection graph is resolved into engine
// terms when a source starts (and when the graph changes):
//
//   - GainNodes on a source's path fold into the sound's
//     volume (their product).
//   - A StereoPannerNode folds into the sound's pan; a
//     PannerNode folds into the sound's spatialization
//     settings, with the context's listener mapped to the
//     engine's listener.
//   - BiquadFilterNodes and DelayNodes become the wrapper's
//     built-in nodes in the engine's node graph, chained
//     between the sound and the engine endpoint.
//   - A DynamicsCompressorNode becomes a wrapper ProcessNode
//     running crossal's own compressor DSP: miniaudio has no
//     compressor (the Phase 3 exception, see
//     compressor_native.go).
//   - Convolver and IIRFilter nodes pass through: miniaudio
//     has no equivalent for them.
//
// Only the first outgoing connection of each node is followed
// when resolving a chain; fan-out beyond the first path is not
// materialized. AudioParam automation is evaluated in Go (the
// existing valueAt) and applied to the engine objects from
// the engine's process callback, once per mixing block.

// fxCarrier is a crossal node that maps to a built-in node of
// the miniaudio wrapper inside the engine's graph.
type fxCarrier interface {
	// ensureNode creates the engine node on first use and
	// returns it as a generic node.
	ensureNode(c *nativeContext) *miniaudio.Node
	// closeNode releases the engine node.
	closeNode()
}

// resolvedChain is one source's downstream path, resolved
// into engine terms.
type resolvedChain struct {
	gains              []*nativeParam
	stereoPan          *nativeParam
	panner             *nativePanner
	fx                 []fxCarrier
	reachesDestination bool
}

// resolveChain walks the first-connection path from a node
// and collects what the engine needs from it.
func resolveChain(from AudioNode) resolvedChain {
	chain := resolvedChain{}
	seen := make(map[AudioNode]bool)
	cur := from
	for cur != nil && !seen[cur] {
		seen[cur] = true
		base, ok := cur.(interface{ baseNode() *nativeNode })
		if !ok {
			break
		}
		outs := base.baseNode().nodes
		if len(outs) == 0 {
			break
		}
		next := outs[0]
		switch n := next.(type) {
		case *nativeDestination:
			chain.reachesDestination = true
			return chain
		case *nativeGain:
			chain.gains = append(chain.gains, n.gain)
		case *nativeStereoPanner:
			chain.stereoPan = n.pan
		case *nativePanner:
			chain.panner = n
		case *nativeBiquadFilter:
			chain.fx = append(chain.fx, n)
		case *nativeDelay:
			chain.fx = append(chain.fx, n)
		case *nativeCompressor:
			chain.fx = append(chain.fx, n)
		}
		cur = next
	}
	return chain
}

// sourceEngineState is the engine-side life of one started
// source node.
type sourceEngineState struct {
	owner AudioNode
	sched *nativeScheduledSource
	kind  sourceKind

	sound *miniaudio.Sound
	maBuf *miniaudio.AudioBuffer
	chain resolvedChain

	// bufferRate is the sample rate of a buffer source's
	// buffer, folded into its pitch. Unused for oscillators.
	bufferRate float32

	// pitch is the pitch last pushed to the sound, slewed
	// toward the automation target across process blocks
	// (see applyPitch). pitchInit is false until the first
	// application, which snaps.
	pitch     float64
	pitchInit bool
}

type sourceKind int

const (
	sourceOscillator sourceKind = iota
	sourceBuffer
)

func (st *sourceEngineState) closeSound() {
	st.pitchInit = false
	if st.sound != nil {
		st.sound.Close()
		st.sound = nil
	}
	if st.maBuf != nil {
		st.maBuf.Close()
		st.maBuf = nil
	}
}

// materializePendingLocked starts every registered source
// whose Start was called before the engine existed. The
// caller holds c.mu.
func (c *nativeContext) materializePendingLocked() {
	for _, st := range c.sources {
		if st.sound == nil && st.sched.started {
			c.buildSoundLocked(st)
		}
	}
}

// registerSource records a source's engine state, building
// its sound immediately when the engine already exists.
func (c *nativeContext) registerSource(st *sourceEngineState) {
	c.mu.Lock()
	defer c.mu.Unlock()
	// A re-Start replaces the previous registration.
	for i, other := range c.sources {
		if other == st {
			c.sources = append(c.sources[:i], c.sources[i+1:]...)
			break
		}
	}
	c.sources = append(c.sources, st)
	if c.engine != nil {
		c.buildSoundLocked(st)
	}
}

// applyStop forwards a Stop call to a materialized sound.
func (c *nativeContext) applyStop(st *sourceEngineState) {
	if st == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if st.sound == nil {
		return
	}
	if st.sched.stopSet {
		when := st.sched.stopTime
		if when <= c.CurrentTime() {
			_ = st.sound.Stop()
		} else {
			st.sound.SetStopTimeInPCMFrames(uint64(when * float64(c.sampleRate)))
		}
	}
}

// graphChanged rewires every materialized source after a
// connection change. Sounds keep playing; only their routing
// and folded settings are refreshed.
func (c *nativeContext) graphChanged() {
	if c.engine == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, st := range c.sources {
		if st.sound != nil {
			c.wireSoundLocked(st)
		}
	}
}

// buildSoundLocked creates the miniaudio sound for a source
// and wires it into the engine graph. The caller holds c.mu.
func (c *nativeContext) buildSoundLocked(st *sourceEngineState) {
	st.closeSound()

	var dataSource miniaudio.DataSource
	switch st.kind {
	case sourceBuffer:
		src := st.owner.(*nativeBufferSource)
		maBuf := src.buildAudioBuffer(c)
		if maBuf == nil {
			return
		}
		st.maBuf = maBuf
		dataSource = maBuf
	case sourceOscillator:
		src := st.owner.(*nativeOscillator)
		maBuf, err := miniaudio.NewAudioBuffer(1, c.oscTable(src.typ))
		if err != nil {
			return
		}
		st.maBuf = maBuf
		dataSource = maBuf
	}

	sound, err := c.engine.PlaySoundFromDataSource(dataSource, miniaudio.SoundFlagNoDefaultAttachment, nil)
	if err != nil {
		st.closeSound()
		return
	}
	st.sound = sound

	if st.kind == sourceOscillator {
		sound.SetLooping(true)
	}
	if src, ok := st.owner.(*nativeBufferSource); ok && src.loop {
		sound.SetLooping(true)
	}

	// Natural ends arrive through the sound's end callback;
	// scheduled stops are detected in the process tick (the
	// end callback does not fire for those).
	sched := st.sched
	sound.SetEndCallback(func() { sched.fireEnded() })

	c.wireSoundLocked(st)

	// Scheduling on the engine's global clock, which is the
	// context's clock.
	if st.sched.startTime > c.CurrentTime() {
		sound.SetStartTimeInPCMFrames(uint64(st.sched.startTime * float64(c.sampleRate)))
	}
	if st.sched.stopSet {
		sound.SetStopTimeInPCMFrames(uint64(st.sched.stopTime * float64(c.sampleRate)))
	}
	_ = sound.Start()
}

// wireSoundLocked (re)attaches a sound through its resolved
// chain to the engine endpoint and refreshes the settings
// that are folded into the sound itself. The caller holds
// c.mu.
func (c *nativeContext) wireSoundLocked(st *sourceEngineState) {
	st.chain = resolveChain(st.owner)
	sound := st.sound
	if sound == nil {
		return
	}
	_ = sound.Node().DetachAllOutputBuses()
	prev := sound.Node()
	for _, fx := range st.chain.fx {
		node := fx.ensureNode(c)
		if node == nil {
			continue
		}
		_ = prev.AttachOutputBus(0, node, 0)
		prev = node
	}
	if st.chain.reachesDestination {
		_ = prev.AttachOutputBus(0, c.engine.Endpoint(), 0)
	}
	if st.chain.panner != nil {
		sound.SetSpatializationEnabled(true)
		applyPannerStatic(sound, st.chain.panner)
	} else {
		sound.SetSpatializationEnabled(false)
	}
	st.applyParams(c, c.CurrentTime(), 0)
}

// applyPannerStatic pushes a PannerNode's non-automated
// settings onto a sound.
func applyPannerStatic(sound *miniaudio.Sound, p *nativePanner) {
	switch p.distanceModel {
	case DistanceModelTypeLinear:
		sound.SetAttenuationModel(miniaudio.AttenuationModelLinear)
	case DistanceModelTypeExponential:
		sound.SetAttenuationModel(miniaudio.AttenuationModelExponential)
	default:
		sound.SetAttenuationModel(miniaudio.AttenuationModelInverse)
	}
	sound.SetMinDistance(float32(p.refDistance))
	sound.SetMaxDistance(float32(p.maxDistance))
	sound.SetRolloff(float32(p.rolloffFactor))
	sound.SetCone(float32(p.coneInner*math.Pi/180), float32(p.coneOuter*math.Pi/180), float32(p.coneOuterGain))
}

// pitchSmoothTau is the time constant, in seconds, of the
// slew applied to pitch changes. Browsers evaluate a-rate
// AudioParams per sample, so a scheduled glide is perfectly
// smooth there; the engine applies values once per mixing
// block, which turns the same glide into audible steps.
// Slewing the applied pitch across blocks approximates the
// per-sample behavior. The constant is short enough that a
// deliberate step still lands within ~20 ms.
const pitchSmoothTau = 0.004

// applyPitch pushes a pitch target to the sound, slewed over
// dt seconds (the time since the previous application). A
// non-positive dt snaps, which is what wiring does.
func (st *sourceEngineState) applyPitch(sound *miniaudio.Sound, target, dt float64) {
	if !st.pitchInit || dt <= 0 {
		st.pitch = target
		st.pitchInit = true
	} else {
		alpha := 1 - math.Exp(-dt/pitchSmoothTau)
		st.pitch += (target - st.pitch) * alpha
	}
	sound.SetPitch(float32(st.pitch))
}

// applyParams pushes the current automation values of a
// source's chain onto its sound. dt is the time since the
// previous application (zero snaps pitch; see applyPitch).
func (st *sourceEngineState) applyParams(c *nativeContext, t, dt float64) {
	sound := st.sound
	if sound == nil {
		return
	}
	gain := 1.0
	for _, param := range st.chain.gains {
		gain *= float64(param.valueAt(t))
	}
	sound.SetVolume(float32(gain))

	switch st.kind {
	case sourceOscillator:
		osc := st.owner.(*nativeOscillator)
		freq := float64(osc.frequency.valueAt(t)) * math.Pow(2, float64(osc.detune.valueAt(t))/1200)
		if freq < 0.01 {
			freq = 0.01
		}
		st.applyPitch(sound, freq/oscBaseFreq(c), dt)
	case sourceBuffer:
		src := st.owner.(*nativeBufferSource)
		rate := float64(src.playbackRate.valueAt(t)) * math.Pow(2, float64(src.detune.valueAt(t))/1200)
		if st.bufferRate > 0 {
			rate *= float64(st.bufferRate) / float64(c.sampleRate)
		}
		if rate < 0 {
			rate = 0
		}
		st.applyPitch(sound, rate, dt)
	}

	if st.chain.panner != nil {
		p := st.chain.panner
		sound.SetPosition(p.positionX.valueAt(t), p.positionY.valueAt(t), p.positionZ.valueAt(t))
		sound.SetDirection(p.orientationX.valueAt(t), p.orientationY.valueAt(t), p.orientationZ.valueAt(t))
	} else if st.chain.stereoPan != nil {
		pan := st.chain.stereoPan.valueAt(t)
		if pan < -1 {
			pan = -1
		} else if pan > 1 {
			pan = 1
		}
		sound.SetPan(pan)
	}
}

// onEngineProcess runs once per mixing block on the engine's
// processing thread: it applies automation values and checks
// for scheduled stops.
func (c *nativeContext) onEngineProcess() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.engine == nil {
		return
	}
	t := c.CurrentTime()
	dt := 0.0
	if c.processStarted {
		dt = t - c.lastProcessTime
	}
	c.lastProcessTime = t
	c.processStarted = true

	// The listener follows the context's AudioListener.
	l := c.listener
	c.engine.ListenerSetPosition(0, l.positionX.valueAt(t), l.positionY.valueAt(t), l.positionZ.valueAt(t))
	c.engine.ListenerSetDirection(0, l.forwardX.valueAt(t), l.forwardY.valueAt(t), l.forwardZ.valueAt(t))
	c.engine.ListenerSetWorldUp(0, l.upX.valueAt(t), l.upY.valueAt(t), l.upZ.valueAt(t))

	for _, st := range c.sources {
		if st.sound == nil {
			continue
		}
		st.applyParams(c, t, dt)
		// Scheduled stops do not fire the sound's end
		// callback; deliver the source's onEnded here.
		if st.sched.stopSet && !st.sched.endedFired && t >= st.sched.stopTime {
			st.sched.fireEnded()
		}
	}

	// Biquad and delay parameters are not folded into sounds;
	// push them onto their engine nodes when they change.
	seen := make(map[fxCarrier]bool)
	for _, st := range c.sources {
		for _, fx := range st.chain.fx {
			if seen[fx] {
				continue
			}
			seen[fx] = true
			switch n := fx.(type) {
			case *nativeBiquadFilter:
				n.applyToNode(c, t)
			case *nativeCompressor:
				n.applyToNode(c, t)
			case *nativeDelay:
				if n.needsRebuild(c) {
					c.graphChangedLocked()
				}
			}
		}
	}
}

// graphChangedLocked is graphChanged for callers holding c.mu.
func (c *nativeContext) graphChangedLocked() {
	for _, st := range c.sources {
		if st.sound != nil {
			c.wireSoundLocked(st)
		}
	}
}

// readPCMFrames pumps a headless engine (tests only).
func (c *nativeContext) readPCMFrames(frames int) []float32 {
	if c.engine == nil {
		return nil
	}
	out := make([]float32, frames*2)
	_, _ = c.engine.ReadPCMFrames(uint64(frames), out)
	return out
}

// --- Biquad ---

// applyToNode pushes the filter's current parameter values
// onto its engine node, reinitializing it with RBJ
// coefficients when they changed.
func (n *nativeBiquadFilter) applyToNode(c *nativeContext, t float64) {
	if n.engineNode == nil {
		return
	}
	freq := float64(n.frequency.valueAt(t)) * math.Pow(2, float64(n.detune.valueAt(t))/1200)
	q := float64(n.q.valueAt(t))
	gain := float64(n.gain.valueAt(t))
	if n.appliedSet && n.appliedType == n.typ &&
		math.Abs(freq-n.appliedFreq) < 0.01 && math.Abs(q-n.appliedQ) < 0.001 &&
		math.Abs(gain-n.appliedGain) < 0.001 {
		return
	}
	b0, b1, b2, a0, a1, a2 := rbjCoefficients(n.typ, float64(c.sampleRate), freq, q, gain)
	if err := n.engineNode.Reinit(b0, b1, b2, a0, a1, a2); err == nil {
		n.appliedSet = true
		n.appliedType = n.typ
		n.appliedFreq = freq
		n.appliedQ = q
		n.appliedGain = gain
	}
}

func (n *nativeBiquadFilter) ensureNode(c *nativeContext) *miniaudio.Node {
	if n.engineNode != nil {
		return n.engineNode.Node()
	}
	config := miniaudio.NewBiquadNodeConfig(2, 1, 0, 0, 1, 0, 0)
	defer config.Close()
	node := miniaudio.NewBiquadNode(c.engine.NodeGraph(), config, nil)
	if node == nil {
		return nil
	}
	n.engineNode = node
	c.fxNodes = append(c.fxNodes, n)
	n.appliedSet = false
	n.applyToNode(c, c.CurrentTime())
	return node.Node()
}

func (n *nativeBiquadFilter) closeNode() {
	if n.engineNode != nil {
		n.engineNode.Close()
		n.engineNode = nil
	}
}

// rbjCoefficients computes the RBJ audio EQ cookbook
// coefficients for a Web Audio biquad filter type. This is
// parameter conversion for miniaudio's biquad node, not a
// filter implementation.
func rbjCoefficients(typ BiquadFilterType, sampleRate, freq, q, gainDB float64) (b0, b1, b2, a0, a1, a2 float64) {
	if freq <= 0 {
		freq = 1
	}
	if freq > sampleRate/2 {
		freq = sampleRate / 2
	}
	if q <= 0 {
		q = 0.0001
	}
	w := 2 * math.Pi * freq / sampleRate
	alpha := math.Sin(w) / (2 * q)
	cosw := math.Cos(w)
	A := math.Pow(10, gainDB/40)
	switch typ {
	case BiquadFilterTypeHighpass:
		b0 = (1 + cosw) / 2
		b1 = -(1 + cosw)
		b2 = (1 + cosw) / 2
		a0 = 1 + alpha
		a1 = -2 * cosw
		a2 = 1 - alpha
	case BiquadFilterTypeBandpass:
		b0 = alpha
		b1 = 0
		b2 = -alpha
		a0 = 1 + alpha
		a1 = -2 * cosw
		a2 = 1 - alpha
	case BiquadFilterTypeNotch:
		b0 = 1
		b1 = -2 * cosw
		b2 = 1
		a0 = 1 + alpha
		a1 = -2 * cosw
		a2 = 1 - alpha
	case BiquadFilterTypeAllpass:
		b0 = 1 - alpha
		b1 = -2 * cosw
		b2 = 1 + alpha
		a0 = 1 + alpha
		a1 = -2 * cosw
		a2 = 1 - alpha
	case BiquadFilterTypePeaking:
		b0 = 1 + alpha*A
		b1 = -2 * cosw
		b2 = 1 - alpha*A
		a0 = 1 + alpha/A
		a1 = -2 * cosw
		a2 = 1 - alpha/A
	case BiquadFilterTypeLowshelf:
		sqrtA := math.Sqrt(A)
		b0 = A * ((A + 1) - (A-1)*cosw + 2*sqrtA*alpha)
		b1 = 2 * A * ((A - 1) - (A+1)*cosw)
		b2 = A * ((A + 1) - (A-1)*cosw - 2*sqrtA*alpha)
		a0 = (A + 1) + (A-1)*cosw + 2*sqrtA*alpha
		a1 = -2 * ((A - 1) + (A+1)*cosw)
		a2 = (A + 1) + (A-1)*cosw - 2*sqrtA*alpha
	case BiquadFilterTypeHighshelf:
		sqrtA := math.Sqrt(A)
		b0 = A * ((A + 1) + (A-1)*cosw + 2*sqrtA*alpha)
		b1 = -2 * A * ((A - 1) + (A+1)*cosw)
		b2 = A * ((A + 1) + (A-1)*cosw - 2*sqrtA*alpha)
		a0 = (A + 1) - (A-1)*cosw + 2*sqrtA*alpha
		a1 = 2 * ((A - 1) - (A+1)*cosw)
		a2 = (A + 1) - (A-1)*cosw - 2*sqrtA*alpha
	default: // lowpass
		b0 = (1 - cosw) / 2
		b1 = 1 - cosw
		b2 = (1 - cosw) / 2
		a0 = 1 + alpha
		a1 = -2 * cosw
		a2 = 1 - alpha
	}
	return b0, b1, b2, a0, a1, a2
}

// --- Delay ---

// needsRebuild reports whether the delay time changed enough
// to require a new engine node (miniaudio fixes the delay
// length at node creation).
func (n *nativeDelay) needsRebuild(c *nativeContext) bool {
	if n.engineNode == nil {
		return false
	}
	want := float64(n.delayTime.Value())
	return math.Abs(want-n.materializedDelay)*float64(c.sampleRate) >= 1
}

func (n *nativeDelay) ensureNode(c *nativeContext) *miniaudio.Node {
	delay := float64(n.delayTime.Value())
	if n.engineNode != nil && !n.needsRebuild(c) {
		return n.engineNode.Node()
	}
	n.closeNode()
	frames := uint32(delay * float64(c.sampleRate))
	if frames < 1 {
		frames = 1
	}
	maxFrames := uint32(n.maxDelay * float64(c.sampleRate))
	if frames > maxFrames {
		frames = maxFrames
	}
	config := miniaudio.NewDelayNodeConfig(2, uint32(c.sampleRate), frames, 0)
	defer config.Close()
	node := miniaudio.NewDelayNode(c.engine.NodeGraph(), config, nil)
	if node == nil {
		return nil
	}
	n.engineNode = node
	c.fxNodes = append(c.fxNodes, n)
	n.materializedDelay = delay
	return node.Node()
}

func (n *nativeDelay) closeNode() {
	if n.engineNode != nil {
		n.engineNode.Close()
		n.engineNode = nil
	}
}

// --- Oscillator wavetables ---

const (
	oscTableFrames = 4096
	oscTableCycles = 128
)

// oscBaseFreq is the frequency the shared wavetable sounds
// at when played at pitch 1: the table holds oscTableCycles
// whole cycles in oscTableFrames frames.
func oscBaseFreq(c *nativeContext) float64 {
	return oscTableCycles * float64(c.sampleRate) / oscTableFrames
}

// oscTable returns the baked single-cycle-loop wavetable for
// a waveform type, cached per context.
func (c *nativeContext) oscTable(typ OscillatorType) []float32 {
	if c.oscTables == nil {
		c.oscTables = make(map[OscillatorType][]float32)
	}
	if table, ok := c.oscTables[typ]; ok {
		return table
	}
	table := make([]float32, oscTableFrames)
	for i := range table {
		phase := 2 * math.Pi * oscTableCycles * float64(i) / oscTableFrames
		table[i] = float32(waveform(typ, phase))
	}
	c.oscTables[typ] = table
	return table
}

// buildAudioBuffer interleaves a crossal buffer into a
// miniaudio audio buffer for one buffer source, seeking to
// the source's start offset.
func (n *nativeBufferSource) buildAudioBuffer(c *nativeContext) *miniaudio.AudioBuffer {
	buffer, ok := n.buffer.(*nativeBuffer)
	if !ok || buffer == nil || len(buffer.channels) == 0 {
		maBuf, err := miniaudio.NewAudioBuffer(2, make([]float32, 2))
		if err != nil {
			return nil
		}
		return maBuf
	}
	channels := len(buffer.channels)
	interleaved := make([]float32, int(buffer.length)*channels)
	for i := 0; i < int(buffer.length); i++ {
		for ch := 0; ch < channels; ch++ {
			interleaved[i*channels+ch] = buffer.channels[ch][i]
		}
	}
	maBuf, err := miniaudio.NewAudioBuffer(uint32(channels), interleaved)
	if err != nil {
		return nil
	}
	if n.startOffset > 0 {
		_ = maBuf.SeekToPCMFrame(uint64(n.startOffset * float64(buffer.sampleRate)))
	}
	return maBuf
}
