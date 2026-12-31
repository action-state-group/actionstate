package deal

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// Checking a merchant's email asks a lookup service about its sender's domain,
// so the service learns the domain. The person is asked first, once, and their
// answer is kept here, in the profile's own store, for every seller's store
// too (actionstate#4569). It is local: no record, report or copy holds it.
// Without an answer nothing is looked up.

// emailLookupTable holds at most one row. services are the hosts of the
// DNS-over-HTTPS services the question named, comma separated, or noServices.
const emailLookupTable = `CREATE TABLE IF NOT EXISTS deal_email_lookup (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	allowed INTEGER NOT NULL,
	said TEXT NOT NULL,
	answered_at TEXT NOT NULL,
	services TEXT NOT NULL
)`

// noServices is --services where the device's own lookup service is the only
// one in use.
const noServices = "none"

const (
	reasonLookupRefused  = "lookup_refused"   // the person said no
	reasonLookupNotAsked = "lookup_not_asked" // no answer that covers the services in use
)

// emailLookup is the person's answer as it applies to the services in use now.
type emailLookup struct {
	answered, allowed bool
	said, at          string
	asked             []string // the services the question named
	inUse             []string
	usual             bool // inUse are the built-in ones
	// unusable is why the services in use can't be put to the person.
	unusable error
}

// covered is whether the question the person answered named every service in use.
func (l emailLookup) covered() bool {
	return l.answered && l.unusable == nil && !slices.ContainsFunc(l.inUse, func(h string) bool { return !slices.Contains(l.asked, h) })
}

func (l emailLookup) yes() bool { return l.allowed && l.covered() }

// refused is a no: it holds whatever services are in use.
func (l emailLookup) refused() bool { return l.answered && !l.allowed }

var lookupHost = regexp.MustCompile(`^[a-z0-9.:\[\]-]+$`)

// lookupServices are the hosts of the DNS-over-HTTPS services a lookup may ask
// after the device's own. None are asked while dohEnv is off or malformed.
func lookupServices() (hosts []string, usual bool, err error) {
	endpoints, err := dohEndpoints()
	if err != nil {
		return nil, false, nil //nolint:nilerr // the lookup asks none of them either
	}
	for _, e := range endpoints {
		u, err := url.Parse(e)
		if err != nil {
			return nil, false, err
		}
		h := strings.ToLower(u.Host)
		if !lookupHost.MatchString(h) {
			return nil, false, cli.InputError(dohEnv + " names a service whose host is not plain letters, digits, dots and hyphens, so the person can't be asked about it")
		}
		if !slices.Contains(hosts, h) {
			hosts = append(hosts, h)
		}
	}
	return hosts, strings.TrimSpace(os.Getenv(dohEnv)) == "", nil
}

