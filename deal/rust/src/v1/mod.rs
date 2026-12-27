// SPDX-License-Identifier: Apache-2.0

//! The x-deal-v1 deal record profile (evidencebook#461,
//! `docs/design/461-deal-profile.md`), the Rust counterpart of the Go
//! package `dealprofile/xdealv1`, producing the same bytes and refusals: its
//! names, record types and bodies, a record's strict encoding and digest,
//! and the checks a record must pass. The normative text is
//! `dealprofile/x-deal-v1/PROFILE.md`; its schema is vendored here byte for
//! byte.
//!
//! v1 keeps v0's canonicalization, digest, keys and fingerprints, and v0's
//! body types for the journal and journey overlays. Like v0's module it
//! seals nothing: it returns bytes and verdicts.
//!
//! The CI differential check (`test/interop/deal-v1`) holds Go and this
//! module to the same results on random inputs. Where they still differ, it
//! is on input no checked record can carry, except the first case below,
//! which a report can carry:
//!
//! - a record text, a report pair, or a bundle extension, with a member named
//!   `"$serde_json::private::Number"` or `"$serde_json::private::RawValue"`,
//!   which serde_json would read as something else, is refused here at the
//!   canonicalization stage; Go reads it as written. This is a limitation of
//!   this crate: a report's free `report` text is the producer's own (Go's
//!   `BuildReport` copies it as given), so a report Go builds and verifies
//!   can carry such a member, and this crate refuses it;
//! - a record inside status, row or report books is read from a parsed
//!   value, so a member given twice there is not seen (every text entry
//!   point, [`decode`], [`check`] and [`verify_sent`], refuses it as Go
//!   does); a required list written `null`, a member the types do not name
//!   or a member name in another case is refused there, where Go's reader
//!   takes it.
//!
//! [`verify_book`] decodes the header as Go's typed `Header` does (each
//! member's Go type, null as the zero value), once both have refused a
//! member name the header's types do not have exactly (evidencebook#559).

mod authorization;
mod book;
mod book_links;
mod case_book;
mod check;
mod dispute_copy;
mod exact;
mod gotime;
#[cfg(feature = "shelf")]
mod holder;
mod names;
mod outside_word;
mod payment;
mod record;
mod report;
mod report_bundle;
mod report_verify;
mod sent;
#[cfg(feature = "shelf")]
mod shelf_status;
mod start;
mod status_rows;
mod status_value;
mod types;

pub use authorization::{
    check_authorizations, new_nonce, rules_unevaluated, ActAuthorization, STAGE_AUTHORIZATION,
};
pub use book::{book_pair, verify_book, BookRead, STAGE_BOOK};
#[cfg(feature = "shelf")]
pub use case_book::held_ruling;
pub use case_book::{case_log_id, CASE_LOG_PREFIX};
pub use check::{
    ask_signing_bytes, check, check_agreement, check_dispute, check_ruling, check_sealed, digest,
    distinct_asks, encode, match_ask, placement_of, profile_schema, record_digest, ref_to,
    rows_digest, AskMatch, Placement, SealContext, SharedAsk, STAGE_AGREEMENT, STAGE_RECORD,
};
pub use dispute_copy::{
    verify_dispute_copy, DisclosedCheckpoint, DisclosureYesBody, DisputePack, DisputeRead,
    DisputeReader, ManifestEntry, ReadinessRow, ReportReadiness, ROW_SET_MATCHED,
    ROW_SET_NOT_EVALUABLE, TYPE_DISCLOSURE_YES,
};
#[cfg(feature = "shelf")]
pub use holder::{
    ActGate, ActGateInput, CanActInput, ReceiveProfile, GATE_NO_LAYER, GATE_NO_PROOF,
    SENT_LOG_PREFIX,
};
pub use names::*;
pub use outside_word::{OutsideTie, OutsideWordBody};
pub use payment::{
    payment_check, PaymentInput, PAYMENT_FAIL, PAYMENT_PASS, REASON_AMOUNT, REASON_MISMATCH,
    REASON_NOT_AGREED, REASON_PENDING, REASON_SEVERAL_PAYMENTS, REASON_STATUS, REASON_UNJOINED,
    STAGE_PAYMENT,
};
pub use record::{decode, Body, Record};
pub use report::{
    build_report, report_payload, settled, Report, ReportBooks, ReportCheckpoint, ReportConflict,
    ReportCopy, ReportCounterpartLog, ReportFact, ReportLate, ReportLateDispute,
    ReportLateStatement, ReportLog, ReportNotCounted, ReportOtherAgreement, ReportReplacement,
    ReportRestsOn, ReportRow, ReportRuling, ReportSource, CHECK_FAILED, CHECK_NOT_RECOMPUTED,
    CHECK_NOT_RUN, CHECK_PASSED, CONFLICT_FIRST_RECEIVED, CONFLICT_NAMED, NOT_SET, PROOF_HELD,
    PROOF_NOT_YET, PROOF_NO_LAYER, REMEDY_NOT_COUNTED, ROWS_LISTED, ROWS_NOT_STARTED,
    ROWS_WITHHELD, SIDE_ADJUDICATOR,
};
pub use report_bundle::{
    verify_report_bundle, verify_words, verify_words_agreed, Opened, OpeningTexts, ReportBook,
    ReportBundle, ReportOpening, ReportReplacementBook,
};
pub use report_verify::{report_pair, verify_report, ReportRead, STAGE_REPORT};
pub use sent::{
    match_notice, pair, payment_rows, terms_leg, verify_sent, NoticePayment, OfferContext, Sent,
    SENT_SUFFIX, SETTLEMENT_MEMBER, SETTLEMENT_VERSION, STAGE_SENT,
};
#[cfg(feature = "shelf")]
pub use shelf_status::{
    book_entry, choose_counterparty_log, name_all_rulings, name_rulings, CounterpartyChoice,
    DealStatus, NamingError, OfferPair,
};
pub use start::{
    start, start_from_books, BookRecord, FirstAct, StartBooks, StartInput, StartResult,
    BY_ACCEPTOR_NAMED, BY_FIRST_ACT, BY_OFFERER_IN_TIME, STATE_AWAITING_AGREEMENT,
    STATE_NOT_STARTED, STATE_STARTED,
};
pub use status_rows::{row_inputs, RowBooks, TimedRecord};
pub use status_value::{
    build_status, resolve_row, returns_as_of, PaymentResult, StatusAdjud, StatusBooks,
    StatusDispute, StatusFirstAct, StatusNamed, StatusRecord, StatusRow, StatusRowDispute,
    StatusRowInput, StatusRuling, StatusSideTime, StatusStart, StatusStatement, StatusTime,
    StatusTimeOnly, StatusValue, ValueBand, OUTCOME_AGAINST_CLAIMANT, OUTCOME_FOR_CLAIMANT,
    OUTCOME_NO_FINDING, OUTCOME_OPEN, OUTCOME_WITHDRAWN,
};
pub use types::*;
