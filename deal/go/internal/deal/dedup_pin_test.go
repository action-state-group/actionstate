// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	emit "github.com/action-state-group/capsule-evidence/go"
	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
	"github.com/action-state-group/checkpointed-local-log/go/checkpoint"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPinInternalDealBodyAndJournalHelpers(t *testing.T) {
	t.Run("proposeOf agreeOf settleOf handle pointer value nil and wrong body", func(t *testing.T) {
		pb := xdealv1.ProposeBody{Role: xdealv1.RoleBuyer}
		ab := xdealv1.AgreeBody{Kind: xdealv1.KindAgreement, Role: xdealv1.RoleSeller}
		sb := xdealv1.SettleBody{Leg: xdealv1.LegPayer}

		gotP, ok := proposeOf(xdealv1.Record{Body: &pb})
		require.True(t, ok)
		assert.Equal(t, xdealv1.RoleBuyer, gotP.Role)

		gotP, ok = proposeOf(xdealv1.Record{Body: pb})
		require.True(t, ok)
		assert.Equal(t, xdealv1.RoleBuyer, gotP.Role)

		gotP, ok = proposeOf(xdealv1.Record{Body: nil})
		assert.False(t, ok)
		assert.Nil(t, gotP)

		gotP, ok = proposeOf(xdealv1.Record{Body: &ab})
		assert.False(t, ok)
		assert.Nil(t, gotP)

		gotA, ok := agreeOf(xdealv1.Record{Body: &ab})
		require.True(t, ok)
		assert.Equal(t, xdealv1.KindAgreement, gotA.Kind)

		gotA, ok = agreeOf(xdealv1.Record{Body: ab})
		require.True(t, ok)
		assert.Equal(t, xdealv1.RoleSeller, gotA.Role)

		gotA, ok = agreeOf(xdealv1.Record{Body: &sb})
		assert.False(t, ok)
		assert.Nil(t, gotA)

		gotS, ok := settleOf(xdealv1.Record{Body: &sb})
		require.True(t, ok)
		assert.Equal(t, xdealv1.LegPayer, gotS.Leg)

		gotS, ok = settleOf(xdealv1.Record{Body: sb})
		require.True(t, ok)
		assert.Equal(t, xdealv1.LegPayer, gotS.Leg)

		gotS, ok = settleOf(xdealv1.Record{Body: &pb})
		assert.False(t, ok)
		assert.Nil(t, gotS)
	})

	t.Run("dealSession journalRecords and journalHolds", func(t *testing.T) {
		newV1Side(t)
		withSession(t, func(s *dealSession) {
			ctx := t.Context()
			_, recs, err := s.journalRecords(ctx)
			require.NoError(t, err)
			before := len(recs)

			held, err := s.journalHolds(ctx, "pin-absent-digest")
			require.NoError(t, err)
			assert.False(t, held)

			j, err := s.shelf.Journal(ctx)
			require.NoError(t, err)
			rec, err := j.Append(ctx, evidencebook.Entry{
				RecordType:    "test.pin.session",
				EpistemicType: evidencebook.ProducerClaim,
				Payloads:      [][]byte{[]byte(`{"pin":"session"}`)},
			})
			require.NoError(t, err)
			require.Len(t, rec.Header.PayloadCommitments, 1)

			_, recs, err = s.journalRecords(ctx)
			require.NoError(t, err)
			assert.Equal(t, before+1, len(recs))

			held, err = s.journalHolds(ctx, rec.Header.PayloadCommitments[0])
			require.NoError(t, err)
			assert.True(t, held)

			held, err = s.journalHolds(ctx, "pin-other-digest")
			require.NoError(t, err)
			assert.False(t, held)
		})
	})
}

