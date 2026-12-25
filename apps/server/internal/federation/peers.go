package federation

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aazam476/nexus-chat/apps/server/internal/platform/clock"
)

// Discovery cache lifetimes (protocol §3): what Cache-Control allows, at
// most a day, and an hour when it says nothing.
const (
	maximumCache = 24 * time.Hour
	defaultCache = time.Hour
	// refetchEvery bounds forced re-fetches for unknown keys, so a peer
	// sending made-up keyids cannot make this instance fetch on every request.
	refetchEvery = time.Minute
	// maximumDiscovery is the largest discovery document read.
	maximumDiscovery = 64 << 10
)

// ErrUnreachable means the peer's discovery document could not be fetched or read.
var ErrUnreachable = errors.New("federation: the instance could not be reached")

// Peer is another instance, as its discovery document describes it.
type Peer struct {
	Domain     string
	APIBase    string
	ClientBase string
	LiveKitURL string
	// Keys are the federation keys by keyid.
	Keys map[string]ed25519.PublicKey
}

// document is the part of a discovery document federation reads.
type document struct {
	Protocol   string   `json:"protocol"`
	Versions   []string `json:"versions"`
	APIBase    string   `json:"api_base"`
	ClientBase string   `json:"client_base"`
	Keys       []struct {
		KeyID     string `json:"keyid"`
		Alg       string `json:"alg"`
		PublicKey string `json:"public_key"`
	} `json:"keys"`
	Voice struct {
		LiveKitURL string `json:"livekit_url"`
	} `json:"voice"`
}

type cached struct {
	peer    Peer
	expires time.Time
	fetched time.Time
}

// Directory finds peers through their discovery documents and caches them.
type Directory struct {
	client *http.Client
	clock  clock.Clock
	// discoveryURL is where a domain's document is; https only, except in tests.
	discoveryURL func(domain string) string
	mutex        sync.Mutex
	peers        map[string]cached
}

// NewDirectory returns a directory that fetches over client.
func NewDirectory(client *http.Client, now clock.Clock) *Directory {
	return &Directory{
		client: client, clock: now, peers: map[string]cached{},
		discoveryURL: func(domain string) string { return "https://" + domain + "/.well-known/nexus-chat" },
	}
}

// Lookup returns the peer for domain, from the cache while it is fresh.
func (directory *Directory) Lookup(ctx context.Context, domain string) (Peer, error) {
	directory.mutex.Lock()
	entry, found := directory.peers[domain]
	directory.mutex.Unlock()
	if found && directory.clock.Now().Before(entry.expires) {
		return entry.peer, nil
	}
	return directory.fetch(ctx, domain)
}

// Refresh fetches domain's document again unless it was fetched in the last
// minute, as when a request names a key the cached document lacks.
func (directory *Directory) Refresh(ctx context.Context, domain string) (Peer, error) {
	directory.mutex.Lock()
	entry, found := directory.peers[domain]
	directory.mutex.Unlock()
	if found && directory.clock.Now().Sub(entry.fetched) < refetchEvery {
		return entry.peer, nil
	}
	return directory.fetch(ctx, domain)
}

func (directory *Directory) fetch(ctx context.Context, domain string) (Peer, error) {
	ctx, cancel := context.WithTimeout(ctx, exchangeTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, directory.discoveryURL(domain), nil)
	if err != nil {
		return Peer{}, fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	response, err := exchange(directory.client, request)
	if err != nil {
		return Peer{}, err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return Peer{}, fmt.Errorf("%w: discovery answered %d", ErrUnreachable, response.StatusCode)
	}
	var parsed document
	if err := json.NewDecoder(io.LimitReader(response.Body, maximumDiscovery)).Decode(&parsed); err != nil {
		return Peer{}, fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	peer, err := peerFrom(domain, parsed)
	if err != nil {
		return Peer{}, err
	}
	now := directory.clock.Now()
	directory.mutex.Lock()
	directory.peers[domain] = cached{peer: peer, fetched: now, expires: now.Add(lifetime(response.Header.Get("Cache-Control")))}
	directory.mutex.Unlock()
	return peer, nil
}

// peerFrom checks a discovery document and keeps what federation needs.
func peerFrom(domain string, parsed document) (Peer, error) {
	if parsed.Protocol != "nexus-chat-federation" || !contains(parsed.Versions, "1") || !httpsBase(parsed.APIBase) {
		return Peer{}, fmt.Errorf("%w: %s does not federate with protocol version 1 over HTTPS", ErrUnreachable, domain)
	}
	peer := Peer{
		Domain: domain, APIBase: strings.TrimSuffix(parsed.APIBase, "/"), ClientBase: parsed.ClientBase,
		LiveKitURL: parsed.Voice.LiveKitURL, Keys: map[string]ed25519.PublicKey{},
	}
	for _, key := range parsed.Keys {
		decoded, err := base64.RawURLEncoding.DecodeString(key.PublicKey)
		if key.Alg == "ed25519" && err == nil && len(decoded) == ed25519.PublicKeySize {
			peer.Keys[key.KeyID] = decoded
		}
	}
	return peer, nil
}

// httpsBase reports whether base is an HTTPS URL with a host and nothing
// after its path.
func httpsBase(base string) bool {
	parsed, err := url.Parse(base)
	return err == nil && parsed.Scheme == "https" && parsed.Host != "" && parsed.User == nil &&
		parsed.RawQuery == "" && parsed.Fragment == "" && !parsed.ForceQuery
}

// lifetime is how long a response may be cached, from its Cache-Control.
func lifetime(cacheControl string) time.Duration {
	for directive := range strings.SplitSeq(cacheControl, ",") {
		name, value, found := strings.Cut(strings.TrimSpace(directive), "=")
		if !found || !strings.EqualFold(name, "max-age") {
			continue
		}
		seconds, err := strconv.Atoi(value)
		if err != nil || seconds < 0 {
			return defaultCache
		}
		// Compared before multiplying, which a huge max-age would overflow.
		if seconds >= int(maximumCache/time.Second) {
			return maximumCache
		}
		return time.Duration(seconds) * time.Second
	}
	return defaultCache
}

func contains(list []string, wanted string) bool {
	for _, item := range list {
		if item == wanted {
			return true
		}
	}
	return false
}
