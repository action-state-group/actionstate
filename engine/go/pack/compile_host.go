package pack

// Host answers the two questions the compiler otherwise asks a capsulectl
// binary ($CAPSULECTL, else PATH). A program that already holds the report
// package answers them in process; a nil member is asked of the binary.
type Host struct {
	// Cards is the renderer cards a report may name.
	Cards func() ([]string, error)
	// CheckWording is nil when the report views accept the wording pack, whose
	// SHA-256 is digest, and the refusal otherwise.
	CheckWording func(pack []byte, digest string) error
}

func (h Host) cards() ([]string, error) {
	if h.Cards != nil {
		return h.Cards()
	}
	return reportCards()
}

func (h Host) checkWording(pack []byte) error {
	if h.CheckWording != nil {
		return h.CheckWording(pack, digestHex(pack))
	}
	return checkWording(pack)
}