// readEmailLookup reads the answer from the profile's own store, and closes
// it. It writes nothing; a store that can't be read is an error, never a yes.
func readEmailLookup(ctx context.Context, p cli.Profile) (l emailLookup, err error) {
	l.inUse, l.usual, l.unusable = lookupServices()
	if p.Type != "sqlite" {
		return l, cli.InputError("deal commands need a sqlite profile; create one with `deal init`")
	}
	if p.ReadOnly {
		return l, cli.ErrReadOnlyCLL
	}
	path, err := filepath.Abs(p.Connection.Database)
	if err != nil {
		return l, err
	}
	if _, err = os.Stat(path); err != nil {
		return l, cli.InputError("deal store does not exist; run `deal init`")
	}
	db, _, err := cli.SqliteConnection(p)
	if err != nil {
		return l, err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	var n int
	if err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='deal_email_lookup'`).Scan(&n); err != nil || n == 0 {
		return l, err
	}
	var services string
	err = db.QueryRowContext(ctx, `SELECT allowed, said, answered_at, services FROM deal_email_lookup WHERE id=1`).Scan(&l.allowed, &l.said, &l.at, &services)
	if errors.Is(err, sql.ErrNoRows) {
		return l, nil
	}
	if err != nil {
		return emailLookup{}, err
	}
	l.answered = true
	if services != "" && services != noServices {
		l.asked = strings.Split(services, ",")
	}
	return l, nil
}

// question is what the person is asked, naming the services in use.
func (l emailLookup) question(w cli.Wording) string {
	switch {
	case len(l.inUse) == 0:
		return w.Line("say.email.lookup_ask.device_only", nil)
	case l.usual:
		return w.Line("say.email.lookup_ask", nil)
	}
	return w.Line("say.email.lookup_ask.services", cli.V{"services": strings.Join(l.inUse, "'s or ") + "'s"})
}

// command keeps an answer to the question, with the services it named.
func (l emailLookup) command(p cli.Profile, allow string) string {
	services := noServices
	if len(l.inUse) > 0 {
		services = strings.Join(l.inUse, ",")
	}
	return "capsulectl --profile " + p.Name + " deal email-lookup --allow " + allow + " --services '" + services + "' --said WORDS"
}

// wordsLiterally goes with a command that takes the person's words: a shell
// reads some characters in them as its own, also inside double quotes.
const wordsLiterally = "WORDS is what the person said, as one literal argument: in a shell inside single quotes, each ' in it written as '\\''"

// next says what to do with the question, which the output holds in member.
func (l emailLookup) next(p cli.Profile, member string) string {
	return "put the question in `" + member + "` to the person, word for word. After a yes: `" + l.command(p, "yes") + "`; after a no: `" + l.command(p, "no") + "`. " + wordsLiterally
}

// mayLookUp is nil when a merchant's email may be filed: the person said yes to
// the lookup, or the caller supplies the key records and the person didn't say
// no. Otherwise nothing is looked up or filed, and the output says what to do.
func mayLookUp(c *cobra.Command, supplied bool) error {
	p, err := cli.Selected(c)
	if err != nil {
		return err
	}
	l, err := readEmailLookup(c.Context(), p)
	if err != nil {
		return err
	}
	switch {
	case l.yes(), supplied && !l.refused():
		return nil
	case l.unusable != nil && !l.refused():
		return l.unusable
	}
	out, ended := map[string]any{"filed": false}, cli.ErrPaused
	if l.refused() {
		// No approval is waited for: the person has answered.
		ended = cli.Hint(cli.ErrRefused, "the email was not filed: the person said no to looking up the sender's domain")
		out["reason"], out["retryable"] = "You said no to looking up the sender's domain.", false
		again := "`" + l.command(p, "yes") + "`"
		if !l.covered() {
			again = "`capsulectl --profile " + p.Name + " deal email-lookup`, which prints the question to ask them first"
		}
		out["result"], out["reason_code"] = "not_filed", reasonLookupRefused
		out["next"] = "nothing of the email was kept: leave its file with the person. Don't ask them again by yourself. If they say yes later: " + again + ", then run this deal note command again. " + wordsLiterally
		cli.Speak(out, p, func(w cli.Wording) cli.Narration { return line(w.Line("say.email.lookup_refused", nil)) })
	} else {
		out["result"], out["reason_code"] = "ask_the_person", reasonLookupNotAsked
		out["next"] = l.next(p, "say") + ". After a yes run this deal note command again: nothing of the email was kept"
		cli.Speak(out, p, func(w cli.Wording) cli.Narration { return line(l.question(w)) })
	}
	if err := cli.Output(c, out); err != nil {
		return err
	}
	return ended
}

// waitsForLookup is why a tick leaves a held email alone, or "".
func (l emailLookup) waitsForLookup() (reason, code string) {
	switch {
	case l.yes():
		return "", ""
	case l.unusable != nil && !l.refused():
		return l.unusable.Error(), reasonLookupNotAsked
	case l.refused():
		return "the person said no to looking up senders on the internet: the email stays here unsealed, and the first tick after a yes checks it", reasonLookupRefused
	}
	return "the person hasn't been asked yet whether senders may be looked up on the internet with the services now in use: the email stays here unsealed. `deal email-lookup` prints the question", reasonLookupNotAsked
}

func dealEmailLookupCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "email-lookup", Short: "Keep the person's yes or no to looking up an email's sender on the internet; without options, print it", Long: `Checking that a seller's email is really from the seller looks up the sender's
domain on the internet. The person is asked once, before the first such email:
without --allow this prints the answer kept, and the question where there is
something to ask.

--allow yes or no keeps the answer, with their own words in --said and, in
--services, the services the question named, as the printed command gives them.
A yes covers those services only; another one is asked about first. A no stops
every lookup, by deal note --email and by deal tick, until a later yes; one
that takes a yes back needs no --services. The answer stays on this device, in
no record, report or copy.`, Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		p, err := cli.Selected(c)
		if err != nil {
			return err
		}
		allow, _ := c.Flags().GetString("allow")
		said, _ := c.Flags().GetString("said")
		services, _ := c.Flags().GetString("services")
		if !c.Flags().Changed("allow") {
			if c.Flags().Changed("said") || c.Flags().Changed("services") {
				return cli.InputError("--said and --services go with --allow yes or --allow no")
			}
			return showEmailLookup(c, p)
		}
		if allow != "yes" && allow != "no" {
			return cli.InputError("--allow is yes or no: what the person answered")
		}
		if strings.TrimSpace(said) == "" {
			return cli.InputError("--said is the person's own words")
		}
		var hosts string
		if allow == "yes" || c.Flags().Changed("services") {
			if hosts, err = askedServices(services); err != nil {
				return err
			}
		}
		return runDeal(c, false, func(ctx context.Context, s *dealSession, _ string, _ []sealedEvent) error {
			if _, err := s.db.ExecContext(ctx, emailLookupTable); err != nil {
				return err
			}
			at := cli.Clock().UTC().Format(time.RFC3339)
			if _, err := s.db.ExecContext(ctx, `INSERT INTO deal_email_lookup (id, allowed, said, answered_at, services) VALUES (1,?,?,?,?)
				ON CONFLICT(id) DO UPDATE SET allowed=excluded.allowed, said=excluded.said, answered_at=excluded.answered_at, services=CASE excluded.services WHEN '' THEN services ELSE excluded.services END`,
				allow == "yes", said, at, hosts); err != nil {
				return err
			}
			return cli.Output(c, map[string]any{"answer": allow, "said": said, "answered_at": at})
		})
	}}
	cmd.Flags().String("allow", "", "The person's answer: yes or no")
	cmd.Flags().String("said", "", "With --allow: the person's own words")
	cmd.Flags().String("services", "", "With --allow: the services the question named, as the printed command gives them (HOST,HOST or none)")
	return cmd
}

// askedServices checks --services and gives it back in the form it is kept.
func askedServices(v string) (string, error) {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == noServices {
		return v, nil
	}
	hosts := strings.Split(v, ",")
	for i, h := range hosts {
		if hosts[i] = strings.TrimSpace(h); !lookupHost.MatchString(hosts[i]) {
			return "", cli.InputError("--services names the services the question named: copy it from the command `deal email-lookup` prints")
		}
	}
	return strings.Join(hosts, ","), nil
}

func showEmailLookup(c *cobra.Command, p cli.Profile) error {
	l, err := readEmailLookup(c.Context(), p)
	if err != nil {
		return err
	}
	if l.unusable != nil {
		return l.unusable
	}
	out := map[string]any{"answer": "none", "covers_services_in_use": l.covered(), "services_in_use": append([]string{}, l.inUse...)}
	if l.answered {
		out["answer"], out["said"], out["answered_at"], out["services_asked"] = "no", l.said, l.at, append([]string{}, l.asked...)
		if l.allowed {
			out["answer"] = "yes"
		}
	}
	if l.yes() {
		out["next"] = "nothing to do. If the person takes it back: `capsulectl --profile " + p.Name + " deal email-lookup --allow no --said WORDS`. " + wordsLiterally
	} else if l.refused() {
		// Not a line to say: the person isn't asked again unless they bring it up.
		w, _ := cli.ActiveWording(p)
		out["question"] = l.question(w)
		out["next"] = "the person said no: don't ask again by yourself. When they bring it up, " + l.next(p, "question")
	} else {
		out["next"] = l.next(p, "say")
		cli.Speak(out, p, func(w cli.Wording) cli.Narration { return line(l.question(w)) })
	}
	return cli.Output(c, out)
}
