package federation

import (
	"crypto/ed25519"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// FuzzActorOf parses arbitrary Nexus-Actor headers: it must never panic,
// and it accepts only "-" or "@name@origin" with a valid local username.
func FuzzActorOf(f *testing.F) {
	for _, seed := range []string{"-", "@ada@home.example", "@ada@other.example", "ada@home.example", "@@home.example", "@a@b@home.example"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, header string) {
		name, err := actorOf(header, "home.example")
		if err != nil {
			return
		}
		if header == "-" {
			if name != "" {
				t.Fatalf("the instance itself became %q", name)
			}
			return
		}
		if header != "@"+name+"@home.example" || !usernamePattern.MatchString(name) {
			t.Fatalf("accepted %q as %q", header, name)
		}
	})
}

// FuzzDiscoveryDocuments parses arbitrary discovery documents: it must
// never panic, and a peer it accepts speaks version 1 over HTTPS and has
// only whole Ed25519 keys.
func FuzzDiscoveryDocuments(f *testing.F) {
	f.Add(`{"protocol":"nexus-chat-federation","versions":["1"],"api_base":"https://other.example/federation/v1",` +
		`"keys":[{"keyid":"k","alg":"ed25519","public_key":"` + strings.Repeat("A", 43) + `"}]}`)
	f.Add(`{"protocol":"nexus-chat-federation","versions":["2"],"api_base":"http://other.example"}`)
	f.Add(`{"keys":[{"alg":"ed25519","public_key":"!!"}]}`)
	f.Fuzz(func(t *testing.T, body string) {
		var parsed document
		if json.Unmarshal([]byte(body), &parsed) != nil {
			return
		}
		peer, err := peerFrom("other.example", parsed)
		if err != nil {
			return
		}
		if !httpsBase(peer.APIBase) && !httpsBase(peer.APIBase+"/") {
			t.Fatalf("accepted API base %q", peer.APIBase)
		}
		for id, key := range peer.Keys {
			if len(key) != ed25519.PublicKeySize {
				t.Fatalf("key %q has %d bytes", id, len(key))
			}
		}
	})
}

// FuzzCacheLifetimes reads arbitrary Cache-Control headers: the lifetime
// is never negative and never above the cap.
func FuzzCacheLifetimes(f *testing.F) {
	for _, seed := range []string{"max-age=300", "public, MAX-AGE=99999999999", "max-age=-1", "no-store", ""} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, header string) {
		if got := lifetime(header); got < 0 || got > maximumCache || got > 365*24*time.Hour {
			t.Fatalf("lifetime %v for %q", got, header)
		}
	})
}
