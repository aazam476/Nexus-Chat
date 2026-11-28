package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aazam476/nexus-chat/apps/push-relay/internal/relaydbtest"
)

func environment(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

// relayEnvironment is a complete configuration on port: a fresh database,
// a token key, and credentials for both platforms (never called: no push is
// sent in these tests).
func relayEnvironment(t *testing.T, port int) map[string]string {
	t.Helper()
	directory := t.TempDir()
	tokenKey := filepath.Join(directory, "token.key")
	require.NoError(t, os.WriteFile(tokenKey, []byte(base64.StdEncoding.EncodeToString(make([]byte, 32))+"\n"), 0o600))
	apnsKey := filepath.Join(directory, "apns.p8")
	require.NoError(t, os.WriteFile(apnsKey, ecdsaPEM(t), 0o600))
	account := filepath.Join(directory, "fcm.json")
	require.NoError(t, os.WriteFile(account, serviceAccount(t), 0o600))
	return map[string]string{
		"PORT":                     strconv.Itoa(port),
		"DATABASE_URL":             relaydbtest.NewDatabaseURL(t),
		"TOKEN_KEY_FILE":           tokenKey,
		"APP_IDS":                  "apns:chat.nexus.app,fcm:chat.nexus.app",
		"APNS_KEY_FILE":            apnsKey,
		"APNS_KEY_ID":              "KEY123",
		"APNS_TEAM_ID":             "TEAM123",
		"APNS_ENVIRONMENT":         "sandbox",
		"FCM_SERVICE_ACCOUNT_FILE": account,
	}
}

func ecdsaPEM(t *testing.T) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	encoded, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: encoded})
}

func serviceAccount(t *testing.T) []byte {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	encoded, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	account, err := json.Marshal(map[string]string{
		"project_id": "nexus-chat", "client_email": "relay@nexus-chat.iam.gserviceaccount.com",
		"private_key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: encoded})),
		"token_uri":   "https://oauth2.googleapis.com/token",
	})
	require.NoError(t, err)
	return account
}

func freePort(t *testing.T) int {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := listener.Addr().(*net.TCPAddr).Port
	require.NoError(t, listener.Close())
	return port
}

func TestRunServesHealthzAndStops(t *testing.T) {
	port := freePort(t)
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	values := relayEnvironment(t, port)
	go func() { result <- run(ctx, environment(values), io.Discard) }()

	waitForHealthz(t, fmt.Sprintf("http://127.0.0.1:%d/healthz", port))
	cancel()

	select {
	case err := <-result:
		require.NoError(t, err)
	case <-time.After(shutdownTimeout + time.Second):
		t.Fatal("relay did not stop")
	}
}

func TestRunRejectsInvalidConfiguration(t *testing.T) {
	err := run(context.Background(), environment(map[string]string{"PORT": "x"}), io.Discard)

	assert.ErrorContains(t, err, "PORT")
}

func TestRunFailsWhenPortIsTaken(t *testing.T) {
	occupied, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = occupied.Close() }()
	port := occupied.Addr().(*net.TCPAddr).Port

	err = run(context.Background(), environment(relayEnvironment(t, port)), io.Discard)

	assert.ErrorContains(t, err, "listening on port")
}

func TestServeReturnsListenerErrors(t *testing.T) {
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	require.NoError(t, listener.Close())

	err = serve(context.Background(), &http.Server{ReadHeaderTimeout: time.Second}, listener)

	assert.ErrorContains(t, err, "serving HTTP")
}

func waitForHealthz(t *testing.T, url string) {
	t.Helper()
	client := http.Client{Timeout: time.Second}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
		require.NoError(t, err)
		response, err := client.Do(request)
		if err == nil {
			_ = response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("%s never became healthy", url)
}

func TestRunMainReturnsExitCodeOneAndExplains(t *testing.T) {
	var errorOutput bytes.Buffer

	code := runMain(nil, environment(map[string]string{"PORT": "x"}), io.Discard, &errorOutput)

	assert.Equal(t, 1, code)
	assert.Contains(t, errorOutput.String(), "nexus-chat-push-relay: invalid configuration")
}

func TestRunMainStopsOnSignal(t *testing.T) {
	port := freePort(t)
	result := make(chan int, 1)
	values := relayEnvironment(t, port)
	go func() {
		result <- runMain([]string{"serve"}, environment(values), io.Discard, io.Discard)
	}()
	waitForHealthz(t, fmt.Sprintf("http://127.0.0.1:%d/healthz", port))

	// signal.NotifyContext intercepts the signal, so the test process is
	// not terminated; runMain sees its context cancelled instead.
	require.NoError(t, syscall.Kill(os.Getpid(), syscall.SIGTERM))

	select {
	case code := <-result:
		assert.Equal(t, 0, code)
	case <-time.After(shutdownTimeout + time.Second):
		t.Fatal("relay did not stop on SIGTERM")
	}
}
