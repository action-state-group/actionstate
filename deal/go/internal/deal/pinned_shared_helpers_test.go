// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/action-state-group/agent-action-capsule/go/canonical"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/checkpointed-local-log/go/checkpoint"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Shared helpers for Group 6 and Group 7 pinned-bytes characterization tests
// (actionstate#4054):
//   1. Exact raw-byte comparison (no JCS-only masking of whitespace/newlines/order).
//   2. Complete refusal recording (named error class, exit code, returned value
//      distinguishing nil vs empty, stdout/stderr, files written, store counts,
//      and no-book vs empty-book state).
//   3. Tight wall-clock verification (no +/- second padding) and binding of
//      signed COSE checkpoint timestamps to JSON checkpoint timestamps.
//   4. Build-tag-gated fixture staging that errors (never skips) on leftover
//      generation env vars and blocks symlink/hardlink escapes.

var (
	pgSharedAllGenEnvs = []string{
		"PINNED_GROUP6_OUT",
		"PINNED_GROUP6_MAIN_OUT",
		"PINNED_GROUP7_OUT",
	}
	pgSharedAtomicTmpRE = regexp.MustCompile(`\.capsule-[0-9]+`)
)

func pgSharedSHA256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func pgSharedNormPath(s string, dirs ...string) string {
	for _, d := range dirs {
		if d != "" {
			s = strings.ReplaceAll(s, d, "<tmp>")
		}
	}
	return pgSharedAtomicTmpRE.ReplaceAllString(s, ".capsule-<tmp>")
}

func pgSharedStrPtr(s string) *string { return &s }

// pgSharedRawBytes pins an exact unmodified byte slice (distinguishing nil
// from empty []byte{} and catching any added newline, whitespace, or key-order
// change). Non-UTF-8 bytes are encoded in RawBase64.
type pgSharedRawBytes struct {
	Nil       bool   `json:"nil"`
	Raw       string `json:"raw,omitempty"`
	RawBase64 string `json:"raw_base64,omitempty"`
	SHA256    string `json:"sha256,omitempty"`
	Len       int    `json:"len"`
}

func pgSharedRawBytesOf(b []byte) pgSharedRawBytes {
	if b == nil {
		return pgSharedRawBytes{Nil: true, Len: 0}
	}
	res := pgSharedRawBytes{
		Nil:    false,
		SHA256: pgSharedSHA256Hex(b),
		Len:    len(b),
	}
	if utf8.Valid(b) {
		res.Raw = string(b)
	} else {
		res.RawBase64 = base64.StdEncoding.EncodeToString(b)
	}
	return res
}

func pgSharedRequireUniqueJSONKeys(t *testing.T, raw []byte) {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	pgSharedCheckJSONValueUniqueKeys(t, dec)
	_, err := dec.Token()
	require.ErrorIs(t, err, io.EOF, "unexpected trailing tokens in JSON")
}

func pgSharedCheckJSONValueUniqueKeys(t *testing.T, dec *json.Decoder) {
	t.Helper()
	tok, err := dec.Token()
	require.NoError(t, err)
	delim, ok := tok.(json.Delim)
	if !ok {
		return
	}
	switch delim {
	case '{':
		seen := map[string]bool{}
		for dec.More() {
			kTok, kErr := dec.Token()
			require.NoError(t, kErr)
			key, ok := kTok.(string)
			require.True(t, ok, "expected JSON object key string")
			require.False(t, seen[key], "duplicate JSON object key %q", key)
			seen[key] = true
			pgSharedCheckJSONValueUniqueKeys(t, dec)
		}
		endTok, endErr := dec.Token()
		require.NoError(t, endErr)
		require.Equal(t, json.Delim('}'), endTok)
	case '[':
		for dec.More() {
			pgSharedCheckJSONValueUniqueKeys(t, dec)
		}
		endTok, endErr := dec.Token()
		require.NoError(t, endErr)
		require.Equal(t, json.Delim(']'), endTok)
	}
}