func TestPinInternalDealShareRoleAndReverseHelpers(t *testing.T) {
	t.Run("dealPrivateValues and gateSecretsFor classify role words and display names identically", func(t *testing.T) {
		// Include every role word in single and multi-word combinations plus
		// non-role short, single-word, multi-word, and Unicode person names.
		allRoleHeaders := []string{
			"Customer <r1@example.com>",
			"Customers <r2@example.com>",
			"Client <r3@example.com>",
			"Order Orders <r4@example.com>",
			"Sales Support Team <r5@example.com>",
			"Info Billing Accounts Account <r6@example.com>",
			"Service Services Help Helpdesk <r7@example.com>",
			"NoReply No Reply <r8@example.com>",
			"Notifications Notification Admin Contact <r9@example.com>",
			"Hello Mail Newsletter Shipping <r10@example.com>",
			"Returns Care Payments Receipts <r11@example.com>",
			"Bookings Reservations Dear Valued <r12@example.com>",
			"Al <short@example.com>",
			"Grace <single@example.com>",
			"Grace Hopper <multi@example.com>",
			"Customer Grace <mixed@example.com>",
		}
		rawEmail := []byte("From: Shop <shop@example.com>\r\nTo: " + strings.Join(allRoleHeaders, ", ") + "\r\nSubject: Order\r\n\r\nThanks.\r\n")
		events := []sealedEvent{{
			Event: dealEvent{
				Kind: "evidence",
				Evidence: &dealEvidence{
					Email: &merchantEmail{Raw: rawEmail},
				},
			},
		}}

		priv := dealPrivateValues(events)
		secrets, words, _ := gateSecretsFor(events, false)

		// Role-only names ("Customer", "Sales Support Team", etc.) and 2-letter
		// "Al" must not appear in either scrub or gate needles.
		assert.NotContains(t, priv.values, "Customer")
		assert.NotContains(t, priv.values, "Sales Support Team")
		assert.NotContains(t, priv.values, "Al")
		assert.NotContains(t, secrets, "Customer")
		assert.NotContains(t, secrets, "Sales Support Team")
		assert.NotContains(t, words, "Customer")
		assert.NotContains(t, words, "Al")

		// Multi-word person names ("Grace Hopper", "Customer Grace") become
		// values/secrets; 3+ letter single-word "Grace" becomes a whole-word needle.
		assert.Contains(t, priv.values, "Grace Hopper")
		assert.Contains(t, priv.values, "Customer Grace")
		assert.Contains(t, secrets, "Grace Hopper")
		assert.Contains(t, secrets, "Customer Grace")
		assert.Contains(t, words, "Grace")
		foundGraceSpelled := false
		for _, sf := range priv.spelled {
			if sf.bounded && sf.text == "grace" {
				foundGraceSpelled = true
			}
		}
		assert.True(t, foundGraceSpelled, "dealPrivateValues must add bounded spelled form for Grace")
	})

	t.Run("reverseString and gateCheck backwards detection handle ASCII and multi-byte UTF-8", func(t *testing.T) {
		assert.Equal(t, "", reverseString(""))
		assert.Equal(t, "a", reverseString("a"))
		assert.Equal(t, "ecarg", reverseString("grace"))
		assert.Equal(t, "éfac", reverseString("café"))
		assert.Equal(t, "語本日", reverseString("日本語"))
		assert.Equal(t, "b🚀a", reverseString("a🚀b"))

		// Gate refuses backwards-spelled secret word and backwards-spelled UTF-8 secret.
		err := gateCheck([]byte("hello ecarg world"), nil, []string{"Grace"}, nil, nil, 0)
		require.Error(t, err, "backwards whole-word name must be refused by gateCheck")

		err = gateCheck([]byte("note: tercespot-éfac"), []string{"café-topsecret"}, nil, nil, nil, 0)
		require.Error(t, err, "backwards multi-byte UTF-8 secret must be refused by gateCheck")

		err = gateCheck([]byte("ordinary clean text"), []string{"café-topsecret"}, []string{"Grace"}, nil, nil, 0)
		require.NoError(t, err)
	})

	t.Run("auditShortWords extracts short party names and fields using shared nameWord", func(t *testing.T) {
		events := []sealedEvent{
			{Event: dealEvent{Kind: "open", Open: &dealOpen{Who: dealWho{Name: "Amy of the West Ltd"}}}},
			{Event: dealEvent{Kind: "disclosure", Disclosure: &dealDisclosure{
				Fields: []dealDisclosureField{{Class: "name", Value: "Al Éva 123"}},
			}}},
			{Event: dealEvent{Kind: "message", Message: &dealMessage{Who: &dealWho{Name: "Bo-Jo"}}}},
		}
		got := auditShortWords(events)
		assert.Equal(t, []string{"al", "eva", "amy", "bo", "jo"}, got)
	})
}

