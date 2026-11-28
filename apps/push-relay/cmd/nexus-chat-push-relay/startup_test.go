package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunExplainsBadFilesAndDatabase(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	notBase64 := filepath.Join(t.TempDir(), "token.key")
	require.NoError(t, os.WriteFile(notBase64, []byte("not base64!"), 0o600))
	notJSON := filepath.Join(t.TempDir(), "fcm.json")
	require.NoError(t, os.WriteFile(notJSON, []byte("{"), 0o600))
	notPEM := filepath.Join(t.TempDir(), "apns.p8")
	require.NoError(t, os.WriteFile(notPEM, []byte("x"), 0o600))
	tests := map[string]struct {
		changes map[string]string
		message string
	}{
		"token key missing":   {map[string]string{"TOKEN_KEY_FILE": missing}, "reading TOKEN_KEY_FILE"},
		"token key garbled":   {map[string]string{"TOKEN_KEY_FILE": notBase64}, "must hold a base64 key"},
		"APNs key missing":    {map[string]string{"APNS_KEY_FILE": missing}, "reading APNS_KEY_FILE"},
		"APNs key garbled":    {map[string]string{"APNS_KEY_FILE": notPEM}, "not a PEM file"},
		"FCM account missing": {map[string]string{"FCM_SERVICE_ACCOUNT_FILE": missing}, "reading FCM_SERVICE_ACCOUNT_FILE"},
		"FCM account garbled": {map[string]string{"FCM_SERVICE_ACCOUNT_FILE": notJSON}, "FCM service account"},
		"database down":       {map[string]string{"DATABASE_URL": "postgres://nobody@127.0.0.1:1/none?connect_timeout=2"}, "connecting to database"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			values := relayEnvironment(t, freePort(t))
			for key, value := range test.changes {
				values[key] = value
			}
			err := run(context.Background(), environment(values), io.Discard)

			assert.ErrorContains(t, err, test.message)
		})
	}
}