// pgSharedStrictJCS validates strict unique-key JSON with no trailing tokens
// and returns RFC 8785 canonical JSON and its SHA-256 digest.
func pgSharedStrictJCS(t *testing.T, raw []byte) (string, string) {
	t.Helper()
	pgSharedRequireUniqueJSONKeys(t, raw)
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var generic any
	require.NoError(t, dec.Decode(&generic))
	var trailing any
	require.ErrorIs(t, dec.Decode(&trailing), io.EOF, "unexpected trailing bytes after JSON value")
	jcs, err := canonical.JCS(generic)
	require.NoError(t, err)
	return string(jcs), cli.BytesDigest(jcs)
}

// pgSharedRawJSON validates strict unique-key JSON AND pins the exact raw
// bytes (catching added newlines, whitespace, or key-order changes).
func pgSharedRawJSON(t *testing.T, raw []byte) (pgSharedRawBytes, string, string) {
	t.Helper()
	jcs, dig := pgSharedStrictJCS(t, raw)
	return pgSharedRawBytesOf(raw), jcs, dig
}

// pgSharedErrClass assigns a concrete Go error class name to every non-nil
// error. "other" is never returned.
func pgSharedErrClass(err error) string {
	if err == nil {
		return ""
	}
	var syntaxErr *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	var unsupTypeErr *json.UnsupportedTypeError
	var unsupValErr *json.UnsupportedValueError
	var pathErr *os.PathError
	var urlErr *url.Error
	var timeErr *time.ParseError
	var exitErr *exec.ExitError
	var b64Err base64.CorruptInputError
	var hexErr hex.InvalidByteError
	var errno syscall.Errno
	var pluginExit *cli.PluginExit
	switch {
	case errors.Is(err, errHeldReportWitnessCoverage):
		return "ErrConflict/errHeldReportWitnessCoverage"
	case errors.Is(err, errDealKeyChanged):
		return "ErrInput/errDealKeyChanged"
	case errors.Is(err, errNotCovered):
		return "errNotCovered"
	case errors.Is(err, cli.ErrInput):
		return "ErrInput"
	case errors.Is(err, cli.ErrConflict):
		return "ErrConflict"
	case errors.Is(err, cli.ErrReadOnlyCLL):
		return "ErrReadOnlyCLL"
	case errors.Is(err, cli.ErrRefused):
		return "ErrRefused"
	case errors.Is(err, cli.ErrBundleInvalid):
		return "ErrBundleInvalid"
	case errors.Is(err, cli.ErrStatementInvalid):
		return "ErrStatementInvalid"
	case errors.Is(err, cli.ErrPartial):
		return "ErrPartial"
	case errors.Is(err, cli.ErrPending):
		return "ErrPending"
	case errors.Is(err, cli.ErrAlarm):
		return "ErrAlarm"
	case errors.Is(err, cli.ErrPaused):
		return "ErrPaused"
	case errors.Is(err, evidencebook.ErrCorrupt):
		return "evidencebook.ErrCorrupt"
	case errors.Is(err, evidencebook.ErrRefused):
		return "evidencebook.ErrRefused"
	case errors.Is(err, evidencebook.ErrNotFound):
		return "evidencebook.ErrNotFound"
	case errors.Is(err, evidencebook.ErrInvalid):
		return "evidencebook.ErrInvalid"
	case errors.Is(err, context.Canceled):
		return "context.Canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "context.DeadlineExceeded"
	case errors.Is(err, sql.ErrConnDone):
		return "sql.ErrConnDone"
	case errors.Is(err, sql.ErrNoRows):
		return "sql.ErrNoRows"
	case errors.Is(err, os.ErrExist):
		return "os.ErrExist"
	case errors.Is(err, os.ErrNotExist):
		return "os.ErrNotExist"
	case errors.As(err, &pluginExit):
		return "cli.PluginExit"
	case errors.As(err, &exitErr):
		return "exec.ExitError"
	case errors.As(err, &syntaxErr):
		return "json.SyntaxError"
	case errors.As(err, &typeErr):
		return "json.UnmarshalTypeError"
	case errors.As(err, &unsupTypeErr):
		return "json.UnsupportedTypeError"
	case errors.As(err, &unsupValErr):
		return "json.UnsupportedValueError"
	case errors.As(err, &b64Err):
		return "base64.CorruptInputError"
	case errors.As(err, &hexErr):
		return "hex.InvalidByteError"
	case errors.As(err, &timeErr):
		return "time.ParseError"
	case errors.As(err, &urlErr):
		return "url.Error"
	case errors.As(err, &pathErr):
		return "os.PathError"
	case errors.As(err, &errno):
		return "syscall.Errno"
	default:
		return "plain"
	}
}

