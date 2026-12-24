// SPDX-License-Identifier: Apache-2.0
//! The `standard_history/1` card from `derive_card` (moved from
//! capsule-evidence's Rust store, evidencebook#1624): whole cards against the
//! octets Go's `store.DeriveStandardHistory` writes for the same inputs, the
//! window and counting rules, and the inputs that make no card.

use actionstate_deal::standard_history_card::{
    controller_class, derive_card, AsOf, Policy, Window,
};
use serde_json::{json, Value};

const EMPTY_CARD: &str = r#"{"anchor":"abababababababababababababababababababababababababababababababab","bands":[],"class_missing":{"count":0,"of":0},"controller_class":"person_declared","derivation":"standard_history/1","disputes":{"raised":{"by_forum":{"auto":0,"external":0,"network":0,"of":0,"rail":0},"by_outcome":{"against":0,"for":0,"no_finding":0,"of":0,"open":0,"split":0,"withdrawn":0},"of":0},"received":{"by_forum":{"auto":0,"external":0,"network":0,"of":0,"rail":0},"by_outcome":{"against":0,"for":0,"no_finding":0,"of":0,"open":0,"split":0,"withdrawn":0},"of":0}},"happened":{"no_record":0,"of":0,"receipt_only":0,"stamped_by_both":0},"holder_kind":"person","in_window":{"counted":0,"not_counted":0,"of":0},"outcomes":{"did_not_hold":0,"held":0,"of":0,"undecided":0},"policy":"cdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcd","roles":{"bought":0,"of":0,"provided":0},"since":"2026-09","window":{"all":true}}"#;
const BANDED_CARD: &str = r#"{"anchor":"abababababababababababababababababababababababababababababababab","bands":[{"currency":"BTC","decade":-8,"did_not_hold":0,"held":1,"of":1,"undecided":0},{"currency":"JPY","decade":3,"did_not_hold":0,"held":1,"of":1,"undecided":0},{"currency":"USD","decade":null,"did_not_hold":0,"held":0,"of":1,"undecided":1},{"currency":"USD","decade":2,"did_not_hold":1,"held":1,"of":2,"undecided":0}],"class_missing":{"count":4,"of":5},"controller_class":"person_declared","derivation":"standard_history/1","disputes":{"raised":{"by_forum":{"auto":0,"external":0,"network":0,"of":0,"rail":0},"by_outcome":{"against":0,"for":0,"no_finding":0,"of":0,"open":0,"split":0,"withdrawn":0},"of":0},"received":{"by_forum":{"auto":0,"external":0,"network":0,"of":0,"rail":0},"by_outcome":{"against":0,"for":0,"no_finding":0,"of":0,"open":0,"split":0,"withdrawn":0},"of":0}},"happened":{"no_record":5,"of":5,"receipt_only":0,"stamped_by_both":0},"holder_kind":"person","in_window":{"counted":5,"not_counted":0,"of":5},"outcomes":{"did_not_hold":1,"held":3,"of":5,"undecided":1},"policy":"cdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcd","roles":{"bought":5,"of":5,"provided":0},"since":"2026-09","window":{"all":true}}"#;

fn as_of() -> AsOf {
    AsOf {
        anchor: "ab".repeat(32),
        anchor_time: "2026-10-31T00:00:00Z".into(),
        first_checkpoint_time: "2026-09-30T08:00:00Z".into(),
        coverage_start_time: None,
    }
}

fn policy(window: Window) -> Policy {
    Policy {
        digest: "cd".repeat(32),
        window,
    }
}

fn deal() -> Value {
    json!({"deal": "d1", "agreed_at": "2026-10-06T09:09:00Z", "role": "bought",
        "amount": {"value": "55880", "assetCode": "USD", "assetScale": 2},
        "outcome": "held", "happened": "stamped_by_both", "disputes": []})
}

fn derive(deals: &[Value]) -> Result<Vec<u8>, String> {
    derive_card(
        "person",
        "person_declared",
        &as_of(),
        &policy(Window::All),
        deals,
    )
    .map_err(|e| e.to_string())
}

