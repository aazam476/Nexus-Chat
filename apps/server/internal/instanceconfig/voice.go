package instanceconfig

import (
	"context"
	"errors"
	"slices"
)

// Voice modes (spec §4.9, ADR 0009).
const (
	// VoiceAuto uses a P2P mesh for small calls and LiveKit above the cap.
	// It is the default.
	VoiceAuto = "auto"
	// VoiceSFU always uses LiveKit.
	VoiceSFU = "sfu"
	// VoiceP2P always uses a mesh and refuses joins over the cap.
	VoiceP2P = "p2p"
)

// Bounds on how many people a mesh holds: every device uploads to every
// other, so past eight a mesh fails on ordinary connections.
const (
	minimumP2PCap = 2
	maximumP2PCap = 8
	defaultP2PCap = 6
)

// ErrInvalidVoice means a mode other than auto, sfu or p2p, or a cap
// outside 2–8.
var ErrInvalidVoice = errors.New(`voice mode is "auto", "sfu" or "p2p", with a P2P cap from 2 to 8`)

// VoicePolicy is the admin's voice settings.
type VoicePolicy struct {
	Mode   string `json:"mode"`
	P2PCap int    `json:"p2pCap"`
}

// Voice returns the instance's voice settings.
func (service *Service) Voice(ctx context.Context) (VoicePolicy, error) {
	policy := VoicePolicy{Mode: VoiceAuto, P2PCap: defaultP2PCap}
	_, err := service.Load(ctx, KeyVoice, &policy)
	return policy, err
}

// VoiceSettings returns the mode and cap (it implements voice.Settings).
func (service *Service) VoiceSettings(ctx context.Context) (string, int, error) {
	policy, err := service.Voice(ctx)
	return policy.Mode, policy.P2PCap, err
}

// SetVoice changes the instance's voice settings.
func (service *Service) SetVoice(ctx context.Context, policy VoicePolicy) error {
	known := slices.Contains([]string{VoiceAuto, VoiceSFU, VoiceP2P}, policy.Mode)
	if !known || policy.P2PCap < minimumP2PCap || policy.P2PCap > maximumP2PCap {
		return ErrInvalidVoice
	}
	return service.Save(ctx, KeyVoice, policy)
}
