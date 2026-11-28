package main

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func discardLogger() *slog.Logger { return slog.New(slog.DiscardHandler) }

type countingPruner struct {
	calls  chan struct{}
	result int64
	err    error
}

func (pruner *countingPruner) Prune(context.Context) (int64, error) {
	pruner.calls <- struct{}{}
	return pruner.result, pruner.err
}

func TestPruneRunsAtStartAndStopsWithContext(t *testing.T) {
	for _, pruner := range []*countingPruner{
		{calls: make(chan struct{}, 1), result: 3},
		{calls: make(chan struct{}, 1), err: errors.New("database down")},
	} {
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { prune(ctx, pruner, discardLogger()); close(done) }()

		select {
		case <-pruner.calls:
		case <-time.After(5 * time.Second):
			t.Fatal("prune did not run at start")
		}
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("prune did not stop")
		}
		assert.Empty(t, pruner.calls)
	}
}