func TestPinInternalDealTickPendingAndNotYetWitnessed(t *testing.T) {
	public, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	endpoint, _ := countingWitness(t)
	p := cadenceFixture(t, endpoint, public, "1h", "0s", 0)
	clockAt(t, time.Date(2026, 10, 4, 9, 0, 0, 0, time.UTC))
	dealID := retailDeal(t)
	require.Equal(t, "ticked", dealRun(t, "tick")["state"])

	service, err := cli.ServiceID(p)
	require.NoError(t, err)

	withSession(t, func(s *dealSession) {
		ctx := t.Context()
		c, cp, err := s.cadenceOf(ctx)
		require.NoError(t, err)
		last, ok, err := c.Last(ctx)
		require.NoError(t, err)
		require.True(t, ok)
		leaf, in := last.Leaves.Deals[dealLogID(dealID)]
		require.True(t, in, "cadence tick must hold deal leaf")
		dealCP := checkpoint.Record{MMRSize: leaf.Size}
		_ = cp

		// 1. Before any receipt: both tickPending and notYetWitnessed return identical pending map.
		gotTick, err := s.tickPending(ctx, p, service, last.N, last.CheckpointSize)
		require.NoError(t, err)
		gotNotYet, err := s.notYetWitnessed(ctx, c, p, service, dealID, dealCP)
		require.NoError(t, err)
		assert.Equal(t, "pending", gotTick["state"])
		assert.Equal(t, gotTick, gotNotYet)

		// 2. With a bad/tampered receipt (signed by wrong key): both return witnessUnverified().
		_, wrongKey, err := ed25519.GenerateKey(rand.Reader)
		require.NoError(t, err)
		storeReceipt(t, p, last.CheckpointSize, wrongKey)

		gotTick, err = s.tickPending(ctx, p, service, last.N, last.CheckpointSize)
		require.NoError(t, err)
		gotNotYet, err = s.notYetWitnessed(ctx, c, p, service, dealID, dealCP)
		require.NoError(t, err)
		assert.Equal(t, witnessUnverified(), gotTick)
		assert.Equal(t, witnessUnverified(), gotNotYet)

		// 3. With a valid receipt: tickPending returns (nil, nil), notYetWitnessed returns scheduled rest.
		storeReceipt(t, p, last.CheckpointSize, key)

		gotTick, err = s.tickPending(ctx, p, service, last.N, last.CheckpointSize)
		require.NoError(t, err)
		assert.Nil(t, gotTick)

		gotNotYet, err = s.notYetWitnessed(ctx, c, p, service, dealID, dealCP)
		require.NoError(t, err)
		assert.Equal(t, "scheduled", gotNotYet["state"])
		assert.Equal(t, last.DueNext.Format(time.RFC3339), gotNotYet["due"])

		// 4. On broken profile (OpenTarget error): both return (nil, err).
		badProfile := p
		badProfile.Connection.Database = filepath.Join(t.TempDir(), "nonexistent", "dir")
		gotTick, err = s.tickPending(ctx, badProfile, service, last.N, last.CheckpointSize)
		assert.Nil(t, gotTick)
		require.Error(t, err)

		gotNotYet, err = s.notYetWitnessed(ctx, c, badProfile, service, dealID, dealCP)
		assert.Nil(t, gotNotYet)
		require.Error(t, err)

		// 5. When Target.Close fails after GetWitness reads a receipt:
		// tickPending returns the computed status (witnessUnverified / nil) alongside
		// the close error; notYetWitnessed returns (nil, err) as accepted.
		db, _, err := cli.SqliteConnection(p)
		require.NoError(t, err)
		t.Cleanup(func() { _ = db.Close() })
		emptyMeta := []byte(`{"size":"0","indexedSeq":"0","nodes":[],"witnesses":[]}`)

		readWitnessRow := func() (uint32, []byte) {
			var attempts uint32
			var witnessJSON []byte
			require.NoError(t, db.QueryRowContext(ctx,
				`SELECT attempts, witness FROM cll_witnesses WHERE log_id = ? AND witness_id = ? AND checkpoint_size = ?`,
				p.LogID, service, fmt.Sprintf("%d", last.CheckpointSize),
			).Scan(&attempts, &witnessJSON))
			return attempts, witnessJSON
		}

		// Under load, the client's COM_STMT_CLOSE + VerifyWitness + COM_QUIT can
		// occasionally race ahead of the fake server goroutine's TCP FIN/RST
		// delivery; retry up to 20 times until the close fault is actually
		// injected, while checking the clean-close result on any non-faulting
		// attempt so a real regression cannot hide behind retries.
		runUntilCloseFails := func(label string, calls func() int, wantClean map[string]interface{}, fn func() (map[string]interface{}, error)) (map[string]interface{}, error) {
			t.Helper()
			var got map[string]interface{}
			var callErr error
			for range 20 {
				before := calls()
				got, callErr = fn()
				assert.Equal(t, before+1, calls(), "%s must complete GetWitness before Close", label)
				if callErr != nil {
					return got, callErr
				}
				assert.Equal(t, wantClean, got, "%s clean-close result mismatch", label)
			}
			return got, callErr
		}

		// 5a. Valid receipt + Close fails: tickPending returns (nil, err), notYetWitnessed returns (nil, err).
		validAttempts, validWitness := readWitnessRow()
		validPort, validGetWitnessCalls := startFakeMySQLCloseFailServer(t, p.LogID, service, emptyMeta, validAttempts, validWitness)
		mysqlP := p
		mysqlP.Type = "mysql"
		mysqlP.Connection.Host = "127.0.0.1"
		mysqlP.Connection.Port = validPort
		mysqlP.Connection.Database = "cll"
		mysqlP.Connection.TLS = "false"
		mysqlP.Credentials.Username = "test"
		mysqlP.Credentials.Password = cli.Secret{}

		gotTick, err = runUntilCloseFails("tickPending valid", validGetWitnessCalls, nil, func() (map[string]interface{}, error) {
			return s.tickPending(ctx, mysqlP, service, last.N, last.CheckpointSize)
		})
		require.Error(t, err, "tickPending must propagate Target.Close failure")
		assert.Nil(t, gotTick)

		wantScheduled := map[string]interface{}{
			"state":   "scheduled",
			"cadence": s.cadenceWords(),
			"due":     last.DueNext.Format(time.RFC3339),
		}
		gotNotYet, err = runUntilCloseFails("notYetWitnessed valid", validGetWitnessCalls, wantScheduled, func() (map[string]interface{}, error) {
			return s.notYetWitnessed(ctx, c, mysqlP, service, dealID, dealCP)
		})
		require.Error(t, err, "notYetWitnessed must propagate Target.Close failure")
		assert.Nil(t, gotNotYet)

		// 5b. Bad/tampered receipt + Close fails: tickPending returns (witnessUnverified(), err),
		// while notYetWitnessed returns (nil, err).
		storeReceipt(t, p, last.CheckpointSize, wrongKey)
		badAttempts, badWitness := readWitnessRow()
		badPort, badGetWitnessCalls := startFakeMySQLCloseFailServer(t, p.LogID, service, emptyMeta, badAttempts, badWitness)
		mysqlP.Connection.Port = badPort

		gotTick, err = runUntilCloseFails("tickPending bad", badGetWitnessCalls, witnessUnverified(), func() (map[string]interface{}, error) {
			return s.tickPending(ctx, mysqlP, service, last.N, last.CheckpointSize)
		})
		require.Error(t, err, "tickPending must propagate Target.Close failure on bad receipt")
		assert.Equal(t, witnessUnverified(), gotTick)

		gotNotYet, err = runUntilCloseFails("notYetWitnessed bad", badGetWitnessCalls, witnessUnverified(), func() (map[string]interface{}, error) {
			return s.notYetWitnessed(ctx, c, mysqlP, service, dealID, dealCP)
		})
		require.Error(t, err, "notYetWitnessed must propagate Target.Close failure on bad receipt")
		assert.Nil(t, gotNotYet)
	})
}

// startFakeMySQLCloseFailServer serves the minimal MySQL v10 protocol subset
// needed by cllmysql.Open and GetWitness. Once the client finishes reading the
// GetWitness row and sends COM_STMT_CLOSE, the server resets the TCP socket so
// Target.Close's COM_QUIT fails deterministically.
func startFakeMySQLCloseFailServer(t *testing.T, logID, witnessID string, emptyMeta []byte, attempts uint32, witnessJSON []byte) (int, func() int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })

	var getWitnessCount int64
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go serveFakeMySQLConn(conn, logID, witnessID, emptyMeta, attempts, witnessJSON, &getWitnessCount)
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port, func() int {
		return int(atomic.LoadInt64(&getWitnessCount))
	}
}

