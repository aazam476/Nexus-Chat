package voice

// Voice modes the admin chooses (spec §4.9, ADR 0009).
const (
	// ModeAuto uses a P2P mesh up to the cap, then LiveKit. The default.
	ModeAuto = "auto"
	// ModeSFU always uses LiveKit.
	ModeSFU = "sfu"
	// ModeP2P always uses a mesh, refusing joins over the cap.
	ModeP2P = "p2p"
)

// Transports a room can use.
const (
	TransportP2P = "p2p"
	TransportSFU = "sfu"
)

// meshVideoLimit is how many people may send video or a screen in a mesh
// before Auto moves the room to LiveKit: each sender uploads one stream per
// peer, and upload, not headcount, is what breaks a mesh (ADR 0009).
const meshVideoLimit = 3

// Policy is the admin's voice settings with what is running.
type Policy struct {
	Mode string
	// Cap is the most people a mesh holds (2–8).
	Cap int
	// TURNHealthy reports whether coturn answers; without it a mesh cannot
	// cross most NATs, so only LiveKit is offered.
	TURNHealthy bool
}

// roomShape is what the transport decision looks at.
type roomShape struct {
	current string
	// people is how many would be in the room, counting a joiner.
	people int
	// senders is how many would be sending video or a screen.
	senders int
	// liveKitOnly is set when someone in the room cannot join a mesh.
	liveKitOnly bool
}

// decide picks a room's transport, or "" when a P2P-only room is full.
// A room on LiveKit stays there until everyone leaves: switching back would
// interrupt media for nothing (ADR 0009).
func decide(policy Policy, shape roomShape) string {
	if shape.current == TransportSFU {
		return TransportSFU
	}
	meshFits := shape.people <= policy.Cap
	switch {
	case policy.Mode == ModeSFU || !policy.TURNHealthy || shape.liveKitOnly:
		return TransportSFU
	case policy.Mode == ModeP2P && meshFits:
		return TransportP2P
	case policy.Mode == ModeP2P:
		return ""
	case meshFits && shape.senders <= meshVideoLimit:
		return TransportP2P
	default:
		return TransportSFU
	}
}
