package book

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

const caseHelp = `A book profile's case shelf (book/cases.db) holds one book per source case, such as a support ticket, beside the profile's own book. ` +
	"`book backfill run --case-books` places the cases and imports their rows, and `book case publish --case ID --person ID` creates a case's book with its first Capsule (a case whose source names no person is created only by backfill). A case book's first record names the case and, when the source names one, commits the person it is about (field counterparty_ref): the id stays in this holder's store, and a copy for anyone else carries only the commitment. " +
	"Every verb that acts on one book takes --case to act on a case book instead of the profile's own."

// caseCommands is `book case`: list the case books, publish into one and
// checkpoint one.
func caseCommands() *cobra.Command {
	group := &cobra.Command{Use: "case", Short: "A book profile's case books, one per source case: list them, publish into one, checkpoint one", Long: caseHelp}

	list := &cobra.Command{Use: "list", Short: "List the case books, or with --person the ones whose source names that person, from this holder's own openings (reads only)", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) (err error) {
		p, err := cli.Selected(c)
		if err != nil {
			return err
		}
		if !isBook(p) {
			return cli.InputError("book case list needs a book profile")
		}
		if err = caseBase(p); err != nil {
			return err
		}
		person, _ := c.Flags().GetString("person")
		if exists, err := hasCaseShelf(p); err != nil {
			return err
		} else if !exists {
			return cli.Output(c, map[string]any{"cases": []caseEntry{}})
		}
		// Opening the person needs the profile's artifact store, which the
		// keys of a read never sign into.
		opened, err := openBookForReading(c.Context(), caseProfile(p, passLogID(p)))
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, opened.release()) }()
		cases, err := listCases(c.Context(), opened, p.LogID, person)
		if err != nil {
			return err
		}
		return cli.Output(c, map[string]any{"cases": cases})
	}}
	list.Flags().String("person", "", "Only the cases whose source names this person (the id the source gives)")

	publish := &cobra.Command{Use: "publish", Short: "Seal a capsule-seal-request/v1 into one case book, as the core's publish does into the profile's own (signs)", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) (err error) {
		p, err := requireCase(c)
		if err != nil {
			return err
		}
		if p.ReadOnly {
			return cli.ErrReadOnlyCLL
		}
		path, _ := c.Flags().GetString("request")
		raw, err := cli.ReadInput(path)
		if err != nil {
			return err
		}
		r, err := cli.ParseRequest(raw)
		if err != nil {
			return err
		}
		private, err := cli.PrivateKey(p.Signing)
		if err != nil {
			return err
		}
		if err = cli.RequirePublisherKey(p, private); err != nil {
			return err
		}
		backfilled, _ := c.Flags().GetBool("backfilled")
		caseID, _ := c.Flags().GetString(caseFlag)
		person, _ := c.Flags().GetString("person")
		ctx := c.Context()
		var claim *importClaim // nil unless the request says it is backfilled
		if pm := r.Capsule.ProvenanceMode; pm != nil && string(pm.Mode) == "backfilled" {
			claim = &importClaim{batch: pm.ImportBatch, importedAt: pm.ImportedAt}
		}
		if c.Flags().Changed("person") {
			if field, why := casePersonRefusal(caseID, person); why != "" {
				return cli.InputError("--" + field + " " + why) // field is "person" or "case", each a flag
			}
			// Before the case shelf or a root is written: a request that
			// cannot be published leaves nothing behind, since a root is
			// fixed once written.
			plain, err := cli.Seal(r, private)
			if err != nil {
				return err
			}
			if len(cli.MissingBindings(plain)) != 0 {
				return cli.ErrPartial
			}
			// The book refuses a name given twice only when it appends.
			names := map[string]bool{}
			for _, a := range plain.Artifacts {
				if names[a.Name] {
					return cli.InputError(fmt.Sprintf("artifact %s is given more than once in the capsule-seal-request/v1 request (--request)", a.Name))
				}
				names[a.Name] = true
			}
			// A request that says it is backfilled creates no book, so
			// with no case shelf it is refused before one is made.
			if claim != nil && !backfilled {
				if exists, err := hasCaseShelf(p); err != nil {
					return err
				} else if !exists {
					return claim.refusal()
				}
			}
			// --backfilled appends only to a book a backfill placed.
			if !backfilled {
				ctx = allowCaseBookCreation(ctx, p)
			}
		}
		t, err := cli.OpenTarget(ctx, p, cli.UsePublication)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, t.Close()) }()
		// Under the case shelf's writer lock, which t holds until it
		// closes: no other publish can write this book's root meanwhile.
		rootClaim := claim
		if backfilled {
			rootClaim = nil // publishPlacer checks it, as it places the record
		}
		if err = publishRoot(ctx, t, p, caseID, person, rootClaim); err != nil {
			return err
		}
		if backfilled {
			// The record goes at the case's stated time (casebook_place.go);
			// without the flag a request's own provenance changes nothing.
			host := bookOf(t)
			if host == nil {
				return cli.InputError("--backfilled needs a case book")
			}
			host.placer = publishPlacer(r, caseID)
		}
		result, err := t.Publish(c.Context(), r, private)
		if result.CapsuleID != "" {
			if outErr := cli.Output(c, result); outErr != nil {
				return outErr
			}
		}
		return err
	}}
	publish.Flags().String("request", "", "capsule-seal-request/v1 JSON file")
	publish.Flags().String("person", "", "The source's own id for the person the case is about, never inferred or made up: creates the case book when the profile has none for --case (its first record commits the id, as backfill does); on an existing case book it must be the person that book commits")
	publish.Flags().Bool("backfilled", false, "Commit the record at the case's stated time, as backfill run --case-books placed the case: only for a request whose provenance_mode is backfilled, self_attested, and names an import batch this case book holds (the time is the case's, never the request's)")

	checkpoint := &cobra.Command{Use: "checkpoint", Short: "Cut a checkpoint of one case book, and with --publish deliver it to the profile's witness (signs; the core's `cll checkpoint` verbs serve the profile's own book)", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) (err error) {
		p, err := requireCase(c)
		if err != nil {
			return err
		}
		service, err := cli.ServiceID(p)
		if err != nil {
			return err
		}
		deliver, _ := c.Flags().GetBool("publish")
		if deliver && service == "" {
			return cli.InputError("the profile names no witness: set checkpoint.endpoint and checkpoint.public_key")
		}
		t, err := cli.OpenTarget(c.Context(), p, cli.UseCLL)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, t.Close()) }()
		result, err := t.Owned.Checkpoint(c.Context(), service)
		if err != nil || !deliver {
			return errors.Join(err, cli.Output(c, result))
		}
		size, _ := result["checkpoint"].(uint64)
		state, err := cli.DeliverWitness(c.Context(), p, caseWitnessStore(p), service, size)
		if err != nil {
			return err
		}
		result["witness"] = witnessEntry(p, state)
		return cli.Output(c, result)
	}}
	checkpoint.Flags().Bool("publish", false, "Also deliver the checkpoint to the profile's witness and print its receipt")
	for _, cmd := range []*cobra.Command{publish, checkpoint} {
		addCaseFlag(cmd)
	}
	group.AddCommand(list, publish, checkpoint, caseSetCommand())
	return group
}