func serveFakeMySQLConn(conn net.Conn, logID, witnessID string, emptyMeta []byte, attempts uint32, witnessJSON []byte, getWitnessCount *int64) {
	defer conn.Close()
	writePkt := func(seq byte, payload []byte) error {
		hdr := [4]byte{byte(len(payload)), byte(len(payload) >> 8), byte(len(payload) >> 16), seq}
		if _, err := conn.Write(hdr[:]); err != nil {
			return err
		}
		_, err := conn.Write(payload)
		return err
	}
	readPkt := func() (byte, []byte, error) {
		var hdr [4]byte
		if _, err := io.ReadFull(conn, hdr[:]); err != nil {
			return 0, nil, err
		}
		n := int(hdr[0]) | int(hdr[1])<<8 | int(hdr[2])<<16
		buf := make([]byte, n)
		if _, err := io.ReadFull(conn, buf); err != nil {
			return 0, nil, err
		}
		return hdr[3], buf, nil
	}
	lenEncStr := func(s string) []byte {
		b := []byte(s)
		var out []byte
		switch {
		case len(b) < 251:
			out = append(out, byte(len(b)))
		case len(b) < 1<<16:
			out = append(out, 0xfc, byte(len(b)), byte(len(b)>>8))
		default:
			out = append(out, 0xfd, byte(len(b)), byte(len(b)>>8), byte(len(b)>>16))
		}
		return append(out, b...)
	}
	colDef := func(name string, fieldType byte) []byte {
		var b []byte
		b = append(b, lenEncStr("def")...)
		b = append(b, lenEncStr("")...)
		b = append(b, lenEncStr("")...)
		b = append(b, lenEncStr("")...)
		b = append(b, lenEncStr(name)...)
		b = append(b, lenEncStr(name)...)
		b = append(b, 0x0c)             // length of fixed fields
		b = append(b, 0x2d, 0x00)       // charset utf8mb4
		b = append(b, 0xff, 0, 0, 0)    // column length
		b = append(b, fieldType)        // field type
		b = append(b, 0x00, 0x00)       // flags
		b = append(b, 0x00, 0x00, 0x00) // decimals + filler
		return b
	}
	okPkt := []byte{0x00, 0x00, 0x00, 0x02, 0x00, 0x00, 0x00}
	eofPkt := []byte{0xfe, 0x00, 0x00, 0x02, 0x00}

	// Initial Handshake v10.
	var hs []byte
	hs = append(hs, 0x0a)
	hs = append(hs, []byte("8.0.0\x00")...)
	hs = append(hs, 1, 0, 0, 0)            // connection id
	hs = append(hs, []byte("12345678")...) // auth plugin data part 1
	hs = append(hs, 0x00)                  // filler
	hs = append(hs, 0x09, 0x82)            // cap_low: LONG_PASSWORD|CONNECT_WITH_DB|PROTOCOL_41|SECURE_CONNECTION
	hs = append(hs, 0x2d)                  // charset utf8mb4
	hs = append(hs, 0x02, 0x00)            // status flags
	hs = append(hs, 0x08, 0x00)            // cap_high: PLUGIN_AUTH
	hs = append(hs, 21)                    // auth plugin data len
	hs = append(hs, make([]byte, 10)...)   // reserved
	hs = append(hs, []byte("123456789012\x00")...)
	hs = append(hs, []byte("mysql_native_password\x00")...)
	if err := writePkt(0, hs); err != nil {
		return
	}
	// HandshakeResponse41 -> OK.
	if _, _, err := readPkt(); err != nil {
		return
	}
	if err := writePkt(2, okPkt); err != nil {
		return
	}

	type stmtInfo struct {
		sql     string
		cols    []byte
		colName []string
	}
	stmts := map[uint32]stmtInfo{}
	var nextStmt uint32 = 1
	hasLogCalls := 0

	const (
		mysqlTypeLong   = 0x03
		mysqlTypeString = 0xfe
		mysqlTypeBlob   = 0xfc
	)

	appendPkt := func(dst []byte, seq byte, payload []byte) []byte {
		dst = append(dst, byte(len(payload)), byte(len(payload)>>8), byte(len(payload)>>16), seq)
		return append(dst, payload...)
	}

	for {
		seq, payload, err := readPkt()
		if err != nil || len(payload) == 0 {
			return
		}
		cmd := payload[0]
		switch cmd {
		case 0x01: // COM_QUIT
			return
		case 0x0e, 0x03: // COM_PING, COM_QUERY (SET/START TRANSACTION/COMMIT/ROLLBACK)
			if err := writePkt(seq+1, okPkt); err != nil {
				return
			}
		case 0x19: // COM_STMT_CLOSE
			// no response
		case 0x16: // COM_STMT_PREPARE
			query := string(payload[1:])
			id := nextStmt
			nextStmt++
			numParams := uint16(strings.Count(query, "?"))
			var cols []byte
			var names []string
			switch {
			case strings.Contains(query, "table_name,engine"):
				cols, names = []byte{mysqlTypeString, mysqlTypeString}, []string{"table_name", "engine"}
			case strings.Contains(query, "OCTET_LENGTH"):
				cols, names = []byte{mysqlTypeLong, mysqlTypeLong, mysqlTypeString}, []string{"seq", "w", "appended_at"}
			case strings.Contains(query, "position,node"):
				cols, names = []byte{mysqlTypeLong, mysqlTypeBlob}, []string{"position", "node"}
			case strings.Contains(query, "SELECT witness_id,checkpoint_size,attempts,witness"):
				cols = []byte{mysqlTypeString, mysqlTypeString, mysqlTypeLong, mysqlTypeBlob}
				names = []string{"witness_id", "checkpoint_size", "attempts", "witness"}
			case strings.Contains(query, "SELECT witness_id,attempts,witness"):
				cols = []byte{mysqlTypeString, mysqlTypeLong, mysqlTypeBlob}
				names = []string{"witness_id", "attempts", "witness"}
			case strings.Contains(query, "SELECT 1 FROM"):
				cols, names = []byte{mysqlTypeLong}, []string{"one"}
			default:
				cols, names = []byte{mysqlTypeBlob}, []string{"v"}
			}
			stmts[id] = stmtInfo{sql: query, cols: cols, colName: names}
			resp := make([]byte, 12)
			resp[0] = 0x00
			binary.LittleEndian.PutUint32(resp[1:5], id)
			binary.LittleEndian.PutUint16(resp[5:7], uint16(len(cols)))
			binary.LittleEndian.PutUint16(resp[7:9], numParams)
			s := seq + 1
			if err := writePkt(s, resp); err != nil {
				return
			}
			s++
			if numParams > 0 {
				for range numParams {
					if err := writePkt(s, colDef("?", mysqlTypeString)); err != nil {
						return
					}
					s++
				}
				if err := writePkt(s, eofPkt); err != nil {
					return
				}
				s++
			}
			if len(cols) > 0 {
				for i, ft := range cols {
					if err := writePkt(s, colDef(names[i], ft)); err != nil {
						return
					}
					s++
				}
				if err := writePkt(s, eofPkt); err != nil {
					return
				}
			}
		case 0x17: // COM_STMT_EXECUTE
			if len(payload) < 5 {
				return
			}
			id := binary.LittleEndian.Uint32(payload[1:5])
			st := stmts[id]
			s := seq + 1
			var out []byte
			out = appendPkt(out, s, []byte{byte(len(st.cols))})
			s++
			for i, ft := range st.cols {
				out = appendPkt(out, s, colDef(st.colName[i], ft))
				s++
			}
			out = appendPkt(out, s, eofPkt)
			s++
			appendBinRow := func(vals ...[]byte) {
				nullBytes := (len(st.cols) + 7 + 2) / 8
				row := make([]byte, 1+nullBytes)
				for _, v := range vals {
					row = append(row, v...)
				}
				out = appendPkt(out, s, row)
				s++
			}
			closeAfter := false
			switch {
			case strings.Contains(st.sql, "table_name=?"):
				hasLogCalls++
				if hasLogCalls == 1 {
					appendBinRow(lenEncStr("cll_meta"))
				}
			case strings.Contains(st.sql, "SELECT 1 FROM"):
				var one [4]byte
				binary.LittleEndian.PutUint32(one[:], 1)
				appendBinRow(one[:])
			case strings.Contains(st.sql, "table_name,engine"):
				for _, tbl := range []string{"cll_meta", "cll_entries", "cll_nodes", "cll_witnesses"} {
					appendBinRow(lenEncStr(tbl), lenEncStr("InnoDB"))
				}
			case strings.Contains(st.sql, "SELECT log_id FROM"):
				appendBinRow(lenEncStr(logID))
			case strings.Contains(st.sql, "SELECT state FROM"):
				appendBinRow(lenEncStr(string(emptyMeta)))
			case strings.Contains(st.sql, "SELECT witness_id,attempts,witness"):
				var att [4]byte
				binary.LittleEndian.PutUint32(att[:], attempts)
				appendBinRow(lenEncStr(witnessID), att[:], lenEncStr(string(witnessJSON)))
				atomic.AddInt64(getWitnessCount, 1)
				closeAfter = true
			}
			out = appendPkt(out, s, eofPkt)
			// Write the entire result set (header + rows + EOF) in one single
			// write so go-sql-driver/mysql buffers the whole response in one
			// read syscall before COM_STMT_CLOSE runs. On the GetWitness query,
			// closing with FIN right after this single write guarantees the
			// server recv buffer is empty (clean FIN, never RST during reads),
			// then COM_STMT_CLOSE hits the closed peer socket and draws a RST
			// before Target.Close writes COM_QUIT.
			if _, err := conn.Write(out); err != nil {
				return
			}
			if closeAfter {
				return
			}
		}
	}
}

