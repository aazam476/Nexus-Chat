package relayhttp

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strings"

	"github.com/aazam476/nexus-chat/apps/push-relay/internal/instances"
	"github.com/aazam476/nexus-chat/libs/httpsignature"
)

// requestFacts is what middleware learns about a request before the
// handler runs.
type requestFacts struct {
	clientIP string
	// bearer is the handle secret from "Authorization: Bearer", if any.
	bearer string
	// signer is the instance that signed the request, if it was signed.
	signer *instances.Instance
}

type factsKey struct{}

func factsOf(ctx context.Context) requestFacts {
	facts, _ := ctx.Value(factsKey{}).(requestFacts)
	return facts
}

func withFacts(request *http.Request, change func(*requestFacts)) *http.Request {
	facts := factsOf(request.Context())
	change(&facts)
	return request.WithContext(context.WithValue(request.Context(), factsKey{}, facts))
}

// withClientIP records the client address and any bearer secret.
func withClientIP(header string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		next.ServeHTTP(writer, withFacts(request, func(facts *requestFacts) {
			facts.clientIP = clientIP(request, header)
			facts.bearer, _ = strings.CutPrefix(request.Header.Get("Authorization"), "Bearer ")
		}))
	})
}

// clientIP is the address the load balancer reports, or the connection's.
// With X-Forwarded-For the last entry is the one the load balancer added;
// earlier ones come from the client and could be anything.
func clientIP(request *http.Request, header string) string {
	if header != "" {
		values := strings.Split(request.Header.Get(header), ",")
		if address, err := netip.ParseAddr(strings.TrimSpace(values[len(values)-1])); err == nil {
			return address.Unmap().String()
		}
	}
	host, _, err := net.SplitHostPort(request.RemoteAddr)
	if err != nil {
		return request.RemoteAddr
	}
	return host
}

// verifySignatures checks the signature of any signed request and records
// the signing instance. A request that carries a signature which does not
// verify is refused here, whatever the route.
func verifySignatures(registry Registry, problems problemWriter, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Signature") == "" && request.Header.Get("Signature-Input") == "" {
			next.ServeHTTP(writer, request)
			return
		}
		var signer instances.Instance
		// httpsignature's lookup has no context parameter; the request's
		// context is used inside it.
		lookup := func(keyID string) (ed25519.PublicKey, error) { //nolint:contextcheck // see above
			key, err := base64.RawURLEncoding.DecodeString(keyID)
			if err != nil {
				return nil, httpsignature.ErrUnknownKey
			}
			signer, err = registry.ByKey(request.Context(), key)
			if errors.Is(err, instances.ErrInstanceUnknown) {
				return nil, httpsignature.ErrUnknownKey
			}
			return signer.PublicKey, err
		}
		if _, err := httpsignature.Verify(request, lookup); err != nil {
			problems.signature(writer, request, err)
			return
		}
		next.ServeHTTP(writer, withFacts(request, func(facts *requestFacts) { facts.signer = &signer }))
	})
}
