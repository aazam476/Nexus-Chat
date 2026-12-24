package httpsignature

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// FuzzVerify feeds Verify arbitrary signature headers and bodies. Whatever
// arrives, it must return one of the profile's errors (or accept a request
// the real key signed) and never panic.
func FuzzVerify(f *testing.F) {
	home := newKeys(f)
	signed := httptest.NewRequestWithContext(f.Context(), http.MethodPost, "https://relay.example.com/v1/push", strings.NewReader("{}"))
	if err := Sign(signed, home.private, "home.example"); err != nil {
		f.Fatal(err)
	}
	f.Add(signed.Header.Get("Signature-Input"), signed.Header.Get("Signature"), signed.Header.Get("Content-Digest"), "{}")
	f.Add(`nexus=("@method");keyid="home.example"`, "nexus=:AA==:", "sha-256=:AA==:", "")
	f.Add("", "", "", "x")

	f.Fuzz(func(t *testing.T, input string, signature string, digest string, body string) {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "https://relay.example.com/v1/push", strings.NewReader(body))
		request.Header.Set("Signature-Input", input)
		request.Header.Set("Signature", signature)
		request.Header.Set("Content-Digest", digest)

		_, err := Verify(request, knows("home.example", home.public))

		if err != nil && !errors.Is(err, ErrUnsigned) && !errors.Is(err, ErrInvalid) && !errors.Is(err, ErrUnknownKey) {
			t.Fatalf("unexpected error kind: %v", err)
		}
	})
}

// FuzzVerifyFederation does the same for the federation profile, with the
// headers it covers fuzzed too.
func FuzzVerifyFederation(f *testing.F) {
	home := newKeys(f)
	signed := httptest.NewRequestWithContext(f.Context(), http.MethodPost, "https://other.example/federation/v1/act", strings.NewReader("{}"))
	signed.Header.Set("Nexus-Origin", "home.example")
	signed.Header.Set("Nexus-Actor", "-")
	signed.Header.Set("Nexus-Request-Id", "1")
	if err := Federation().Sign(signed, home.private, "home-1", "n"); err != nil {
		f.Fatal(err)
	}
	f.Add(signed.Header.Get("Signature-Input"), signed.Header.Get("Signature"), "home.example", "-", "{}")
	f.Add(`nexus=("@method");keyid="home-1";nonce="n";created=1`, "nexus=:AA==:", "", "", "")

	f.Fuzz(func(t *testing.T, input string, signature string, origin string, actor string, body string) {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "https://other.example/federation/v1/act", strings.NewReader(body))
		request.Header.Set("Signature-Input", input)
		request.Header.Set("Signature", signature)
		request.Header.Set("Content-Digest", signed.Header.Get("Content-Digest"))
		request.Header.Set("Nexus-Origin", origin)
		request.Header.Set("Nexus-Actor", actor)
		request.Header.Set("Nexus-Request-Id", "1")

		_, err := Federation().Verify(request, knows("home-1", home.public))

		if err != nil && !errors.Is(err, ErrUnsigned) && !errors.Is(err, ErrInvalid) && !errors.Is(err, ErrUnknownKey) {
			t.Fatalf("unexpected error kind: %v", err)
		}
	})
}
