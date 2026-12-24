package canon

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// aliasBomb is a few hundred bytes that stand for 9^levels values.
func aliasBomb(levels int) string {
	doc := "x0: &a0 [x,x,x,x,x,x,x,x,x]\n"
	for i := 1; i < levels; i++ {
		doc += fmt.Sprintf("x%d: &a%d [%s*a%d]\n", i, i, strings.Repeat(fmt.Sprintf("*a%d,", i-1), 8), i-1)
	}
	return doc
}

func TestExpansionLimits(t *testing.T) {
	long := "s: &s " + strings.Repeat("y", 1<<20) + "\nl: [" + strings.Repeat("*s,", 20) + "*s]\n"
	for name, c := range map[string]struct {
		doc  string
		want error
	}{
		"nested aliases":       {aliasBomb(30), ErrExpansion},
		"a long text again":    {long, ErrExpansion},
		"recursive":            {"a: &a [*a]\n", ErrRecursiveAlias},
		"a few aliases":        {aliasBomb(3), nil},
		"merge keys":           {aliasBomb(5) + "m: {<<: [*a4, *a4]}\n", ErrExpansion},
		"one wide fan-out":     {"a: &a [x,x,x,x,x,x,x,x,x,x]\nl: [" + strings.Repeat("*a,", 20_000) + "*a]\n", ErrExpansion},
		"deep nesting":         {strings.Repeat("[", 5000) + strings.Repeat("]", 5000) + "\n", nil},
		"recursive among many": {"a: &a [" + strings.Repeat("*a,", 100_000) + "*a]\n", ErrRecursiveAlias},
		"fields that add up":   {aliasBomb(5) + "p: *a4\nq: *a4\n", ErrExpansion},
	} {
		var n yaml.Node
		if err := yaml.Unmarshal([]byte(c.doc), &n); err != nil {
			t.Fatal(name, err)
		}
		if err := CheckExpansion(&n); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
		if _, err := FromYAML(&n); !errors.Is(err, c.want) {
			t.Errorf("%s: FromYAML: %v, want %v", name, err, c.want)
		}
	}
}

func TestCheckFileLeavesBadYAMLToItsDecoder(t *testing.T) {
	if err := CheckFile([]byte("a: [")); err != nil {
		t.Error(err)
	}
	if err := CheckFile([]byte(aliasBomb(30))); !errors.Is(err, ErrExpansion) {
		t.Error(err)
	}
}
