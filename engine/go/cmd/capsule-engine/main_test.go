package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const vectorDir = "../../../../vectors/engine/admission/v0"

// TestVectors runs the command over every shared admission vector and
// requires the verdict, source, tier and block SHA-256 the vectors pin, so
// the command decides what go/admission and the Rust port decide.
func TestVectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(vectorDir, "cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var set struct {
		Cases []struct {
			Case     string          `json:"case"`
			Pack     string          `json:"pack"`
			Input    json.RawMessage `json:"input"`
			Expected struct {
				Verdict     string  `json:"verdict"`
				Source      string  `json:"source"`
				Tier        *string `json:"tier"`
				BlockSHA256 string  `json:"block_sha256"`
			} `json:"expected"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &set); err != nil {
		t.Fatal(err)
	}
	if len(set.Cases) == 0 {
		t.Fatal("no admission vectors")
	}
	for _, c := range set.Cases {
		var out, errb bytes.Buffer
		code := run([]string{"admission", "evaluate", "--pack", filepath.Join(vectorDir, filepath.FromSlash(c.Pack))},
			bytes.NewReader(c.Input), &out, &errb)
		if code != 0 {
			t.Errorf("%s: exit %d: %s", c.Case, code, errb.String())
			continue
		}
		var got struct {
			Verdict     string  `json:"verdict"`
			Source      string  `json:"source"`
			Tier        *string `json:"tier"`
			BlockSHA256 string  `json:"block_sha256"`
		}
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Errorf("%s: %v", c.Case, err)
			continue
		}
		if got.Verdict != c.Expected.Verdict || got.Source != c.Expected.Source ||
			(got.Tier == nil) != (c.Expected.Tier == nil) || (got.Tier != nil && *got.Tier != *c.Expected.Tier) ||
			got.BlockSHA256 != c.Expected.BlockSHA256 {
			t.Errorf("%s: got %+v, want %+v", c.Case, got, c.Expected)
		}
	}
}

func TestUnusable(t *testing.T) {
	pack := filepath.Join(vectorDir, "admission-baseline-1.0.0", "pack-definition.json")
	for name, tc := range map[string]struct {
		args  []string
		stdin string
	}{
		"no verb":        {nil, ""},
		"no pack":        {[]string{"admission", "evaluate"}, "{}"},
		"missing pack":   {[]string{"admission", "evaluate", "--pack", "nope.json"}, "{}"},
		"half a pin":     {[]string{"admission", "evaluate", "--pack", pack, "--pack-id", "x"}, "{}"},
		"wrong pin":      {[]string{"admission", "evaluate", "--pack", pack, "--pack-id", "x", "--digest", "y"}, "{}"},
		"unknown member": {[]string{"admission", "evaluate", "--pack", pack}, `{"nwo":"2026-01-01T00:00:00Z"}`},
		"bad time":       {[]string{"admission", "evaluate", "--pack", pack}, `{"now":"yesterday"}`},
		"trailing data":  {[]string{"admission", "evaluate", "--pack", pack}, `{} {}`},
		"stray brace":    {[]string{"admission", "evaluate", "--pack", pack}, `{} }`},
		"stray bracket":  {[]string{"admission", "evaluate", "--pack", pack}, `{} ]`},
		"null input":     {[]string{"admission", "evaluate", "--pack", pack}, `null`},
		"stray argument": {[]string{"admission", "evaluate", "--pack", pack, "stray"}, `{}`},
		"unknown flag":   {[]string{"admission", "evaluate", "--bogus"}, `{}`},
		"not json":       {[]string{"admission", "evaluate", "--pack", pack}, `nope`},
		"third pack":     {[]string{"admission", "evaluate", "--pack", pack, "--pack", pack, "--pack", pack}, `{}`},
		"pin two packs":  {[]string{"admission", "evaluate", "--pack", pack, "--pack", pack, "--pack-id", "x", "--digest", "y"}, `{}`},
		"admit two":      {[]string{"admission", "evaluate", "--pack", pack, "--pack", pack, "--admit", "a.json"}, `{}`},
		"validate two":   {[]string{"admission", "validate", "--pack", pack, "--pack", pack}, ``},
	} {
		var out, errb bytes.Buffer
		if code := run(tc.args, strings.NewReader(tc.stdin), &out, &errb); code != exitUnusable {
			t.Errorf("%s: exit %d, want %d", name, code, exitUnusable)
		}
		if out.String() != inputFailure || errb.Len() == 0 || strings.Count(strings.TrimSpace(errb.String()), "\n") != 0 {
			t.Errorf("%s: stdout %q, stderr %q", name, out.String(), errb.String())
		}
	}
}

func TestPinnedAndInputFile(t *testing.T) {
	pack := filepath.Join(vectorDir, "admission-baseline-1.0.0", "pack-definition.json")
	var first struct {
		Pack struct{ ID, Digest string } `json:"pack"`
	}
	var out, errb bytes.Buffer
	if code := run([]string{"admission", "evaluate", "--pack", pack}, strings.NewReader(`{"now":"2026-01-01T00:00:00Z"}`), &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	if err := json.Unmarshal(out.Bytes(), &first); err != nil {
		t.Fatal(err)
	}
	in := filepath.Join(t.TempDir(), "in.json")
	if err := os.WriteFile(in, []byte(`{"now":"2026-01-01T00:00:00Z"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var out2 bytes.Buffer
	if code := run([]string{"admission", "evaluate", "--pack", pack, "--pack-id", first.Pack.ID, "--digest", first.Pack.Digest, "--input", in}, strings.NewReader(""), &out2, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	if !bytes.Equal(out.Bytes(), out2.Bytes()) {
		t.Errorf("pinned file run differs from stdin run")
	}
}

// TestAdmit runs the command with --admit over the shared admit vectors:
// the body it prints is the vector's, apart from the nonce it draws, which
// is fresh 64 lowercase hex on every run; admits_deal is the vector's; and
// without --admit neither member is printed.
func TestAdmit(t *testing.T) {
	read := func(name string, v any) {
		raw, err := os.ReadFile(filepath.Join(vectorDir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, v); err != nil {
			t.Fatal(err)
		}
	}
	var cases struct {
		Cases []struct {
			Case  string          `json:"case"`
			Pack  string          `json:"pack"`
			Input json.RawMessage `json:"input"`
		} `json:"cases"`
	}
	read("cases.json", &cases)
	var admits struct {
		Cases []struct {
			Case       string   `json:"case"`
			Asks       []string `json:"asks"`
			Answers    []string `json:"answers"`
			CardDigest *string  `json:"card_digest"`
			Admit      *string  `json:"admit"`
			AdmitsDeal bool     `json:"admits_deal"`
		} `json:"cases"`
	}
	read("admit.json", &admits)
	nonceRE := regexp.MustCompile(`"nonce":"([0-9a-f]{64})"`)
	nonces := map[string]bool{}
	for _, a := range admits.Cases {
		var pack string
		var input json.RawMessage
		for _, c := range cases.Cases {
			if c.Case == a.Case {
				pack, input = filepath.Join(vectorDir, filepath.FromSlash(c.Pack)), c.Input
			}
		}
		refs, err := json.Marshal(map[string]any{"asks": a.Asks, "answers": a.Answers, "card_digest": a.CardDigest})
		if err != nil {
			t.Fatal(err)
		}
		refsPath := filepath.Join(t.TempDir(), "refs.json")
		if err := os.WriteFile(refsPath, refs, 0o600); err != nil {
			t.Fatal(err)
		}
		var out, errb bytes.Buffer
		if code := run([]string{"admission", "evaluate", "--pack", pack, "--admit", refsPath}, bytes.NewReader(input), &out, &errb); code != 0 {
			t.Fatalf("%s: exit %d: %s", a.Case, code, errb.String())
		}
		var o struct {
			Admit        json.RawMessage `json:"admit"`
			AdmitsDeal   *bool           `json:"admits_deal"`
			CardReceived *bool           `json:"card_received"`
		}
		if err := json.Unmarshal(out.Bytes(), &o); err != nil {
			t.Fatal(err)
		}
		// card_received is printed only under a pack with a no_card row; a
		// null card_digest goes with it being false (evidencebook#1715).
		if a.CardDigest == nil && (o.CardReceived == nil || *o.CardReceived) {
			t.Errorf("%s: card_digest null with card_received %v", a.Case, o.CardReceived)
		}
		if o.AdmitsDeal == nil || *o.AdmitsDeal != a.AdmitsDeal {
			t.Errorf("%s: admits_deal %v, want %v", a.Case, o.AdmitsDeal, a.AdmitsDeal)
		}
		if a.Admit == nil {
			if string(o.Admit) != "null" {
				t.Errorf("%s: admit %s, want null", a.Case, o.Admit)
			}
			continue
		}
		m := nonceRE.FindSubmatch(o.Admit)
		if m == nil {
			t.Fatalf("%s: no nonce in %s", a.Case, o.Admit)
		}
		if nonces[string(m[1])] {
			t.Errorf("%s: nonce drawn twice", a.Case)
		}
		nonces[string(m[1])] = true
		want := nonceRE.ReplaceAllString(*a.Admit, `"nonce":"`+string(m[1])+`"`)
		if string(o.Admit) != want {
			t.Errorf("%s: admit\n got %s\nwant %s", a.Case, o.Admit, want)
		}
	}

	pack := filepath.Join(vectorDir, "admission-baseline-1.0.0", "pack-definition.json")
	var out, errb bytes.Buffer
	if code := run([]string{"admission", "evaluate", "--pack", pack}, strings.NewReader(`{"now":"2026-01-01T00:00:00Z"}`), &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	if strings.Contains(out.String(), `"admit"`) || strings.Contains(out.String(), `"admits_deal"`) {
		t.Errorf("without --admit: %s", out.String())
	}

	// A refs file the command cannot use is a usage error, exit 2, only the failure object on stdout.
	dir := t.TempDir()
	for name, body := range map[string]string{
		"an unknown member":      `{"asks":[],"answers":[],"card_digest":"` + strings.Repeat("c", 64) + `","nonce":"` + strings.Repeat("e", 64) + `"}`,
		"no card_digest":         `{"asks":[],"answers":[]}`,
		"an empty card_digest":   `{"asks":[],"answers":[],"card_digest":""}`,
		"a card_digest number":   `{"asks":[],"answers":[],"card_digest":0}`,
		"no asks":                `{"answers":[],"card_digest":"` + strings.Repeat("c", 64) + `"}`,
		"an ask that is not hex": `{"asks":["x"],"answers":[],"card_digest":"` + strings.Repeat("c", 64) + `"}`,
		"two JSON values":        `{"asks":[],"answers":[],"card_digest":"` + strings.Repeat("c", 64) + `"} {}`,
		"a trailing ]":           `{"asks":[],"answers":[],"card_digest":"` + strings.Repeat("c", 64) + `"}]`,
		"a trailing }":           `{"asks":[],"answers":[],"card_digest":"` + strings.Repeat("c", 64) + `"}}`,
		"not JSON":               `asks`,
	} {
		path := filepath.Join(dir, "refs.json")
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		// The same refusal for a decision with a tier and for a NO.
		for _, in := range []string{`{"now":"2026-01-01T00:00:00Z","amount":"1","currency":"USD"}`,
			`{"now":"2026-01-01T00:00:00Z","amount":"1","currency":"USD","operator":{"deny_listed":true}}`} {
			var out, errb bytes.Buffer
			code := run([]string{"admission", "evaluate", "--pack", pack, "--admit", path}, strings.NewReader(in), &out, &errb)
			if code != exitUnusable || out.String() != inputFailure {
				t.Errorf("%s, %s: exit %d, stdout %q", name, in, code, out.String())
			}
		}
	}
	// A null card_digest under a pack that records nothing about the card
	// is refused, with only the failure object on stdout; the baseline has no no_card row,
	// and its output has no card_received.
	nullRefs := filepath.Join(dir, "null.json")
	if err := os.WriteFile(nullRefs, []byte(`{"asks":[],"answers":[],"card_digest":null}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var outN, errN bytes.Buffer
	if code := run([]string{"admission", "evaluate", "--pack", pack, "--admit", nullRefs}, strings.NewReader(`{"now":"2026-01-01T00:00:00Z","amount":"1","currency":"USD"}`), &outN, &errN); code == 0 || outN.String() != inputFailure || !strings.Contains(errN.String(), "null only for a decision that records no card received") {
		t.Errorf("null card_digest under the baseline: exit %d, stdout %q, stderr %q", code, outN.String(), errN.String())
	}
	if strings.Contains(out.String(), `"card_received"`) {
		t.Errorf("the baseline prints card_received: %s", out.String())
	}
	// Under the retail pack, a decision that received a card prints
	// card_received true and takes a digest; a null is refused, with
	// nothing on stdout but the failure object (evidencebook#1715).
	var retail struct {
		Cases []struct {
			Case  string          `json:"case"`
			Input json.RawMessage `json:"input"`
		} `json:"cases"`
	}
	read(filepath.Join("admission-retail-1.0.0", "cases.json"), &retail)
	var withCard json.RawMessage
	for _, c := range retail.Cases {
		if c.Case == "free-deal-goes-at-t0" {
			withCard = c.Input
		}
	}
	if withCard == nil {
		t.Fatal("no free-deal-goes-at-t0 case")
	}
	retailPack := filepath.Join(vectorDir, "admission-retail-1.0.0", "pack-definition.json")
	digestRefs := filepath.Join(dir, "digest.json")
	if err := os.WriteFile(digestRefs, []byte(`{"asks":[],"answers":[],"card_digest":"`+strings.Repeat("c", 64)+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var outC, errC bytes.Buffer
	if code := run([]string{"admission", "evaluate", "--pack", retailPack, "--admit", digestRefs}, bytes.NewReader(withCard), &outC, &errC); code != 0 {
		t.Fatalf("a card received, a digest: exit %d: %s", code, errC.String())
	}
	var oc struct {
		CardReceived *bool          `json:"card_received"`
		Admit        map[string]any `json:"admit"`
	}
	if err := json.Unmarshal(outC.Bytes(), &oc); err != nil {
		t.Fatal(err)
	}
	if oc.CardReceived == nil || !*oc.CardReceived || oc.Admit["card_digest"] != strings.Repeat("c", 64) {
		t.Errorf("a card received, a digest: card_received %v, admit %v", oc.CardReceived, oc.Admit)
	}
	var outR, errR bytes.Buffer
	if code := run([]string{"admission", "evaluate", "--pack", retailPack, "--admit", nullRefs}, bytes.NewReader(withCard), &outR, &errR); code == 0 || outR.String() != inputFailure || !strings.Contains(errR.String(), "null only for a decision that records no card received") {
		t.Errorf("a card received, a null: exit %d, stdout %q, stderr %q", code, outR.String(), errR.String())
	}
	var out2, errb2 bytes.Buffer
	if code := run([]string{"admission", "evaluate", "--pack", pack, "--admit", filepath.Join(dir, "absent.json")}, strings.NewReader(`{}`), &out2, &errb2); code != exitUnusable {
		t.Errorf("a refs file that does not exist: exit %d", code)
	}
}

// TestComposed runs two --pack files over the shared composition vectors:
// the decision and the block digest are the vector's, and the output names
// both packs, the composed digest and the pack of the tier and of each row;
// a pair the vectors refuse is refused with one line on stderr before the
// deal is read (the deal here is not JSON).
func TestComposed(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(vectorDir, "compose.json"))
	if err != nil {
		t.Fatal(err)
	}
	var set struct {
		Cases []struct {
			Case     string
			Packs    []string
			Input    json.RawMessage
			Expected struct {
				Verdict     string  `json:"verdict"`
				Source      string  `json:"source"`
				Tier        *string `json:"tier"`
				TierPack    string  `json:"tier_pack"`
				BlockSHA256 string  `json:"block_sha256"`
			}
		}
		Refusals []struct {
			Case  string
			Packs []string
			Error string
		}
	}
	if err := json.Unmarshal(raw, &set); err != nil {
		t.Fatal(err)
	}
	args := func(packs []string) []string {
		a := []string{"admission", "evaluate"}
		for _, p := range packs {
			a = append(a, "--pack", filepath.Join(vectorDir, p))
		}
		return a
	}
	for _, c := range set.Cases {
		var out, errb bytes.Buffer
		if code := run(args(c.Packs), bytes.NewReader(c.Input), &out, &errb); code != 0 {
			t.Errorf("%s: exit %d: %s", c.Case, code, errb.String())
			continue
		}
		var got struct {
			Verdict, Source    string
			Tier               *string
			BlockSHA256        string `json:"block_sha256"`
			Packs              []struct{ ID, Digest string }
			ComposedPackDigest string `json:"composed_pack_digest"`
			TierPack           string `json:"tier_pack"`
			Rows               []struct{ Pack string }
		}
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if got.Verdict != c.Expected.Verdict || got.Source != c.Expected.Source || got.TierPack != c.Expected.TierPack ||
			(got.Tier == nil) != (c.Expected.Tier == nil) || got.BlockSHA256 != c.Expected.BlockSHA256 {
			t.Errorf("%s: got %+v, want %+v", c.Case, got, c.Expected)
		}
		if len(got.Packs) != 2 || got.ComposedPackDigest == "" || len(got.Rows) == 0 || got.Rows[0].Pack != got.Packs[0].ID {
			t.Errorf("%s: composition not named: %+v", c.Case, got)
		}
	}
	for _, r := range set.Refusals {
		var out, errb bytes.Buffer
		if code := run(args(r.Packs), strings.NewReader("nope"), &out, &errb); code != exitUnusable ||
			out.String() != inputFailure || !strings.Contains(errb.String(), r.Error) || strings.Count(strings.TrimSpace(errb.String()), "\n") != 0 {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", r.Case, code, out.String(), errb.String())
		}
	}
}

func TestVersionIsPrinted(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--version"}, strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	// A test binary is a build from the checkout.
	if out := stdout.String(); out != "capsule-engine (devel) (Go)\n" || stderr.Len() != 0 {
		t.Fatalf("stdout %q, stderr %q", out, stderr.String())
	}
}

func TestAPythonCommandNamesThePythonProgram(t *testing.T) {
	for command, args := range map[string][]string{
		"init": {"init"}, "constraints": {"constraints", "list"}, "tenant": {"tenant", "list"},
		"telemetry": {"telemetry", "status"}, "packs": {"packs", "validate", "--pack", "d"},
		"verify": {"verify", "f"}, "bundle": {"bundle"}, "referee": {"referee", "judge"},
		"guard dry-run": {"guard", "dry-run"}, "guard enforce": {"guard", "enforce"},
	} {
		var stdout, stderr bytes.Buffer
		code := run(args, strings.NewReader(""), &stdout, &stderr)
		want := "capsule-engine: `" + command + "` is not in the Go program. It is in the Python program capsule-engine-py: pip install --upgrade capsule-engine\n"
		if code != exitUnusable || stderr.String() != want || stdout.String() != inputFailure {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", command, code, stdout.String(), stderr.String())
		}
	}
}
