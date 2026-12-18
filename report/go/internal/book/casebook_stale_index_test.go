package book

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The core builds the artifact index before the case shelf's writer lock is
// taken, so an index built while another process writes does not hold what
// that process wrote (evidencebook#1516).

// lockWait is a context that says when it is first waited on: opening the case
// shelf asks for Done only while another holds its writer lock.
type lockWait struct {
	context.Context
	once    sync.Once
	reached chan struct{}
}

func (w *lockWait) Done() <-chan struct{} {
	w.once.Do(func() { close(w.reached) })
	return w.Context.Done()
}

// TestCaseBookOpenedWhileAnotherWritesReadsItsPerson: the second open builds
// its index, then waits for the lock while the first writes a case root; it
// still reads the root's person.
func TestCaseBookOpenedWhileAnotherWritesReadsItsPerson(t *testing.T) {
	p := freshProfile(t)
	ctx := t.Context()
	require.NoError(t, ensureCaseShelf(ctx, p))
	writer, err := openBookWith(ctx, caseProfile(p, passLogID(p)), false, nil)
	require.NoError(t, err)
	released := false
	defer func() {
		if !released {
			assert.NoError(t, writer.release())
		}
	}()

	stale, err := bookOriginals(ctx, p)
	require.NoError(t, err)
	type opened struct {
		log cli.OwnedLog
		err error
	}
	waiting := make(chan opened, 1)
	view := caseProfile(p, passLogID(p))
	locking := &lockWait{Context: ctx, reached: make(chan struct{})}
	go func() {
		log, err := BookBackend{}.Open(locking, view, stale)
		waiting <- opened{log, err}
	}()
	select {
	case <-locking.reached:
	case o := <-waiting:
		t.Fatalf("the second open did not wait for the case shelf's lock: %v", o.err)
	case <-time.After(30 * time.Second):
		t.Fatal("the second open never reached the lock")
	}

	declared := backfillSourceRecord{Case: caseA, Person: "mia_li_3668"}
	book, err := writer.caseBook(ctx, logIDOf(t, p, caseA))
	require.NoError(t, err)
	require.NoError(t, placeCase(ctx, book, caseA, declared, time.Time{}))
	released = true
	require.NoError(t, writer.release())

	second := <-waiting
	require.NoError(t, second.err)
	defer func() { assert.NoError(t, second.log.Release()) }()
	read, err := second.log.(*bookLog).opened.caseBook(ctx, logIDOf(t, p, caseA))
	require.NoError(t, err)
	// What publish --person and a backfill pass do with an existing root.
	require.NoError(t, checkCaseRoot(ctx, read, caseA, declared))
}

// TestCaseBackfillWithAStaleCoreStore: a pass whose core store was built
// before another pass wrote the case books runs through to retaining rows.
func TestCaseBackfillWithAStaleCoreStore(t *testing.T) {
	p := freshProfile(t)
	ctx := t.Context()
	require.NoError(t, ensureCaseShelf(ctx, p))
	stale, err := bookOriginals(ctx, p)
	require.NoError(t, err)

	source := twoTickets(t)
	_, err = runCaseBackfillCmd(t, p, source)
	require.NoError(t, err)

	log, err := BookBackend{}.Open(ctx, caseProfile(p, passLogID(p)), stale)
	require.NoError(t, err)
	defer func() { assert.NoError(t, log.Release()) }()
	f, err := os.Open(source)
	require.NoError(t, err)
	defer func() { assert.NoError(t, f.Close()) }()
	src, err := readBackfillSource(f)
	require.NoError(t, err)
	target := &cli.Target{Profile: caseProfile(p, passLogID(p)), Owned: log, Artifacts: stale}
	result, err := runCaseBackfill(ctx, target, p, src, backfillOptions{now: backfillClock(), promoteAround: 5 * time.Minute})
	require.NoError(t, err)
	assert.Len(t, result.Cases, 2)
}

// TestCaseBookWithItsOriginalsRemovedStillErrors: an opening the artifact
// store really does not hold is still reported.
func TestCaseBookWithItsOriginalsRemovedStillErrors(t *testing.T) {
	p := freshProfile(t)
	_, err := publishCase(t, p, caseA, publishRequest(t, caseA, nil), "--person", "mia_li_3668")
	require.NoError(t, err)
	root := caseRecords(t, p, logIDOf(t, p, caseA))[0]

	path := p.Connection.Database + "/" + cli.JSONLArtifactFile
	lines := strings.SplitAfter(string(mustRead(t, path)), "\n")
	kept := ""
	for _, line := range lines {
		if !strings.Contains(line, root.RecordID) {
			kept += line
		}
	}
	require.NotEqual(t, strings.Join(lines, ""), kept, "the root's originals are in the file")
	require.NoError(t, os.WriteFile(path, []byte(kept), 0o600))

	_, err = publishCase(t, p, caseA, publishRequest(t, "second", nil), "--person", "mia_li_3668")
	require.ErrorContains(t, err, "originals")
}
