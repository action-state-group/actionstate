// Command capsulectl-actionstate is the capsulectl actionstate plugin: the
// rules check, answered through capsule-cli's check-plugin/v0 contract, or as
// capsule-engine's `guard check` for a deal check. A profile's rules_checker
// pin runs it; the core seals each contract answer (capsule-evidence#536).
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/action-state-group/capsule-cli/cli"
	"github.com/action-state-group/evidencebook/capsulectl/internal/check"
)

func main() {
	// `guard check` answers as capsule-engine's command does: a failure is one
	// stderr line, exit 2, and nothing on stdout, so it does not go through
	// cli.Run, which prints an error object there.
	if len(os.Args) > 2 && os.Args[1] == "guard" && os.Args[2] == "check" {
		if err := check.GuardCheck(os.Args[3:], os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "capsulectl-actionstate:", strings.ReplaceAll(err.Error(), "\n", " "))
			os.Exit(2)
		}
		return
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	// The error line on stderr, and an error object on stdout when the
	// command printed nothing (capsule-cli#345).
	code := cli.Run(ctx, cli.NewPluginCommand(check.Metadata, check.Commands()...), "capsulectl-actionstate")
	cancel()
	os.Exit(code)
}
