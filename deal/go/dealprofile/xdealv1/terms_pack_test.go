package xdealv1

import (
	"encoding/json"
	"strings"
	"testing"
)

const tpDigest = "50841e3cd2c23140a2a626007ed4bbc98657721e5a0888e6da4f95b109d15e7d"

func tpRow(id, owed string) Row { return Row{ID: id, Owed: json.RawMessage(owed)} }

func tpOwed(id, ver, dig string) string {
	return `{"terms_pack_id":"` + id + `","terms_pack_version":"` + ver + `","terms_pack_digest":"` + dig + `"}`
}

func TestTermsPackOf(t *testing.T) {
	money := tpRow("paid", `{"amount_minor":6000,"currency":"USD"}`)
	good := tpRow("delivered", tpOwed("ard-demo", "1.0.0", tpDigest))
	tp, err := TermsPackOf([]Row{money, good, tpRow("again", tpOwed("ard-demo", "1.0.0", tpDigest))})
	if err != nil || tp == nil || *tp != (TermsPack{"ard-demo", "1.0.0", tpDigest}) {
		t.Fatalf("got %+v, %v", tp, err)
	}
	if tp, err := TermsPackOf([]Row{money, tpRow("n", `"text"`)}); tp != nil || err != nil {
		t.Fatalf("an offer that names no pack: got %+v, %v", tp, err)
	}
	for name, rows := range map[string][]Row{
		"partial":     {tpRow("d", `{"terms_pack_id":"ard-demo"}`)},
		"bad digest":  {tpRow("d", tpOwed("ard-demo", "1.0.0", "ABC"))},
		"bad version": {tpRow("d", tpOwed("ard-demo", "1", tpDigest))},
		"spaced id":   {tpRow("d", tpOwed("ard demo", "1.0.0", tpDigest))},
		"at in id":    {tpRow("d", tpOwed("ard@demo", "1.0.0", tpDigest))},
		"two packs":   {good, tpRow("e", tpOwed("other", "1.0.0", tpDigest))},
		"non-string":  {tpRow("d", `{"terms_pack_id":1,"terms_pack_version":"1.0.0","terms_pack_digest":"`+tpDigest+`"}`)},
	} {
		if tp, err := TermsPackOf(rows); err == nil {
			t.Errorf("%s: want an error, got %+v", name, tp)
		}
	}
}

func TestTermsPackCheckCompiled(t *testing.T) {
	tp := &TermsPack{"ard-demo", "1.0.0", tpDigest}
	file := func(ref, scope, dig string) []byte {
		return []byte(`{"contract_ref":"` + ref + `","scope":"` + scope + `","definition_digest":"` + dig + `"}`)
	}
	if err := tp.CheckCompiled(file("ard-demo@1.0.0", "deal", tpDigest)); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		tp   *TermsPack
		file []byte
		want string
	}{
		"digest":   {tp, file("ard-demo@1.0.0", "deal", strings.Repeat("a", 64)), "definition digest"},
		"version":  {tp, file("ard-demo@1.0.1", "deal", tpDigest), "not the ard-demo@1.0.0"},
		"id":       {tp, file("x@1.0.0", "deal", tpDigest), "not the ard-demo@1.0.0"},
		"scope":    {tp, file("ard-demo@1.0.0", "admission", tpDigest), "not a deal pack"},
		"not json": {tp, []byte("nope"), "not compiled.json"},
		"trailing": {tp, append(file("ard-demo@1.0.0", "deal", tpDigest), []byte(` {"x":1}`)...), "not compiled.json"},
		"stray ]":  {tp, append(file("ard-demo@1.0.0", "deal", tpDigest), ']'), "not compiled.json"},
		"stray }":  {tp, append(file("ard-demo@1.0.0", "deal", tpDigest), '}'), "not compiled.json"},
		"no pack":  {nil, file("ard-demo@1.0.0", "deal", tpDigest), "names no deal terms pack"},
	} {
		if err := c.tp.CheckCompiled(c.file); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", name, err, c.want)
		}
	}
}