#[test]
fn a_card_is_the_one_go_derives() {
    let banded = |reference: &str, value: &str, code: &str, scale: u8, outcome: &str| {
        json!({"deal": reference, "agreed_at": "2026-10-06T09:09:00Z", "role": "bought",
            "amount": {"value": value, "assetCode": code, "assetScale": scale},
            "outcome": outcome, "happened": "no_record", "disputes": []})
    };
    let text = |deals: &[Value]| String::from_utf8(derive(deals).unwrap()).unwrap();
    // A second deal in d2's currency and decade, of a stated class.
    let mut known = banded("d5", "12345", "USD", 2, "held");
    known["counterparty_class"] = json!("business_agent");
    assert_eq!(text(&[]), EMPTY_CARD);
    assert_eq!(
        text(&[
            banded("d1", "0", "USD", 2, "undecided"),
            banded("d2", "55880", "USD", 2, "did_not_hold"),
            banded("d3", "1", "BTC", 8, "held"),
            banded("d4", "1500", "JPY", 0, "held"),
            known,
        ]),
        BANDED_CARD
    );
}

#[test]
fn the_window_runs_back_by_calendar_months_clamped_to_a_short_month() {
    // 2026-03-31 minus one month is 2026-02-28 (clamped): a deal on the 28th
    // is in the window, one on the 27th is not.
    let at = |day: &str| {
        json!({"deal": "d", "agreed_at": format!("2026-02-{day}T00:00:00Z"), "role": "bought",
        "amount": {"value": "0", "assetCode": "USD", "assetScale": 0},
        "outcome": "held", "happened": "no_record", "disputes": []})
    };
    let as_of = AsOf {
        anchor: "ab".repeat(32),
        anchor_time: "2026-03-31T00:00:00Z".into(),
        first_checkpoint_time: "2026-01-01T00:00:00Z".into(),
        coverage_start_time: None,
    };
    let card = |deals: &[Value]| -> Value {
        let octets = derive_card(
            "node",
            "node_declared",
            &as_of,
            &policy(Window::Months(1)),
            deals,
        )
        .unwrap();
        serde_json::from_slice(&octets).unwrap()
    };
    assert_eq!(card(&[at("28")])["in_window"]["of"], 1);
    assert_eq!(card(&[at("27")])["in_window"]["of"], 0);
    // A deal after the anchor is in no window.
    let later = json!({"deal": "d", "agreed_at": "2026-04-01T00:00:00Z", "role": "bought",
        "amount": {"value": "1", "assetCode": "USD", "assetScale": 0},
        "outcome": "held", "happened": "no_record", "disputes": []});
    assert_eq!(card(&[later])["in_window"]["of"], 0);
    // A window reaching before year 1 holds every deal.
    let huge = derive_card(
        "node",
        "node_declared",
        &as_of,
        &policy(Window::Months((1 << 53) - 1)),
        &[at("27")],
    )
    .unwrap();
    assert_eq!(
        serde_json::from_slice::<Value>(&huge).unwrap()["in_window"]["of"],
        1
    );
}

#[test]
fn a_shop_preauth_deal_is_in_the_window_and_not_counted() {
    let mut d = deal();
    d["counterparty_class"] = json!("shop_preauth");
    let card: Value = serde_json::from_slice(&derive(&[d, deal()]).unwrap()).unwrap();
    assert_eq!(
        card["in_window"],
        json!({"counted": 1, "not_counted": 1, "of": 2})
    );
    assert_eq!(card["class_missing"], json!({"count": 1, "of": 1}));
}

