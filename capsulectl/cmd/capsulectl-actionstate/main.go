// Command capsulectl-actionstate is the capsulectl actionstate plugin: the
// rules check, answered through capsule-cli's check-plugin/v0 contract. A
// profile's rules_checker pin runs it; the core seals each answer
// (capsule-evidence#536).
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/action-state-group/capsule-cli/cli"
	"github.com/action-state-group/evidencebook/capsulectl/internal/check"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	// The error line on stderr, and an error object on stdout when the
	// command printed nothing (capsule-cli#345).
	code := cli.Run(ctx, cli.NewPluginCommand(check.Metadata, check.Commands()...), "capsulectl-actionstate")
	cancel()
	os.Exit(code)
}
