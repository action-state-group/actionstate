//! The shelf as this crate's users open it (feature `shelf`), on every
//! platform CI runs: on a host-held lock it takes none of its own, and off
//! unix it opens on no other, and it writes and reopens. Windows runs this (a host's Windows
//! nodes); the shelf's other tests are the store's, in capsule-evidence.
#![cfg(feature = "shelf")]

use capsule_evidence_artifact::sqlite::SqliteStore as ArtifactSqlite;
use capsule_evidence_artifact::Store as _;
use ed25519_dalek::SigningKey;
use evidencebook::record::EpistemicType;
use evidencebook::shelf::{BookEntry, HeldLock, Shelf, ShelfConfig, ShelfError};
use rusqlite::Connection;
use std::path::Path;
use std::sync::Arc;
use std::time::Duration;

struct Held(bool);

impl HeldLock for Held {
    fn held(&self) -> Result<(), String> {
        if self.0 {
            Ok(())
        } else {
            Err("not held".into())
        }
    }
}

fn open(path: &Path, held_lock: Option<Box<dyn HeldLock>>) -> Result<Shelf, ShelfError> {
    let signer = SigningKey::from_bytes(&[1; 32]);
    let conn = Connection::open(path).unwrap();
    let originals = ArtifactSqlite::new(conn, "test", [signer.verifying_key().to_bytes()]).unwrap();
    originals.init().unwrap();
    Shelf::open_sqlite(ShelfConfig {
        trusted_checkpoint_keys: Vec::new(),
        path: path.to_path_buf(),
        lock_path: None,
        held_lock,
        lock_timeout: Some(Duration::from_millis(200)),
        random: None,
        operator: "test-operator".into(),
        developer: String::new(),
        signer: Arc::new(signer),
        checkpoint_key: SigningKey::from_bytes(&[2; 32]),
        trusted_checkpoint_keys: Vec::new(),
        originals: Arc::new(originals),
        now: None,
        authenticated_indexes: None,
        correlation_members: vec![],
        receive: Default::default(),
    })
}

#[test]
fn a_shelf_on_a_host_held_lock_takes_none_of_its_own() {
    let dir = tempfile::tempdir().unwrap();
    let path = dir.path().join("shelf.db");
    let shelf = open(&path, Some(Box::new(Held(true)))).unwrap();
    assert!(!dir.path().join("shelf.db.lock").exists());
    // It writes and checkpoints, and reads the original back after a reopen.
    let book = shelf.open("deal/a").unwrap();
    let mut entry = BookEntry::new("observation", EpistemicType::ObservedEvent);
    entry.payloads = vec![b"one".to_vec()];
    let record = book.append(&entry).unwrap();
    book.checkpoint().unwrap();
    drop(book);
    shelf.release().unwrap();
    let shelf = open(&path, Some(Box::new(Held(true)))).unwrap();
    let book = shelf.open("deal/a").unwrap();
    assert_eq!(book.checkpoints().unwrap().len(), 1);
    let digest = record.header["payload_commitments"][0].as_str().unwrap();
    assert_eq!(
        book.resolve_payload(&record.record_id, digest).unwrap(),
        b"one"
    );
    drop(book);
    shelf.release().unwrap();
    assert!(matches!(
        open(&path, Some(Box::new(Held(false)))),
        Err(ShelfError::Invalid(_))
    ));
}

#[cfg(not(unix))]
#[test]
fn off_unix_the_shelf_takes_no_lock_of_its_own() {
    let dir = tempfile::tempdir().unwrap();
    assert!(matches!(
        open(&dir.path().join("shelf.db"), None),
        Err(ShelfError::Unsupported(_))
    ));
}
