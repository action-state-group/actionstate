//! The shared nesting vectors (testdata/x-deal-v1-nesting), as Go and Python
//! read them: 128 levels pass, 129 are refused (actionstate#4303).

use actionstate_deal::v1;

fn record_text(depth: usize) -> String {
    let path = format!(
        "{}/../../testdata/x-deal-v1-nesting/nesting-{depth}.json",
        env!("CARGO_MANIFEST_DIR")
    );
    let file: serde_json::Value = serde_json::from_slice(&std::fs::read(path).unwrap()).unwrap();
    file["record_text"].as_str().unwrap().to_string()
}

#[test]
fn a_record_nested_128_deep_is_read_and_129_is_refused() {
    let at = record_text(128);
    v1::check(at.as_bytes()).unwrap();
    v1::decode(at.as_bytes()).unwrap();
    let over = record_text(129);
    for refused in [
        v1::check(over.as_bytes()).unwrap_err(),
        v1::decode(over.as_bytes()).map(drop).unwrap_err(),
    ] {
        assert!(
            refused.to_string().contains("nested more than 128"),
            "{refused}"
        );
    }
    let far = "[".repeat(100_000);
    assert!(v1::check(far.as_bytes()).is_err());
    assert!(v1::decode(far.as_bytes()).is_err());
}
