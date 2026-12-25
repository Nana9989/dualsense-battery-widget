//go:build !windows

package dualsense

// Poller is a non-Windows stub so unit tests and preview rendering run cleanly on Linux/macOS.
type Poller struct{}

// NewPoller returns a stub poller on non-Windows platforms.
func NewPoller() *Poller {
	return &Poller{}
}

// Poll returns a disconnected state on non-Windows platforms.
func (p *Poller) Poll() ControllerState {
	return ControllerState{
		Connected:   false,
		ProductName: "DualSense",
	}
}
