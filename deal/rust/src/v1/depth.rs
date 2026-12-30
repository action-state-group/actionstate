//! The one nesting limit of an x-deal-v1 record's text, the same as Go's and
//! Python's: 128 levels are read, 129 are refused (actionstate#4303).

use serde::de::Deserialize as _;
use serde_json::Value;

use super::check::stage_err;
use crate::{Error, STAGE_CANONICALIZATION};

const MAX_DEPTH: usize = 128;

/// A parser over `text` without the parser's own limit, which refuses 128. The
/// depth is counted first, without recursion, so nothing deeper reaches it.
pub(super) fn deserializer(
    text: &[u8],
) -> Result<serde_json::Deserializer<serde_json::de::SliceRead<'_>>, Error> {
    if too_deep(text) {
        return Err(refused(format!(
            "JSON text is nested more than {MAX_DEPTH} levels deep"
        )));
    }
    let mut de = serde_json::Deserializer::from_slice(text);
    de.disable_recursion_limit();
    Ok(de)
}

/// Reads one JSON value from `text`, within the depth limit.
pub(super) fn parse(text: &[u8]) -> Result<Value, Error> {
    let mut de = deserializer(text)?;
    let value = Value::deserialize(&mut de).map_err(|e| refused(e.to_string()))?;
    de.end().map_err(|e| refused(e.to_string()))?;
    Ok(value)
}

fn refused(why: String) -> Error {
    stage_err(STAGE_CANONICALIZATION, format!("not one JSON value: {why}"))
}

fn too_deep(text: &[u8]) -> bool {
    let (mut depth, mut in_string, mut escaped) = (0usize, false, false);
    for &c in text {
        if in_string {
            in_string = escaped || c != b'"';
            escaped = !escaped && c == b'\\';
            continue;
        }
        match c {
            b'"' => in_string = true,
            b'{' | b'[' => {
                depth += 1;
                if depth > MAX_DEPTH {
                    return true;
                }
            }
            b'}' | b']' => depth = depth.saturating_sub(1),
            _ => {}
        }
    }
    false
}

#[cfg(test)]
mod tests {
    use super::*;

    fn nested(depth: usize) -> String {
        "[".repeat(depth) + &"]".repeat(depth)
    }

    #[test]
    fn reads_128_levels_and_no_more() {
        assert!(parse(nested(128).as_bytes()).is_ok());
        for depth in [129, 100_000] {
            assert!(parse(nested(depth).as_bytes()).is_err(), "{depth}");
        }
        // A bracket in a string is text.
        let quoted = format!("[\"\\\"{}\"]", "[".repeat(200));
        assert!(parse(quoted.as_bytes()).is_ok());
    }

    // The feature that allows `disable_recursion_limit` is build-wide: every
    // other parser keeps its limit.
    #[test]
    fn another_parse_still_refuses_deep_text() {
        assert!(serde_json::from_slice::<Value>(nested(200).as_bytes()).is_err());
    }
}
