package main

import (
	"errors"
	"flag"
	"io"
	"os"

	"github.com/action-state-group/actionstate/engine/go/pack"
)

// errRefused is a pack source that was refused: stdout holds one failure object
// with the issues, and the exit is 1, as compiler/pack_compile.py's.
var errRefused = errors.New("pack source refused")

// packCommand is `pack validate SOURCE` and `pack compile SOURCE --out DIR`.
// The repository root, which --out must be inside, is the current directory.
func packCommand(verb string, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("pack "+verb, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var out *string
	if verb == "compile" {
		out = fs.String("out", "", "the directory to write the compiled files into")
	}
	// The source may come before --out, as the Python compiler takes it.
	var sources []string
	for {
		if err := fs.Parse(args); err != nil {
			return err
		}
		if fs.NArg() == 0 {
			break
		}
		sources = append(sources, fs.Arg(0))
		args = fs.Args()[1:]
	}
	if len(sources) != 1 || (out != nil && *out == "") {
		return errUsage
	}
	text, err := os.ReadFile(sources[0])
	if err != nil {
		return err
	}
	compiled, issues, err := pack.ValidateSource(text)
	if err != nil {
		return err
	}
	refuse := func(issues []string) error {
		out, err := refusalJSON(issues)
		if err != nil {
			return failed(err)
		}
		if _, err := stdout.Write(out); err != nil {
			return failed(err)
		}
		return errRefused
	}
	if len(issues) > 0 {
		return refuse(issues)
	}
	if verb == "validate" {
		_, err := stdout.Write(pack.ValidationJSON(nil))
		return failed(err)
	}
	dir, rel, err := pack.ResolveOutDir(".", *out)
	if err != nil {
		return refuse([]string{err.Error()})
	}
	summary, err := compiled.Write(dir, rel)
	var refusal pack.Refusal
	if errors.As(err, &refusal) {
		return refuse([]string{refusal.Error()})
	}
	if err != nil {
		return failed(err)
	}
	_, err = stdout.Write(summary.JSON())
	return failed(err)
}