#[test]
fn inputs_that_make_no_card_are_refused() {
    let with = |member: &str, value: Value| {
        let mut d = deal();
        d[member] = value;
        d
    };
    let cases = [
        ("deal without a reference", with("deal", json!(""))),
        (
            "a time that is not IP 5.2",
            with("agreed_at", json!("2026-10-06")),
        ),
        (
            "an impossible date",
            with("agreed_at", json!("2026-02-30T00:00:00Z")),
        ),
        ("an unknown role", with("role", json!("sold"))),
        ("an unknown outcome", with("outcome", json!("won"))),
        ("an unknown happened", with("happened", json!("both"))),
        (
            "an unknown class",
            with("counterparty_class", json!("robot")),
        ),
        (
            "a bad asset code",
            with(
                "amount",
                json!({"value": "1", "assetCode": "usd", "assetScale": 0}),
            ),
        ),
        (
            "a leading zero",
            with(
                "amount",
                json!({"value": "01", "assetCode": "USD", "assetScale": 0}),
            ),
        ),
        (
            "a scale out of range",
            with(
                "amount",
                json!({"value": "1", "assetCode": "USD", "assetScale": 256}),
            ),
        ),
        (
            "disputes that are not an array",
            with("disputes", json!({})),
        ),
        (
            "a malformed dispute",
            with(
                "disputes",
                json!([{"side": "raised", "outcome": "open", "forum": "court"}]),
            ),
        ),
        ("not an object", json!("deal")),
    ];
    for (name, deal) in cases {
        assert!(derive(&[deal]).is_err(), "{name}");
    }
    let bad_window = |w| derive_card("person", "person_declared", &as_of(), &policy(w), &[]);
    assert!(bad_window(Window::Months(0)).is_err());
    assert!(bad_window(Window::Months(1 << 53)).is_err());
    let mut late = as_of();
    late.first_checkpoint_time = "soon".into();
    assert!(derive_card(
        "person",
        "person_declared",
        &late,
        &policy(Window::All),
        &[]
    )
    .is_err());
}

#[test]
fn a_caip_19_asset_is_a_currency() {
    let mut d = deal();
    d["amount"]["assetCode"] = json!("eip155:1/erc20:0xa0b86991c6218b36c1d19d4a2e9eb0ce3606eb48");
    assert!(derive(&[d.clone()]).is_ok());
    d["amount"]["assetCode"] = json!("eip155:1/erc20");
    assert!(derive(&[d]).is_err());
}

#[test]
fn a_holder_kind_is_person_or_node() {
    assert_eq!(controller_class("person").unwrap(), "person_declared");
    assert_eq!(controller_class("node").unwrap(), "node_declared");
    assert!(controller_class("robot").is_err());
}

// The card checks (`standard_history_check`): Go's verdicts on the shared
// cards, and the staple entry point.

use actionstate_deal::standard_history_check::{
    card_checker, check_card, check_staple, CardCheckError,
};
use capsule_evidence_store::staple::{check_staple_with, CardState, CardVerdict, StapleCheck};
use ed25519_dalek::SigningKey;
use evidence_request::envelope::{parse_reply, sign, Binding, EnvelopeParts, Reply};

/// The first property row a refusal reports as failed.
fn refused(result: &Result<StapleCheck, CardCheckError>) -> Option<&str> {
    match result {
        Err(CardCheckError::CardRefused { properties }) => properties
            .iter()
            .find(|p| p.status == "FAIL")
            .map(|p| p.name.as_str()),
        _ => None,
    }
}

fn read(path: &str) -> Vec<Value> {
    let path = format!("{}/../../testdata/{path}", env!("CARGO_MANIFEST_DIR"));
    serde_json::from_slice(&std::fs::read(&path).expect(&path)).expect("JSON")
}

fn text<'a>(v: &'a Value, member: &str) -> &'a str {
    v[member]
        .as_str()
        .unwrap_or_else(|| panic!("{member}: {v}"))
}

fn named<'a>(vectors: &'a [Value], name: &str) -> &'a Value {
    vectors
        .iter()
        .find(|v| v["name"] == name)
        .unwrap_or_else(|| panic!("no vector {name}"))
}