type pgSharedErr struct {
	Kind     string `json:"kind"`
	ExitCode int    `json:"exit_code"`
	Text     string `json:"text"`
	Safe     string `json:"safe"`
}

func pgSharedErrVal(err error, normDirs ...string) *pgSharedErr {
	if err == nil {
		return nil
	}
	return &pgSharedErr{
		Kind:     pgSharedErrClass(err),
		ExitCode: cli.ExitCode(err),
		Text:     pgSharedNormPath(err.Error(), normDirs...),
		Safe:     pgSharedNormPath(cli.SafeError(err), normDirs...),
	}
}

// pgSharedDirSnapshot records non-DB files in dir so CLI refusals pin the
// exact set of files created, modified, or removed.
func pgSharedDirSnapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	snap := map[string]string{}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return snap
	}
	require.NoError(t, err)
	for _, ent := range entries {
		name := ent.Name()
		// Ignore SQLite files & lock files that live beside output files in party.dir.
		if strings.HasSuffix(name, ".db") || strings.HasSuffix(name, ".db-wal") ||
			strings.HasSuffix(name, ".db-shm") || strings.HasSuffix(name, ".deal.lock") {
			continue
		}
		full := filepath.Join(dir, name)
		info, lErr := os.Lstat(full)
		require.NoError(t, lErr)
		if info.Mode()&os.ModeSymlink != 0 {
			target, rErr := os.Readlink(full)
			require.NoError(t, rErr)
			snap[name] = "symlink:" + target
			continue
		}
		if info.IsDir() {
			snap[name] = "dir"
			continue
		}
		raw, rErr := os.ReadFile(full)
		require.NoError(t, rErr)
		snap[name] = pgSharedSHA256Hex(raw)
	}
	return snap
}

// pgSharedDirChanges returns a sorted, non-nil slice describing every file
// created, modified, or removed in dir since before.
func pgSharedDirChanges(t *testing.T, dir string, before map[string]string) []string {
	t.Helper()
	after := pgSharedDirSnapshot(t, dir)
	changes := []string{}
	for name, hashAfter := range after {
		hashBefore, existed := before[name]
		if !existed {
			changes = append(changes, "created:"+name)
		} else if hashBefore != hashAfter {
			changes = append(changes, "modified:"+name)
		}
	}
	for name := range before {
		if _, exists := after[name]; !exists {
			changes = append(changes, "removed:"+name)
		}
	}
	sort.Strings(changes)
	return changes
}

// pgSharedStoreSummary captures deterministic per-table row counts from a
// SQLite store so before/after refusal states are pinned explicitly.
type pgSharedStoreSummary struct {
	TableCounts map[string]int `json:"table_counts"`
}

func pgSharedCaptureStore(t *testing.T, dbPath string) (pgSharedStoreSummary, string) {
	t.Helper()
	db, err := sql.Open("sqlite", dbPath)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	counts := map[string]int{}
	tRows, err := db.QueryContext(t.Context(), `SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	require.NoError(t, err)
	var tables []string
	for tRows.Next() {
		var name string
		require.NoError(t, tRows.Scan(&name))
		tables = append(tables, name)
	}
	require.NoError(t, tRows.Err())
	require.NoError(t, tRows.Close())

	for _, tbl := range tables {
		var n int
		q := `SELECT COUNT(*) FROM "` + strings.ReplaceAll(tbl, `"`, `""`) + `"`
		require.NoError(t, db.QueryRowContext(t.Context(), q).Scan(&n))
		counts[tbl] = n
	}
	return pgSharedStoreSummary{TableCounts: counts}, pgSharedSQLiteSnapshotHash(t, dbPath)
}