func TestPinInternalDealReconcileResultReaders(t *testing.T) {
	dir := t.TempDir()
	missingPath := filepath.Join(dir, "missing.json")
	badJSONPath := filepath.Join(dir, "bad.json")
	require.NoError(t, os.WriteFile(badJSONPath, []byte(`{not json`), 0o600))

	emptyClaimsPath := filepath.Join(dir, "empty-claims.json")
	require.NoError(t, os.WriteFile(emptyClaimsPath, []byte(`{"result_version":"0","claims":[]}`), 0o600))

	wrongContractPath := filepath.Join(dir, "wrong-contract.json")
	require.NoError(t, os.WriteFile(wrongContractPath, []byte(`{
		"result_version":"0",
		"claims":[{"id":"c1","contract_ref":"other/contract","reconcile":{"peer":"p1","period":{"kind":"month","start":"2026-10-01"}}}]
	}`), 0o600))

	mismatchedPeerPath := filepath.Join(dir, "mismatched-peer.json")
	require.NoError(t, os.WriteFile(mismatchedPeerPath, []byte(`{
		"result_version":"0",
		"claims":[
			{"id":"c1","contract_ref":"`+evidencebook.DealReconcileContractRef+`","reconcile":{"peer":"p1","period":{"kind":"month","start":"2026-10-01"}}},
			{"id":"c2","contract_ref":"`+evidencebook.DealReconcileContractRef+`","reconcile":{"peer":"p2","period":{"kind":"month","start":"2026-10-01"}}}
		]
	}`), 0o600))

	newCmd := func() (*cobra.Command, *bytes.Buffer) {
		var buf bytes.Buffer
		cmd := &cobra.Command{}
		cmd.SetContext(t.Context())
		cmd.SetOut(&buf)
		return cmd, &buf
	}

	cases := []struct {
		name           string
		path           string
		wantErrContain string
		wantDetail     string
	}{
		{"missing file", missingPath, "missing.json", ""},
		{"malformed JSON", badJSONPath, "", ""},
		{"empty claims", emptyClaimsPath, "the Result holds no reconcile claims", "the Result holds no reconcile claims"},
		{"wrong contract ref", wrongContractPath, "claim c1 is not under " + evidencebook.DealReconcileContractRef, "claim c1 is not under " + evidencebook.DealReconcileContractRef},
		{"mismatched peer or period", mismatchedPeerPath, "the claims name different peers or periods", "the claims name different peers or periods"},
	}

	keyA := strings.Repeat("a", 64) + ":" + strings.Repeat("b", 64)
	keyB := strings.Repeat("c", 64) + ":" + strings.Repeat("d", 64)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmdF, bufF := newCmd()
			errF := checkTermsFiles(cmdF, tc.path, []string{"copy1", "copy2"}, []string{keyA, keyB})
			require.Error(t, errF)

			cmdR, bufR := newCmd()
			errR := (&dealSession{}).checkTermsResult(cmdR, "deal-1", "", nil, tc.path, "")
			require.Error(t, errR)

			assert.Equal(t, errF.Error(), errR.Error(), "error wording must match between checkTermsFiles and checkTermsResult")
			if tc.wantErrContain != "" {
				assert.Contains(t, errF.Error(), tc.wantErrContain)
			}
			if tc.wantDetail != "" {
				var outF, outR map[string]any
				require.NoError(t, json.Unmarshal(bufF.Bytes(), &outF))
				require.NoError(t, json.Unmarshal(bufR.Bytes(), &outR))
				assert.Equal(t, termsCheckDiffers, outF["check"])
				assert.Equal(t, termsCheckDiffers, outR["check"])
				assert.Equal(t, tc.wantDetail, outF["detail"])
				assert.Equal(t, tc.wantDetail, outR["detail"])
			}
		})
	}

	t.Run("success and cannot_reproduce across checkTermsFiles and checkTermsResult", func(t *testing.T) {
		a := adjudicate(t, received, received)
		buyerFile := discloseTo(t, a.pair.id, "the seller")

		// Success (termsCheckEqual) on both checkTermsFiles and checkTermsResult.
		outF, errF := asAdjudicator(t, a.args()...)
		require.NoError(t, errF, outF)
		assert.Equal(t, termsCheckEqual, outF["check"])
		assert.Contains(t, outF["detail"], "the Result is the recompute of ")

		party(t, a.pair.buyer.config)
		outR, errR := runTermsCheck(t, a.pair.id, a.pair.response, a.result, "--openings", a.pair.sellerFile)
		require.NoError(t, errR, outR)
		assert.Equal(t, termsCheckEqual, outR["check"])
		assert.Contains(t, outR["detail"], "the Result is the recompute of ")

		// Cannot reproduce (termsCheckCannotReproduce) on both checkTermsFiles and checkTermsResult.
		outF, errF = asAdjudicator(t, "--check", a.result, "--copy", a.buyerFile, "--party-key", a.buyerKeys)
		require.ErrorIs(t, errF, cli.ErrInput)
		assert.Contains(t, errF.Error(), "cannot reproduce the Result's inputs: ")
		assert.Equal(t, termsCheckCannotReproduce, outF["check"])

		sellerResponse := recordedCopy(t, a.pair.seller, a.pair.buyer, a.pair.id)
		outR, errR = runTermsCheck(t, a.pair.id, sellerResponse, a.result, "--openings", buyerFile)
		require.ErrorIs(t, errR, cli.ErrInput)
		assert.Contains(t, errR.Error(), "cannot reproduce the Result's inputs: ")
		assert.Equal(t, termsCheckCannotReproduce, outR["check"])
	})
}

