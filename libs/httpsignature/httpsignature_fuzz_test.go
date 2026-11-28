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
