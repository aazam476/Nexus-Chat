package voice

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDecide(t *testing.T) {
	healthy := func(mode string) Policy { return Policy{Mode: mode, Cap: 4, TURNHealthy: true} }
	cases := []struct {
		name   string
		policy Policy
		shape  roomShape
		want   string
	}{
		{"auto small room uses a mesh", healthy(ModeAuto), roomShape{people: 2}, TransportP2P},
		{"auto at the cap still fits", healthy(ModeAuto), roomShape{people: 4}, TransportP2P},
		{"auto over the cap moves to LiveKit", healthy(ModeAuto), roomShape{people: 5}, TransportSFU},
		{"auto with four video senders moves to LiveKit", healthy(ModeAuto), roomShape{people: 4, senders: 4}, TransportSFU},
		{"auto with three video senders stays a mesh", healthy(ModeAuto), roomShape{people: 4, senders: 3}, TransportP2P},
		{"a LiveKit room stays on LiveKit", healthy(ModeAuto), roomShape{current: TransportSFU, people: 1}, TransportSFU},
		{"sfu mode always uses LiveKit", healthy(ModeSFU), roomShape{people: 1}, TransportSFU},
		{"no coturn means LiveKit", Policy{Mode: ModeAuto, Cap: 4}, roomShape{people: 2}, TransportSFU},
		{"no coturn in p2p mode means LiveKit", Policy{Mode: ModeP2P, Cap: 4}, roomShape{people: 2}, TransportSFU},
		{"p2p mode fits", healthy(ModeP2P), roomShape{people: 4, senders: 4}, TransportP2P},
		{"p2p mode over the cap is full", healthy(ModeP2P), roomShape{people: 5}, ""},
		{"a phone in an auto room means LiveKit", healthy(ModeAuto), roomShape{people: 2, liveKitOnly: true}, TransportSFU},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.want, decide(testCase.policy, testCase.shape))
		})
	}
}