func TestPinInternalDealProofFileWriters(t *testing.T) {
	t.Run("v0CheckpointProof writes newline-terminated JSON, allows idempotent rerun, refuses non-proof overwrite", func(t *testing.T) {
		f := newV0WitnessFixture(t, time.Date(2026, 10, 4, 9, 5, 0, 0, time.UTC))
		copyPath, proofPath, _ := f.copyAndProof(t, "pin-v0")
		wrote, err := os.ReadFile(proofPath)
		require.NoError(t, err)
		assert.True(t, bytes.HasSuffix(wrote, []byte("\n")))

		// Idempotent re-run onto the same path succeeds with identical bytes.
		dealRun(t, "checkpoint", "proof", "--deal", f.dealID, "--copy", copyPath, "--out", proofPath)
		again, err := os.ReadFile(proofPath)
		require.NoError(t, err)
		assert.Equal(t, wrote, again)

		// Existing non-proof file is refused with the exact error wording.
		nonProof := filepath.Join(t.TempDir(), "not-a-proof.txt")
		require.NoError(t, os.WriteFile(nonProof, []byte("precious user file\n"), 0o600))
		_, err = invoke(t, "", "--profile", "deal", "deal", "checkpoint", "proof", "--deal", f.dealID, "--copy", copyPath, "--out", nonProof)
		require.ErrorIs(t, err, cli.ErrInput)
		assert.Contains(t, err.Error(), "--out "+nonProof+" exists and is not a proof file: choose another --out")
	})

	t.Run("v1CheckpointProof writes newline-terminated JSON, allows idempotent rerun, refuses non-proof overwrite", func(t *testing.T) {
		public, key, err := ed25519.GenerateKey(rand.Reader)
		require.NoError(t, err)
		endpoint, _ := countingWitness(t)
		dealFixture(t)
		h := agreedBoth(t, offerTo)
		h.buyer.act(t)
		p, err := cli.LoadProfile("deal")
		require.NoError(t, err)
		p.Checkpoint.Endpoint, p.Checkpoint.PublicKey = endpoint, hex.EncodeToString(public)
		require.NoError(t, cli.SaveProfile(p, true))
		clockAt(t, cli.Clock().Add(time.Hour))
		require.Equal(t, "ticked", dealRun(t, "tick")["state"])
		witnessLastStamp(t, endpoint, key, cli.Clock().UTC().Truncate(time.Second))

		dir := t.TempDir()
		copyPath := filepath.Join(dir, "copy.json")
		proofPath := filepath.Join(dir, "proof.json")
		dealRun(t, "report", "--deal", h.dealID, "--bundle", copyPath)
		dealRun(t, "checkpoint", "proof", "--deal", h.dealID, "--copy", copyPath, "--out", proofPath)
		wrote, err := os.ReadFile(proofPath)
		require.NoError(t, err)
		assert.True(t, bytes.HasSuffix(wrote, []byte("\n")))

		// Idempotent re-run onto the same path succeeds with identical bytes.
		dealRun(t, "checkpoint", "proof", "--deal", h.dealID, "--copy", copyPath, "--out", proofPath)
		again, err := os.ReadFile(proofPath)
		require.NoError(t, err)
		assert.Equal(t, wrote, again)

		// Existing non-proof file is refused with the exact error wording.
		nonProof := filepath.Join(dir, "not-a-proof.txt")
		require.NoError(t, os.WriteFile(nonProof, []byte("precious user file\n"), 0o600))
		_, err = invoke(t, "", "--profile", "deal", "deal", "checkpoint", "proof", "--deal", h.dealID, "--copy", copyPath, "--out", nonProof)
		require.ErrorIs(t, err, cli.ErrInput)
		assert.Contains(t, err.Error(), "--out "+nonProof+" exists and is not a proof file: choose another --out")
	})
}

