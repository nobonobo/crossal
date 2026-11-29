package crossal

// AudioDestinationNode as described here:
// https://www.w3.org/TR/webaudio-1.1/#AudioDestinationNode
type AudioDestinationNode interface {
	AudioNode

	// MaxChannelCount returns the maximum number of channels
	// that the destination node can handle.
	MaxChannelCount() uint32
}
