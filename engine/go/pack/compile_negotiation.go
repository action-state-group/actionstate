package pack

// A `scope.kind: negotiation` pack source (actionstate#2167): a seller's own
// negotiation rules. It compiles to pack-definition.json, the source without its
// scope in canonical bytes, and what it may say is negotiation.Load's to refuse.
// The Go compiler is the only one.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/action-state-group/actionstate/engine/go/negotiation"
)

// negotiationBytes is the compiled pack: RFC 8785 JCS, no trailing newline.
func negotiationBytes(source *pyMap) ([]byte, error) {
	compiled := newMap("format", negotiation.CompiledFormat)
	for _, k := range source.keys {
		if k != "scope" {
			compiled.set(k, source.get(k))
		}
	}
	var b strings.Builder
	if err := writeDealJCS(&b, compiled); err != nil {
		return nil, err
	}
	return []byte(b.String()), nil
}

func validateNegotiation(source *pyMap) issueList {
	if source.has("format") {
		return issueList{"format is the compiler's to write"}
	}
	pinned, err := negotiationBytes(source)
	if err != nil {
		return issueList{"the pack does not compile to JCS: " + err.Error()}
	}
	if _, err := negotiation.Load(pinned); err != nil {
		return issueList{oneLine(err.Error())}
	}
	return nil
}

// writePrivate puts data at path readable by its owner alone, never readable by
// another on the way: a temporary file, which os.CreateTemp makes 0600, renamed
// over it. The rules are the seller's own.
func writePrivate(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".pack-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }() // gone once renamed
	_, err = f.Write(data)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func (c Compiled) writeNegotiation(dir, rel string) (CompileSummary, error) {
	s := c.source
	pinned, err := negotiationBytes(s)
	if err != nil {
		return CompileSummary{}, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return CompileSummary{}, err
	}
	if err := writePrivate(filepath.Join(dir, "pack-definition.json"), pinned); err != nil {
		return CompileSummary{}, err
	}
	sum := sha256.Sum256(pinned)
	return CompileSummary{newMap("valid", true, "pack_id", s.get("pack_id"), "pack_version", s.get("pack_version"), "scope", "negotiation",
		"out", rel, "files", []string{rel + "/pack-definition.json"},
		"definition_digest", hex.EncodeToString(sum[:]))}, nil
}