func TestPinInternalDealSHA256HelpersAndPackDigest(t *testing.T) {
	t.Run("gateSHA256Hex and emailDigest match sha256.Sum256 hex across inputs", func(t *testing.T) {
		inputs := [][]byte{nil, {}, []byte("hello"), []byte("café 🚀"), {0x00, 0xff, 0x01, 0xfe}}
		for _, in := range inputs {
			sum := sha256.Sum256(in)
			want := hex.EncodeToString(sum[:])
			assert.Equal(t, want, gateSHA256Hex(in))
			assert.Equal(t, want, emailDigest(in))
		}
	})

	t.Run("packActionDigest, pack withdraw, and pack deny seal exact SHA-256 digests", func(t *testing.T) {
		req := map[string]any{"pack_id": "asg/admission_retail/1.0.0", "note": "café 🚀"}
		gotDigest, body, err := packActionDigest(packActionApprove, req)
		require.NoError(t, err)
		bodySum := sha256.Sum256(body)
		wantActionDigest := cli.CheckActionDigest(packActionApprove, "sha256:"+hex.EncodeToString(bodySum[:]), []string{packActionApprove}, "", "", body)
		assert.Equal(t, wantActionDigest, gotDigest)

		newV1Side(t)
		keys := pinApprover(t)
		out, err := approveRetail(t, keys, "allow")
		require.NoError(t, err, out)
		var res map[string]any
		require.NoError(t, json.Unmarshal([]byte(out), &res))
		id := res["approval"].(string)

		w := dealRun(t, "pack", "withdraw", "--pack", retailPackPath(t))
		assert.Equal(t, id, w["withdrawn"])
		withdrawalID := w["withdrawal"].(string)
		require.NotEmpty(t, withdrawalID)

		d := dealRun(t, "pack", "deny", "--domain", "pin-shop.example")
		deniedID := d["denied"].(string)
		require.NotEmpty(t, deniedID)

		wantWithdrawSum := sha256.Sum256([]byte(packActionWithdraw + "\x00" + id))
		wantWithdrawHex := hex.EncodeToString(wantWithdrawSum[:])
		wantDenySum := sha256.Sum256([]byte(packActionDeny + "\x00domain:pin-shop.example"))
		wantDenyHex := hex.EncodeToString(wantDenySum[:])

		withSession(t, func(s *dealSession) {
			ctx := t.Context()
			checker, err := s.packChecker(ctx)
			require.NoError(t, err)

			wRec, err := checker.Log.Get(ctx, withdrawalID)
			require.NoError(t, err)
			wCap, err := emit.DecodePayload(wRec.Capsule)
			require.NoError(t, err)
			assert.True(t, strings.HasPrefix(wCap["action_id"].(string), "check-action-record/v0:"+wantWithdrawHex[:16]+":"),
				"withdraw action_id = %q, want digest prefix %s", wCap["action_id"], wantWithdrawHex[:16])

			dRec, err := checker.Log.Get(ctx, deniedID)
			require.NoError(t, err)
			dCap, err := emit.DecodePayload(dRec.Capsule)
			require.NoError(t, err)
			assert.True(t, strings.HasPrefix(dCap["action_id"].(string), "check-action-record/v0:"+wantDenyHex[:16]+":"),
				"deny action_id = %q, want digest prefix %s", dCap["action_id"], wantDenyHex[:16])
		})
	})
}

