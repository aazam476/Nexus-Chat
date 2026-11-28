package main

import (
	"bytes"
	"errors"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aazam476/nexus-chat/apps/push-relay/internal/relaydb"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/relaydbtest"
)

func migratedEnvironment(t *testing.T) func(string) string {
	t.Helper()
	url := relaydbtest.NewDatabaseURL(t)
	pool, err := relaydb.Open(t.Context(), url)
	require.NoError(t, err)
	defer pool.Close()
	require.NoError(t, relaydb.Migrate(t.Context(), pool, discardLogger()))
	return environment(map[string]string{"DATABASE_URL": url})
}

func command(getenv func(string) string, args ...string) (int, string, string) {
	var output, errorOutput bytes.Buffer
	code := runMain(args, getenv, &output, &errorOutput)
	return code, output.String(), errorOutput.String()
}

func TestOperatorBlocksAndUnblocks(t *testing.T) {
	getenv := migratedEnvironment(t)

	code, output, _ := command(getenv, "block", "domain", "spam.example", "Sent", "unwanted", "pushes")
	require.Equal(t, 0, code)
	assert.Equal(t, "blocked domain spam.example\n", output)
	_, output, _ = command(getenv, "blocks")
	assert.Contains(t, output, "\tdomain\tspam.example\tSent unwanted pushes\n")

	code, output, _ = command(getenv, "unblock", "domain", "spam.example")
	require.Equal(t, 0, code)
	assert.Equal(t, "unblocked domain spam.example\n", output)
	_, output, _ = command(getenv, "blocks")
	assert.Empty(t, output)

	code, _, errorOutput := command(getenv, "unblock", "domain", "spam.example")
	assert.Equal(t, 1, code)
	assert.Contains(t, errorOutput, "no block on domain spam.example")
}

func TestOperatorCommandsExplainMistakes(t *testing.T) {
	getenv := migratedEnvironment(t)

	code, _, errorOutput := command(getenv, "block", "planet", "x", "reason")
	assert.Equal(t, 1, code)
	assert.Contains(t, errorOutput, "a block applies to a key or a domain")

	_, _, errorOutput = command(getenv, "block", "key")
	assert.Contains(t, errorOutput, "usage:")

	_, _, errorOutput = command(environment(nil), "blocks")
	assert.Contains(t, errorOutput, "DATABASE_URL is required")

	_, _, errorOutput = command(environment(map[string]string{"DATABASE_URL": "postgres://x@127.0.0.1:1/x?connect_timeout=2"}), "blocks")
	assert.Contains(t, errorOutput, "connecting to database")
}

func TestOperatorReportsDatabaseAndOutputErrors(t *testing.T) {
	unmigrated := environment(map[string]string{"DATABASE_URL": relaydbtest.NewDatabaseURL(t)})
	for _, args := range [][]string{{"blocks"}, {"block", "key", "k", "r"}, {"unblock", "key", "k"}} {
		code, _, errorOutput := command(unmigrated, args...)
		assert.Equal(t, 1, code, args)
		assert.Contains(t, errorOutput, "relation \"blocks\" does not exist", args)
	}

	getenv := migratedEnvironment(t)
	require.Equal(t, 0, runMain([]string{"block", "key", "k", "r"}, getenv, io.Discard, io.Discard))
	assert.Equal(t, 1, runMain([]string{"blocks"}, getenv, failingWriter{}, io.Discard))
	assert.Equal(t, 1, runMain([]string{"unblock", "key", "k"}, getenv, failingWriter{}, io.Discard))
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }
