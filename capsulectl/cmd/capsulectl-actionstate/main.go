// Command capsulectl-actionstate is the capsulectl actionstate plugin: the
// rules check, answered through capsule-cli's check-plugin/v0 contract, or as
// capsule-engine's `guard check` for a deal check. A profile's rules_checker
// pin runs it; the core seals each contract answer (capsule-evidence#536).
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/action-state-group/evidencebook/capsulectl/internal/actionstate"
	"github.com/action-state-group/evidencebook/capsulectl/internal/check"
)

func main() {
	// `guard check` answers as capsule-engine's command does: a failure is one
	// stderr line and exit 2, so it does not go through cli.Run; it adds the
	// failure object on stdout itself.
	if len(os.Args) > 1 && os.Args[1] == "check" || len(os.Args) > 2 && os.Args[1] == "guard" && os.Args[2] == "check" {
		run := check.Check
		args := os.Args[2:]
		if os.Args[1] == "guard" {
			run, args = check.GuardCheck, os.Args[3:]
		}
		if err := run(args, os.Stdin, os.Stdout); err != nil {
			// One failure object on stdout (R1, evidencebook#2447) beside the
			// stderr line; no reader parses stdout after a non-zero exit.
			if b, merr := json.Marshal(check.FailureObject(err)); merr == nil {
				fmt.Fprintln(os.Stdout, string(b))
			}
			fmt.Fprintln(os.Stderr, "capsulectl-actionstate:", check.OneLine(err.Error()))
			os.Exit(2)
		}
		return
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	// The error line on stderr, and an error object on stdout when the
	// command printed nothing (capsule-cli#345).
	code := cli.Run(ctx, cli.NewPluginCommand(actionstate.Metadata(), actionstate.Commands()...), "capsulectl-actionstate")
	cancel()
	os.Exit(code)
}