func TestPinInternalDealCadenceHexListDecoders(t *testing.T) {
	validHex := "000102030405060708090a0b0c0d0e0f"
	upperHex := "AABBCCDD"

	t.Run("parseProofJSON decodes valid empty non-slice non-string and rejects bad hex", func(t *testing.T) {
		p, err := parseProofJSON(map[string]interface{}{
			"kind":        "inclusion",
			"v":           json.Number("1"),
			"size":        json.Number("3"),
			"leaf_index":  json.Number("0"),
			"witness":     []interface{}{validHex, upperHex},
			"peaks_left":  []interface{}{},
			"peaks_right": []interface{}{123}, // non-string element coerced to "" -> non-nil empty []byte{}
		})
		require.NoError(t, err)
		assert.Equal(t, "inclusion", p.Kind)
		require.Len(t, p.Witness, 2)
		assert.Equal(t, []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}, p.Witness[0])
		assert.Equal(t, []byte{0xaa, 0xbb, 0xcc, 0xdd}, p.Witness[1])
		assert.NotNil(t, p.PeaksLeft)
		assert.Equal(t, [][]byte{}, p.PeaksLeft)
		require.Len(t, p.PeaksRight, 1)
		assert.NotNil(t, p.PeaksRight[0])
		assert.Equal(t, []byte{}, p.PeaksRight[0])

		// Missing / non-slice hash fields yield non-nil empty slices without error.
		p2, err := parseProofJSON(map[string]interface{}{
			"kind":       "inclusion",
			"v":          json.Number("1"),
			"size":       json.Number("1"),
			"leaf_index": json.Number("0"),
			"witness":    "not-a-slice",
		})
		require.NoError(t, err)
		assert.NotNil(t, p2.Witness)
		assert.Equal(t, [][]byte{}, p2.Witness)
		assert.NotNil(t, p2.PeaksLeft)
		assert.Equal(t, [][]byte{}, p2.PeaksLeft)
		assert.NotNil(t, p2.PeaksRight)
		assert.Equal(t, [][]byte{}, p2.PeaksRight)

		// Odd-length or invalid hex fails with error.
		_, err = parseProofJSON(map[string]interface{}{
			"v": json.Number("1"), "size": json.Number("1"), "leaf_index": json.Number("0"),
			"witness": []interface{}{"abc"},
		})
		require.Error(t, err)

		_, err = parseProofJSON(map[string]interface{}{
			"v": json.Number("1"), "size": json.Number("1"), "leaf_index": json.Number("0"),
			"peaks_left": []interface{}{"zzzz"},
		})
		require.Error(t, err)
	})

	t.Run("parseConsistencyJSON decodes valid empty non-slice non-string and rejects bad hex", func(t *testing.T) {
		p, err := parseConsistencyJSON(map[string]interface{}{
			"kind":      "consistency",
			"v":         json.Number("1"),
			"old_size":  json.Number("1"),
			"new_size":  json.Number("3"),
			"witness":   []interface{}{[]interface{}{validHex, upperHex}},
			"old_peaks": []interface{}{},
			"new_peaks": []interface{}{123},
		})
		require.NoError(t, err)
		assert.Equal(t, "consistency", p.Kind)
		require.Len(t, p.Witness, 1)
		require.Len(t, p.Witness[0], 2)
		assert.Equal(t, []byte{0xaa, 0xbb, 0xcc, 0xdd}, p.Witness[0][1])
		assert.NotNil(t, p.OldPeaks)
		assert.Equal(t, [][]byte{}, p.OldPeaks)
		require.Len(t, p.NewPeaks, 1)
		assert.NotNil(t, p.NewPeaks[0])
		assert.Equal(t, []byte{}, p.NewPeaks[0])

		p2, err := parseConsistencyJSON(map[string]interface{}{
			"v": json.Number("1"), "old_size": json.Number("1"), "new_size": json.Number("1"),
			"witness": "not-a-slice",
		})
		require.NoError(t, err)
		assert.NotNil(t, p2.Witness)
		assert.Equal(t, [][][]byte{}, p2.Witness)
		assert.NotNil(t, p2.OldPeaks)
		assert.Equal(t, [][]byte{}, p2.OldPeaks)
		assert.NotNil(t, p2.NewPeaks)
		assert.Equal(t, [][]byte{}, p2.NewPeaks)

		_, err = parseConsistencyJSON(map[string]interface{}{
			"v": json.Number("1"), "old_size": json.Number("1"), "new_size": json.Number("2"),
			"witness": []interface{}{[]interface{}{"abc"}},
		})
		require.Error(t, err)

		_, err = parseConsistencyJSON(map[string]interface{}{
			"v": json.Number("1"), "old_size": json.Number("1"), "new_size": json.Number("2"),
			"old_peaks": []interface{}{"zzzz"},
		})
		require.Error(t, err)
	})
}

func TestPinInternalDealSliceMembershipCallers(t *testing.T) {
	t.Run("deal node records returns empty slice for absent book without creating it", func(t *testing.T) {
		dealFixture(t)
		_, err := nodeAppend(t, "--book", "goose/node", "--type", "goose_joined", "--statement", writeJSON(t, `{"node":"n1"}`))
		require.NoError(t, err)

		// Existing book returns its record; absent book returns empty list.
		recs := nodeRecords(t, "--book", "goose/node")
		require.Len(t, recs, 1)

		absent := nodeRecords(t, "--book", "goose/absent")
		assert.Empty(t, absent)
	})

	t.Run("deal narration distinguishes allowed vs newly-allowed actions on intent update", func(t *testing.T) {
		dealFixture(t)
		openPayOnly := strings.Replace(fawnOpen, `"allowed":["pay","share_contact"]`, `"allowed":["pay"]`, 1)
		id := dealRun(t, "open", "--input", writeJSON(t, openPayOnly))["deal_id"].(string)
		// Updating intent with an action not previously in allowed ("share_contact")
		// exercises the membership check in deal_narration.go.
		out := dealRun(t, "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"also allow sharing contact","allowed":["pay","share_contact"]}`))
		assert.NotEmpty(t, out["voice"])
	})
}

// Compile-time check that checkpoint.Record is used in TestPinInternalDealTickPendingAndNotYetWitnessed.
var _ checkpoint.Record
