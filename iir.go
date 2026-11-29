package crossal

// IIRFilterNode as described here:
// https://www.w3.org/TR/webaudio-1.1/#IIRFilterNode
//
// Note: wasmal implements node creation only (no
// GetFrequencyResponse), and crossal mirrors that for now.
type IIRFilterNode interface {
	AudioNode
}
