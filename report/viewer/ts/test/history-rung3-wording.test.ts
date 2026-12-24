// actionstate#3029: a History page holds no record bytes, so its rung 3 words
// name no algorithm and send no reader to a key the record may not carry.
import { describe, expect, it } from "vitest";
import PACK from "../src/wording/history-view.en.json" with { type: "json" };

describe("History's rung 3 words", () => {
  const rung3 = Object.entries(
    PACK.entries as Readonly<Record<string, string>>,
  ).filter(([key]) => key.replace(/^card\./u, "").startsWith("record.rung.3."));

  it("are its own for the line under the title, what it proves and the note", () => {
    expect(rung3.map(([key]) => key)).toEqual(
      expect.arrayContaining([
        "record.rung.3.sub",
        "record.rung.3.proves.own",
        "record.rung.3.proves.shared",
        "record.rung.3.check.note",
        "card.record.rung.3.check.note",
      ]),
    );
  });

  it.each(rung3)(
    "%s names no algorithm and no key in the header",
    (_, text) => {
      expect(text).not.toMatch(/Ed25519|ML-DSA|key in the header/u);
      expect(text).not.toContain("Make PEM from this record's key_id.");
    },
  );

  // A record may name its key only by thumbprint: both notes say where to get it.
  it.each(["record.rung.3.check.note", "card.record.rung.3.check.note"])(
    "%s says what to do where key_id is only a thumbprint",
    (key) => {
      expect((PACK.entries as Readonly<Record<string, string>>)[key]).toContain(
        "where key_id is only the key's thumbprint, get the key from its owner",
      );
    },
  );
});
