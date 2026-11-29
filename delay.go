package crossal

// DelayNode as described here:
// https://www.w3.org/TR/webaudio-1.1/#DelayNode
type DelayNode interface {
	AudioNode

	// DelayTime returns the delay time parameter of this
	// DelayNode.
	DelayTime() AudioParam
}