// importClaim is the import a request that says it is backfilled names.
type importClaim struct{ batch, importedAt string }

// refusal refuses a claim no import record of the case book backs: the
// request would count as imported in a case set (report.CheckCaseSet) though
// nothing was imported under the batch it names.
func (c importClaim) refusal() error {
	return cli.InputError(fmt.Sprintf("the request says provenance_mode backfilled with import_batch %q imported at %q, but this case book holds no import record of that batch and time that imported rows (`book backfill run --case-books` imports rows)", c.batch, c.importedAt))
}

// holdsImport reports whether one of imports is the record of batch at
// importedAt and imported rows. It ties a claim to a batch, not to a row of
// it.
func holdsImport(imports []backfillImport, batch, importedAt string) bool {
	return slices.ContainsFunc(imports, func(im backfillImport) bool {
		return im.ImportBatch == batch && im.ImportedAt == importedAt && len(im.TierA)+len(im.Retained) > 0
	})
}

// publishRoot writes the root of a case book publish creates, and checks
// --person against an existing one. person is "" without the flag; claim,
// when set, must name an import record of the book that imported rows
// (evidencebook#1517).
func publishRoot(ctx context.Context, t *cli.Target, p cli.Profile, caseID, person string, claim *importClaim) error {
	host := bookOf(t)
	if host == nil {
		return cli.InputError("--case needs a case book")
	}
	book := host.opened.book
	declared := backfillSourceRecord{Case: caseID, Person: person}
	if book.Size() == 0 && person == "" {
		return noCaseBookError(p)
	}
	if claim != nil {
		imports, err := backfillImports(ctx, book)
		if err != nil {
			return err
		}
		if !holdsImport(imports, claim.batch, claim.importedAt) {
			return claim.refusal()
		}
	}
	switch {
	case book.Size() == 0:
		return placeCase(ctx, book, caseID, declared, time.Time{})
	case person != "":
		return checkCaseRoot(ctx, book, caseID, declared)
	}
	return nil
}

