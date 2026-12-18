package book

import (
	_ "embed"
	"sync"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// bookWordingBytes is the book plugin's own built-in wording pack: the keys
// its commands speak that the core's pack does not hold, as the deal plugin
// has (capsule-cli#428).
//
//go:embed assets/wording/capsulectl-book-en.json
var bookWordingBytes []byte

var registerWording sync.Once

// RegisterWording adds the book plugin's wording pack to this process, once.
// The plugin's main calls it, not an init: the capsulectl tests link this
// package with the deal plugin, whose init registers its own pack, and the
// core refuses a second registration.
func RegisterWording() { registerWording.Do(func() { cli.RegisterWording(bookWordingBytes) }) }