func pgSharedSQLiteSnapshotHash(t *testing.T, dbPath string) string {
	t.Helper()
	db, err := sql.Open("sqlite", dbPath)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	h := sha256.New()
	tRows, err := db.QueryContext(t.Context(), `SELECT name, sql FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	require.NoError(t, err)
	var tables []string
	for tRows.Next() {
		var name string
		var ddl sql.NullString
		require.NoError(t, tRows.Scan(&name, &ddl))
		tables = append(tables, name)
		_, _ = fmt.Fprintf(h, "TABLE:%s:%s\n", name, ddl.String)
	}
	require.NoError(t, tRows.Err())
	require.NoError(t, tRows.Close())

	for _, tbl := range tables {
		q := `SELECT * FROM "` + strings.ReplaceAll(tbl, `"`, `""`) + `"`
		rows, qErr := db.QueryContext(t.Context(), q)
		require.NoError(t, qErr)
		cols, cErr := rows.Columns()
		require.NoError(t, cErr)
		var lines []string
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			require.NoError(t, rows.Scan(ptrs...))
			parts := make([]string, len(cols))
			for i, v := range vals {
				switch x := v.(type) {
				case nil:
					parts[i] = "<NULL>"
				case []byte:
					parts[i] = "hex:" + hex.EncodeToString(x)
				default:
					parts[i] = fmt.Sprintf("%T:%v", x, x)
				}
			}
			lines = append(lines, strings.Join(parts, "|"))
		}
		require.NoError(t, rows.Err())
		require.NoError(t, rows.Close())
		sort.Strings(lines)
		_, _ = fmt.Fprintf(h, "ROWS:%s:%d\n", tbl, len(lines))
		for _, ln := range lines {
			_, _ = fmt.Fprintf(h, "%s\n", ln)
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// pgSharedBookState explicitly distinguishes a missing results book
// (`exists: false, records: 0`) from an empty existing results book
// (`exists: true, records: 0`) and a populated one.
type pgSharedBookState struct {
	Exists  bool `json:"exists"`
	Records int  `json:"records"`
}

func pgSharedResultsBookState(t *testing.T, shelf *evidencebook.Shelf, logID string) pgSharedBookState {
	t.Helper()
	ctx := t.Context()
	books, err := shelf.Books(ctx)
	require.NoError(t, err)
	for _, b := range books {
		if b == logID {
			book, oErr := shelf.Open(ctx, b)
			require.NoError(t, oErr)
			recs, qErr := book.Query(ctx, evidencebook.Filter{RecordType: evidencebook.RecordTypeEvidenceResult})
			require.NoError(t, qErr)
			return pgSharedBookState{Exists: true, Records: len(recs)}
		}
	}
	return pgSharedBookState{Exists: false, Records: 0}
}

// pgSharedCheckWallClock enforces an exact tight call window with ZERO +/-1s
// padding:
//   - truncatedSeconds=true: requires UTC RFC3339 seconds (`2006-01-02T15:04:05Z`)
//     in [lo.UTC().Truncate(time.Second), hi.UTC().Truncate(time.Second)].
//   - truncatedSeconds=false: requires UTC RFC3339Nano in [lo.UTC(), hi.UTC()].
func pgSharedCheckWallClock(t *testing.T, ts string, lo, hi time.Time, truncatedSeconds bool) time.Time {
	t.Helper()
	require.True(t, strings.HasSuffix(ts, "Z"), "expected UTC Z timestamp, got %q", ts)
	var (
		parsed time.Time
		err    error
		winLo  time.Time
		winHi  time.Time
	)
	if truncatedSeconds {
		parsed, err = time.Parse("2006-01-02T15:04:05Z", ts)
		require.NoError(t, err, "expected UTC RFC3339 seconds timestamp, got %q", ts)
		winLo = lo.UTC().Truncate(time.Second)
		winHi = hi.UTC().Truncate(time.Second)
	} else {
		parsed, err = time.Parse(time.RFC3339Nano, ts)
		require.NoError(t, err, "expected UTC RFC3339Nano timestamp, got %q", ts)
		winLo = lo.UTC()
		winHi = hi.UTC()
	}
	require.False(t, parsed.Before(winLo), "timestamp %s before exact window start %s", ts, winLo.Format(time.RFC3339Nano))
	require.False(t, parsed.After(winHi), "timestamp %s after exact window end %s", ts, winHi.Format(time.RFC3339Nano))
	return parsed
}

// pgSharedCheckBundleCheckpointTimes parses and verifies the signed COSE
// checkpoint inside b and asserts that its signed timestamp equals the JSON
// checkpoint.timestamp (and completeness_certificate.timestamp when present).
func pgSharedCheckBundleCheckpointTimes(t *testing.T, b map[string]any) time.Time {
	t.Helper()
	cp, ok := b["checkpoint"].(map[string]any)
	require.True(t, ok, "bundle checkpoint must be an object")
	coseB64, ok := cp["cose"].(string)
	require.True(t, ok, "checkpoint.cose must be a string")
	stmt, err := base64.RawURLEncoding.DecodeString(coseB64)
	require.NoError(t, err)
	rec, err := checkpoint.ParseRecord(stmt)
	require.NoError(t, err)
	require.NoError(t, rec.VerifySignature())

	tsStr, ok := cp["timestamp"].(string)
	require.True(t, ok, "checkpoint.timestamp must be a string")
	require.True(t, strings.HasSuffix(tsStr, "Z"), "checkpoint.timestamp must be UTC Z, got %q", tsStr)
	jsonTS, err := time.Parse(time.RFC3339Nano, tsStr)
	require.NoError(t, err)
	require.True(t, jsonTS.UTC().Equal(rec.Timestamp.UTC()),
		"JSON checkpoint.timestamp (%s) must equal signed COSE checkpoint timestamp (%s)",
		jsonTS.UTC().Format(time.RFC3339Nano), rec.Timestamp.UTC().Format(time.RFC3339Nano))

	if cert, hasCert := b["completeness_certificate"].(map[string]any); hasCert {
		if cts, hasCTS := cert["timestamp"].(string); hasCTS && cts != "" {
			require.True(t, strings.HasSuffix(cts, "Z"), "completeness_certificate.timestamp must be UTC Z, got %q", cts)
			certTS, cErr := time.Parse(time.RFC3339Nano, cts)
			require.NoError(t, cErr)
			require.True(t, certTS.UTC().Equal(rec.Timestamp.UTC()),
				"JSON completeness_certificate.timestamp (%s) must equal signed COSE checkpoint timestamp (%s)",
				certTS.UTC().Format(time.RFC3339Nano), rec.Timestamp.UTC().Format(time.RFC3339Nano))
		}
	}
	return rec.Timestamp.UTC()
}

// pgSharedCheckCheckpointStatementTime parses and verifies stmt and asserts
// its signed timestamp equals wantTime.
func pgSharedCheckCheckpointStatementTime(t *testing.T, stmt []byte, wantTime time.Time) checkpoint.Record {
	t.Helper()
	rec, err := checkpoint.ParseRecord(stmt)
	require.NoError(t, err)
	require.NoError(t, rec.VerifySignature())
	require.True(t, rec.Timestamp.UTC().Equal(wantTime.UTC().Truncate(time.Second)),
		"signed checkpoint timestamp (%s) must equal expected time (%s)",
		rec.Timestamp.UTC().Format(time.RFC3339), wantTime.UTC().Truncate(time.Second).Format(time.RFC3339))
	return rec
}

// pgSharedCheckGenEnv enforces that normal test runs (!allowGenerate) error on
// ANY leftover generation variable across groups (never skipping comparison),
// and generation runs reject conflicting variables.
func pgSharedCheckGenEnv(allowGenerate bool, ownEnv string) (string, error) {
	if !allowGenerate {
		for _, k := range pgSharedAllGenEnvs {
			if v := os.Getenv(k); v != "" {
				return "", fmt.Errorf("leftover generation variable %s=%q; normal test runs compare only (build with the group's generation tag to regenerate)", k, v)
			}
		}
		return "", nil
	}
	for _, k := range pgSharedAllGenEnvs {
		if k != ownEnv {
			if v := os.Getenv(k); v != "" {
				return "", fmt.Errorf("conflicting generation variable %s=%q set while running %s", k, v, ownEnv)
			}
		}
	}
	if ownEnv == "" {
		return "", nil
	}
	return os.Getenv(ownEnv), nil
}

// pgSharedWriteStaged writes a regenerated fixture to outDir while refusing
// any directory symlink, ancestor symlink resolving into fixDir, destination
// file symlink, or hardlink sharing an inode with fixDir/name.
func pgSharedWriteStaged(outDir, fixDir, name string, got []byte) error {
	if name == "" || strings.Contains(name, "/") || strings.Contains(name, `\`) || name == "." || name == ".." {
		return fmt.Errorf("invalid fixture filename %q", name)
	}
	linfo, err := os.Lstat(outDir)
	if err != nil {
		return err
	}
	if linfo.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("staging output directory %q must not be a symlink", outDir)
	}
	if !linfo.IsDir() {
		return fmt.Errorf("staging output path %q is not a directory", outDir)
	}
	outReal, err := filepath.EvalSymlinks(outDir)
	if err != nil {
		return err
	}
	if fixInfo, fErr := os.Stat(fixDir); fErr == nil {
		if os.SameFile(linfo, fixInfo) {
			return fmt.Errorf("staging output directory %q must not point to %s", outDir, fixDir)
		}
		fixReal, rErr := filepath.EvalSymlinks(fixDir)
		if rErr != nil {
			return rErr
		}
		if outReal == fixReal {
			return fmt.Errorf("staging output directory %q resolves to %s", outDir, fixDir)
		}
		if rel, relErr := filepath.Rel(fixReal, outReal); relErr == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return fmt.Errorf("staging output directory %q resolves inside %s", outDir, fixDir)
		}
	}
	root, err := os.OpenRoot(outReal)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	if dstInfo, dErr := root.Lstat(name); dErr == nil {
		if dstInfo.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("staging output file %q must not be a symlink", filepath.Join(outDir, name))
		}
		if fixFileInfo, ffErr := os.Lstat(filepath.Join(fixDir, name)); ffErr == nil && os.SameFile(dstInfo, fixFileInfo) {
			return fmt.Errorf("staging output file %q must not hardlink to %s", filepath.Join(outDir, name), filepath.Join(fixDir, name))
		}
	} else if !errors.Is(dErr, os.ErrNotExist) {
		return dErr
	}
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, wErr := f.Write(got); wErr != nil {
		_ = f.Close()
		return wErr
	}
	return f.Close()
}

func pgSharedCompare(t *testing.T, allowGenerate bool, ownEnv, fixDir, name string, got []byte) {
	t.Helper()
	outDir, envErr := pgSharedCheckGenEnv(allowGenerate, ownEnv)
	require.NoError(t, envErr)
	if outDir != "" {
		require.NoError(t, pgSharedWriteStaged(outDir, fixDir, name, got))
		return
	}
	fixturePath := filepath.Join(fixDir, name)
	want, readErr := os.ReadFile(fixturePath)
	require.NoError(t, readErr, "missing expected file %s", fixturePath)
	assert.Equal(t, string(want), string(got), name)
}

func pgSharedIsolateEnv(t *testing.T, allowGenerate bool) {
	t.Helper()
	t.Setenv("CAPSULECTL_PROFILE", "")
	t.Setenv("CAPSULECTL_PLUGIN_API", "")
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(t.TempDir(), "xdg-config"))
	t.Setenv("CAPSULECTL_JSON", "")
	if !allowGenerate {
		_, err := pgSharedCheckGenEnv(false, "")
		require.NoError(t, err)
	}
}