// requireCase is selectedProfile on a verb that only acts on a case book.
func requireCase(c *cobra.Command) (cli.Profile, error) {
	if v, _ := c.Flags().GetString(caseFlag); v == "" {
		return cli.Profile{}, cli.InputError("--case is required: the case whose book this acts on (`book case list` lists them)")
	}
	return selectedProfile(c)
}

// caseFlagExcluded are the verbs that take no --case: those over the
// profile's whole store or another party's book, those that read no profile
// at all, record (its rows are the profile's own book's, which a plan reads), and backfill run, which places cases itself (--case-books), and record-key (the key is the store's, one for every book). Each
// is a command path under `book`.
var caseFlagExcluded = []string{"window", "migrate", "doctor", "remote", "bundle-diff", "case", "report coverage", "report fetch", "report check-wording", "report cards", "result open", "card check", "backfill run", "record", "record-key"}

// addCaseFlags gives every one-book verb under roots --case.
func addCaseFlags(roots []*cobra.Command) {
	var walk func(*cobra.Command, string)
	walk = func(c *cobra.Command, path string) {
		if slices.Contains(caseFlagExcluded, path) {
			return
		}
		for _, sub := range c.Commands() {
			walk(sub, path+" "+sub.Name())
		}
		if !c.HasSubCommands() && c.RunE != nil {
			addCaseFlag(c)
		}
	}
	for _, root := range roots {
		walk(root, root.Name())
	}
}

// caseBundleFlags gives the core's bundle and disclose --case, as the deal
// plugin gives them --deal (cli.ExtendBundle).
func caseBundleFlags(f *pflag.FlagSet, use string) {
	if use != "permalink" && f.Lookup(caseFlag) == nil {
		f.String(caseFlag, "", "Build the bundle from this case's book on the profile's case shelf (book case list lists them) instead of the profile's own book")
	}
}

// caseBundleExtension runs bundle and disclose with --case: the same bundle
// the core asks the profile's own book for, asked of the case's book.
func caseBundleExtension(c *cobra.Command, use string) (bool, error) {
	f := c.Flags().Lookup(caseFlag)
	if f == nil || f.Value.String() == "" {
		return false, nil
	}
	if html, _ := c.Flags().GetString("html"); html != "" {
		return true, cli.InputError("--html with --case: a book profile's bundle is not written as a page here; build the report page with `book report build --case`")
	}
	if c.Flags().Changed("log-id") {
		return true, cli.InputError("--case names the case book; --log-id does not apply")
	}
	p, err := selectedProfile(c)
	if err != nil {
		return true, err
	}
	root, _ := c.Flags().GetString("root")
	if root == "" {
		return true, cli.InputError("--root is required: the Capsule ID (64 hex) the bundle is built around")
	}
	depth, _ := c.Flags().GetInt("closure-depth")
	// The core passes --payloads as it finds it: "" on bundle, which has none.
	payloads, _ := c.Flags().GetString("payloads")
	req := cli.LogBundleRequest{Root: root, ClosureDepth: depth, Payloads: payloads, Disclose: use == "disclose"}
	if use == "disclose" {
		names, _ := c.Flags().GetStringSlice("suppress")
		req.Suppress = map[string]bool{}
		for _, name := range names {
			if name != "agent_input" && name != "agent_output" {
				return true, cli.InputError("--suppress must name agent_input or agent_output")
			}
			req.Suppress[name] = true
		}
		req.AttachOriginals, _ = c.Flags().GetBool("attach-input-originals")
		// The core has checked the ids and that --payloads is selected.
		if ids, _ := c.Flags().GetStringArray("withhold-payload"); len(ids) > 0 {
			req.Withhold = make(map[string]bool, len(ids))
			for _, id := range ids {
				req.Withhold[id] = true
			}
		}
	}
	if value, _ := c.Flags().GetString("producer-key"); value != "" {
		keys, err := cli.ParseKeys([]string{value})
		if err != nil {
			return true, cli.InputError("--producer-key must be a 32-byte Ed25519 public key in hex")
		}
		req.ProducerKey = keys[0]
	} else if key, err := cli.PrivateKey(p.Signing); err == nil {
		req.ProducerKey = key.Public().(ed25519.PublicKey)
	} else {
		return true, err
	}
	t, err := cli.OpenTarget(c.Context(), p, cli.UsePublication)
	if err != nil {
		return true, err
	}
	bundle, err := t.Owned.Bundle(c.Context(), req)
	if err = errors.Join(err, t.Close()); err != nil {
		return true, err
	}
	if out, _ := c.Flags().GetString("out"); out != "" {
		err = cli.AtomicFile(out, bundle, false)
	} else {
		_, err = c.OutOrStdout().Write(append(bundle, '\n'))
	}
	if err == nil {
		sayOlderReaders(c, bundle)
	}
	return true, err
}
