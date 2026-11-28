package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/aazam476/nexus-chat/apps/push-relay/internal/clock"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/instances"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/relayconfig"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/relaydb"
)

const usage = `usage:
  nexus-chat-push-relay                                serve the relay
  nexus-chat-push-relay block key|domain VALUE REASON  block an instance key or domain
  nexus-chat-push-relay unblock key|domain VALUE       lift a block
  nexus-chat-push-relay blocks                         list blocks`

// operate runs an operator command against the relay's database.
func operate(ctx context.Context, args []string, getenv relayconfig.Getenv, output io.Writer) error {
	databaseURL, err := relayconfig.LoadDatabaseURL(getenv)
	if err != nil {
		return err
	}
	pool, err := relaydb.Open(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	// Fetching well-known documents is never needed here.
	registry := instances.NewRegistry(pool, nil, clock.System{})
	switch {
	case args[0] == "block" && len(args) >= 4:
		reason := strings.Join(args[3:], " ")
		if err := registry.AddBlock(ctx, args[1], args[2], reason); err != nil {
			return err
		}
		return write(output, "blocked %s %s\n", args[1], args[2])
	case args[0] == "unblock" && len(args) == 3:
		return unblock(ctx, registry, args[1:3], output)
	case args[0] == "blocks" && len(args) == 1:
		return listBlocks(ctx, registry, output)
	}
	return errors.New(usage)
}

// unblock lifts the block named by target: kind and value.
func unblock(ctx context.Context, registry *instances.Registry, target []string, output io.Writer) error {
	kind, value := target[0], target[1]
	removed, err := registry.RemoveBlock(ctx, kind, value)
	if err != nil {
		return err
	}
	if !removed {
		return fmt.Errorf("no block on %s %s", kind, value)
	}
	return write(output, "unblocked %s %s\n", kind, value)
}

func listBlocks(ctx context.Context, registry *instances.Registry, output io.Writer) error {
	blocks, err := registry.Blocks(ctx)
	if err != nil {
		return err
	}
	for _, block := range blocks {
		err := write(output, "%s\t%s\t%s\t%s\n", block.BlockedAt.Format(time.RFC3339), block.Kind, block.Value, block.Reason)
		if err != nil {
			return err
		}
	}
	return nil
}

func write(output io.Writer, format string, values ...any) error {
	if _, err := fmt.Fprintf(output, format, values...); err != nil {
		return fmt.Errorf("writing output: %w", err)
	}
	return nil
}