#[test]
fn every_shared_card_has_gos_properties() {
    let cases = read("staple/card-check.json");
    let mut verdicts = [0, 0];
    for c in &cases {
        let card = text(c, "card");
        let got = check_card(text(c, "derivation"), card.as_bytes()).expect("a /1 or /3 card");
        assert_eq!(got.pass(), c["accept"] == true, "{}", c["name"]);
        verdicts[usize::from(got.pass())] += 1;
        // The one difference: a card with a reserved member name is not read,
        // so it fails every property.
        let not_read = text(c, "name").ends_with(" a count that is an object");
        let status = |ok: bool| if ok { "PASS" } else { "FAIL" };
        let properties = [
            ("card_form", status(got.card_form)),
            ("counts_integral", status(got.counts_integral)),
            ("denominator", got.denominator.map_or("NOT_CHECKED", status)),
        ];
        for (name, got) in properties {
            let want = match (not_read, name) {
                (false, _) => text(c, name),
                (true, "denominator") => "NOT_CHECKED",
                (true, _) => "FAIL",
            };
            assert_eq!(got, want, "{}: {name}", c["name"]);
        }
    }
    assert!(verdicts[0] > 100 && verdicts[1] > 10, "{verdicts:?}");
}

#[test]
fn an_overflowing_number_fails_the_counts_and_not_the_form() {
    let cases = read("staple/card-check.json");
    let card = cases.iter().find(|c| c["accept"] == true).expect("a card");
    let parsed: Value = serde_json::from_str(text(card, "card")).unwrap();
    let window = format!(r#""window":{}"#, parsed["window"]);
    for months in ["1e400", "-1e400"] {
        let bad =
            text(card, "card").replacen(&window, &format!(r#""window":{{"months":{months}}}"#), 1);
        assert_ne!(bad, text(card, "card"));
        let got = check_card(text(card, "derivation"), bad.as_bytes()).unwrap();
        // As Go's CheckAs: either sign reads as +infinity.
        assert!(got.card_form && !got.counts_integral, "{months}: {got:?}");
    }
}

#[test]
fn a_card_nested_past_the_json_reader_is_refused() {
    let cases = read("staple/card-check.json");
    let card = cases.iter().find(|c| c["accept"] == true).expect("a card");
    let parsed: Value = serde_json::from_str(text(card, "card")).unwrap();
    let window = format!(r#""window":{}"#, parsed["window"]);
    for depth in [126, 127, 128] {
        let nested = format!(r#""window":{}0{}"#, "[".repeat(depth), "]".repeat(depth));
        let bad = text(card, "card").replacen(&window, &nested, 1);
        assert_ne!(bad, text(card, "card"));
        let got = check_card(text(card, "derivation"), bad.as_bytes()).unwrap();
        assert!(!got.pass() && !got.card_form, "{depth}: {got:?}");
    }
}

#[test]
fn another_token_is_no_verdict() {
    for token in ["standard_history/10", "history_card/1", ""] {
        assert_eq!(check_card(token, b"{}"), None, "{token}");
    }
}

/// Every signed vector the store reads: the entry point gives the store's
/// result for any other derivation, and for a `/1` or `/3` card the store,
/// which has no checker of its own, never passes it, while the entry point
/// passes a card that holds with its three property rows and refuses the rest.
#[test]
fn the_entry_point_agrees_with_the_store_on_the_signed_vectors() {
    for file in [
        "staple/staples.json",
        "staple/staple-3.json",
        "history-card-2/staples.json",
    ] {
        for v in read(file) {
            let (request, reply) = (text(&v, "request"), text(&v, "reply"));
            let (request, reply, holder) =
                (request.as_bytes(), reply.as_bytes(), text(&v, "holder"));
            let ours = check_staple(request, reply, holder);
            let store = capsule_evidence_store::staple::check_staple(request, reply, holder);
            let name = format!("{file}: {}", v["name"]);
            if v["members_only"] == true {
                // The value is malformed; the store, with no checker, passes
                // no such card either.
                assert_eq!(store, Err(CardCheckError::NoCardChecker), "{name}");
                assert_eq!(refused(&ours), Some("card_form"), "{name}: {ours:?}");
                continue;
            }
            assert_eq!(ours.is_ok(), v["pass"] == true, "{name}: {ours:?}");
            // Another derivation's result, error or not, is the store's
            // unchanged; the request names the derivation.
            let asked: Value = serde_json::from_str(text(&v, "request")).unwrap();
            let token = asked["derivation"].as_str().unwrap_or_default();
            if token != "standard_history/1" && token != "standard_history/3" {
                assert_eq!(ours, store, "{name}");
                continue;
            }
            match (ours, store) {
                (Ok(mut ours), Err(CardCheckError::NoCardChecker)) => {
                    // The checker adds the card's rows; everything else is
                    // what the store reads from the staple.
                    assert_eq!(ours.properties.len(), 3, "{name}");
                    let accept_all = |_: &str, _: &[u8]| {
                        Ok(CardVerdict {
                            state: CardState::Accept,
                            properties: Vec::new(),
                        })
                    };
                    let bare =
                        check_staple_with(request, reply, holder, Some(&accept_all)).expect(&name);
                    ours.properties.clear();
                    assert_eq!(ours, bare, "{name}");
                }
                // The card is refused by its rows, as the store has no checker.
                (Err(CardCheckError::CardRefused { .. }), Err(CardCheckError::NoCardChecker)) => {}
                // A staple the store's own checks refuse is refused alike.
                (Err(CardCheckError::Staple(ours)), Err(CardCheckError::Staple(store))) => {
                    assert_eq!(ours, store, "{name}")
                }
                (ours, store) => panic!("{name}: {ours:?} and {store:?}"),
            }
        }
    }
}

/// The staple of `vector` with `card` in place of its card, signed again by a
/// holder of this test's own: (request, reply, holder).
fn resigned(vector: &Value, card: &[u8]) -> (Vec<u8>, Vec<u8>, String) {
    let request = text(vector, "request").as_bytes().to_vec();
    let Ok(Reply::Envelope(e)) = parse_reply(text(vector, "reply").as_bytes(), Binding::Json)
    else {
        panic!("not an envelope")
    };
    let holder = SigningKey::from_bytes(&[7; 32]);
    let parts = EnvelopeParts {
        subject: e.subject,
        derivation: e.derivation,
        anchor: e.anchor,
        artifact: card.to_vec(),
        verification: e
            .verification
            .iter()
            .map(|v| v.kind.clone())
            .zip(e.verification_content)
            .collect(),
        issued_at: e.issued_at,
    };
    let reply = sign(&request, parts, &holder)
        .expect("sign")
        .encode(Binding::Json);
    (
        request,
        reply,
        hex::encode(holder.verifying_key().to_bytes()),
    )
}

/// The card a signed vector carries, as text.
fn card_of(vector: &Value) -> String {
    let checked = check_staple(
        text(vector, "request").as_bytes(),
        text(vector, "reply").as_bytes(),
        text(vector, "holder"),
    )
    .expect("a passing vector");
    String::from_utf8(checked.artifact).unwrap()
}

#[test]
fn a_signed_card_with_a_malformed_value_is_refused() {
    let one = read("staple/staples.json");
    let three = read("staple/staple-3.json");
    for vector in [
        named(&one, "standard_history/1"),
        named(&three, "standard_history/3"),
    ] {
        let card = card_of(vector);
        let parsed: Value = serde_json::from_str(&card).unwrap();
        let window = format!(r#""window":{}"#, parsed["window"]);
        let deep =
            |levels: usize| format!(r#""window":{}0{}"#, "[".repeat(levels), "]".repeat(levels));
        let check = |card: &str| {
            let (request, reply, holder) = resigned(vector, card.as_bytes());
            check_staple(&request, &reply, &holder)
        };
        assert_eq!(
            check(&card).expect("the card as it was").properties.len(),
            3
        );
        let count = format!(
            r#""class_missing":{{"count":{}"#,
            parsed["class_missing"]["count"]
        );
        for (from, to, property) in [
            (
                r#""holder_kind":"person""#,
                r#""holder_kind":"robot""#.to_string(),
                "card_form",
            ),
            (
                r#""window":{"#,
                r#""window":{"extra":1,"#.to_string(),
                "card_form",
            ),
            (
                count.as_str(),
                r#""class_missing":{"count":-1"#.to_string(),
                "counts_integral",
            ),
            (
                count.as_str(),
                r#""class_missing":{"count":1000"#.to_string(),
                "denominator",
            ),
        ] {
            let bad = card.replacen(from, &to, 1);
            assert_ne!(bad, card, "{from} is not in {card}");
            let got = check(&bad);
            assert_eq!(refused(&got), Some(property), "{to}: {got:?}");
        }
        // The store reads the reserved member as any other, escaped or not.
        for key in [
            r#"$serde_json::private::Number"#,
            r#"\u0024serde_json::private::Number"#,
        ] {
            let object = format!(
                r#""class_missing":{{"count":{{"{key}":"{}"}}"#,
                parsed["class_missing"]["count"]
            );
            let bad = card.replacen(&count, &object, 1);
            let got = check(&bad);
            assert_eq!(refused(&got), Some("card_form"), "{key}: {got:?}");
        }
        // Bytes that are no JCS card are refused at decoding, before any
        // property is read.
        for bad in [
            "{".to_string(),
            card.replacen('{', r#"{"anchor":"a","#, 1),
            card.replacen(&window, &deep(32), 1),
            card.replacen(&count, &format!("{count}.0"), 1),
            card.replacen(&count, &format!("{count}.5"), 1),
            card.replacen(&count, r#""class_missing":{"count":9007199254740992"#, 1),
        ] {
            assert_ne!(bad, card);
            let got = check(&bad);
            assert_eq!(refused(&got), Some("card_form"), "{bad}: {got:?}");
        }
    }
}

/// The store's `check_staple_with` with no checker never passes a `/1` or `/3`
/// staple, and with the company checker passes the same one with its rows.
#[test]
fn a_standard_history_staple_needs_the_checker_and_gets_its_rows() {
    let one = read("staple/staples.json");
    let three = read("staple/staple-3.json");
    for v in [
        named(&one, "standard_history/1"),
        named(&three, "standard_history/3"),
    ] {
        let (request, reply, holder) = (
            text(v, "request").as_bytes(),
            text(v, "reply").as_bytes(),
            text(v, "holder"),
        );
        assert_eq!(
            check_staple_with(request, reply, holder, None),
            Err(CardCheckError::NoCardChecker),
            "{}",
            v["name"]
        );
        let ok = check_staple_with(request, reply, holder, Some(&card_checker)).unwrap();
        let rows: Vec<_> = ok
            .properties
            .iter()
            .map(|p| (p.name.as_str(), p.status.as_str()))
            .collect();
        assert_eq!(
            rows,
            [
                ("card_form", "PASS"),
                ("counts_integral", "PASS"),
                ("denominator", "PASS")
            ]
        );
    }
}

/// The canonical form the store's strict decoder reads: `-0` is the integer 0,
/// and a value nests at most 32 deep (the document is depth 0).
#[test]
fn the_checker_reads_a_signed_card_as_the_stores_decoder_does() {
    let one = read("staple/staples.json");
    let vector = named(&one, "standard_history/1");
    let card = card_of(vector);
    let parsed: Value = serde_json::from_str(&card).unwrap();
    let check = |card: &str| {
        let (request, reply, holder) = resigned(vector, card.as_bytes());
        check_staple(&request, &reply, &holder)
    };
    let rows = |r: &Result<StapleCheck, CardCheckError>| -> Vec<String> {
        match r {
            Ok(c) => c.properties.iter().map(|p| p.status.clone()).collect(),
            Err(CardCheckError::CardRefused { properties }) => {
                properties.iter().map(|p| p.status.clone()).collect()
            }
            other => panic!("{other:?}"),
        }
    };
    let zero = card.replacen(r#""did_not_hold":0"#, r#""did_not_hold":-0"#, 1);
    assert_ne!(zero, card);
    assert_eq!(rows(&check(&zero)), ["PASS", "PASS", "PASS"]);
    let window = format!(r#""window":{}"#, parsed["window"]);
    let deep = |levels: usize| {
        card.replacen(
            &window,
            &format!(r#""window":{}0{}"#, "[".repeat(levels), "]".repeat(levels)),
            1,
        )
    };
    // 31 levels put the 0 at depth 32: read, and the window is not an object.
    assert_eq!(rows(&check(&deep(31))), ["FAIL", "PASS", "NOT_CHECKED"]);
    // 32 levels put it at depth 33: not read at all.
    assert_eq!(rows(&check(&deep(32))), ["FAIL", "FAIL", "NOT_CHECKED"]);
}
