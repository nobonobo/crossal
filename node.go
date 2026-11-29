package crossal

// AudioNode as described here:
// https://www.w3.org/TR/webaudio-1.1/#AudioNode
type AudioNode interface {

	// Context returns the AudioContext which owns this node.
	Context() BaseAudioContext

	// NumberOfInputs returns the number of inputs feeding into
	// this node.
	NumberOfInputs() uint32

	// NumberOfOutputs returns the number of outputs leading out
	// of this node.
	NumberOfOutputs() uint32

	// ConnectToNode connects this node to another AudioNode.
	ConnectToNode(destination AudioNode)

	// ConnectToParam connects this node to an AudioParam.
	ConnectToParam(destination AudioParam)

	// Disconnect disconnects this node from all outputs.
	Disconnect()

	// DisconnectFromNode disconnects this node from the
	// specified destination node.
	DisconnectFromNode(destination AudioNode)

	// DisconnectFromParam disconnects this node from the
	// specified destination param.
	DisconnectFromParam(destination AudioParam)
}
