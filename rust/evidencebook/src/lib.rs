//! `evidencebook` -- evidence semantics over an embedded commitment history.
//!
//! The store is the crate `capsule-evidence-store` (capsule-evidence), which this
//! crate re-exports under the same paths: records, retention, disclosure,
//! index classes, request answers, reconcile/close and, with the feature
//! `shelf`, one subject key's books in one SQLite file. Store changes are made
//! there. This crate adds [`row_status`].
//!
//! **Deprecated.** No new features: for new code depend on `capsule-evidence-store`
//! (and `capsule-evidence`) instead. `row_status` has no replacement crate yet.
//!
//! The x-deal-v0 and x-deal-v1 deal record profiles are the crate
//! `evidencebook-deal` (evidencebook#1282), built on this one.

pub use capsule_evidence_store::*;

pub mod row_status;
