// SPDX-License-Identifier: Apache-2.0
// capsule-viewer-words disclosure and amount (capsule-viewer#1540, #1541): the commands print the page's own words.
import { spawnSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { build } from "esbuild";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { run } from "../src/words-cli.js";

const wording = JSON.parse(
  readFileSync(
    new URL("../../go/receipt/wording-en.json", import.meta.url),
    "utf8",
  ),
) as { entries?: Record<string, string> } & Record<string, unknown>;
const entries = (wording.entries ?? wording) as Record<string, string>;
const vectors = JSON.parse(
  readFileSync(
    new URL("../../go/receipt/amount-format-vectors.json", import.meta.url),
    "utf8",
  ),
) as { amount: [string, string, number, string][] };

const SENTENCE =
  "The adjudicator isn't independent: the operator that runs it also runs a side of this deal.";

describe("disclosure", () => {
  it("prints the viewer's sentence for shared_operator, the one wording-en.json holds", async () => {
    expect(entries["deal.disclosure.adjudicator"]).toBe(SENTENCE);
    expect(await run(["disclosure", "--key", "shared_operator"])).toBe(
      SENTENCE,
    );
  });
  it("is an error with no token or an empty one, never silence (Sherlock2, evidence-network u394)", async () => {
    await expect(run(["disclosure"])).rejects.toThrow(/--key is required/);
    await expect(run(["disclosure", "--key", ""])).rejects.toThrow(
      /not a known token/,
    );
  });
  it("refuses a repeated flag, never letting a later value hide an earlier invalid one", async () => {
    await expect(
      run(["disclosure", "--key", "unknown", "--key", "shared_operator"]),
    ).rejects.toThrow(/twice/);
    await expect(run(["disclosure", "--key", "constructor"])).rejects.toThrow(
      /not a known token/,
    );
  });
  it("refuses an unknown token, a bare --key, a misspelled flag and an argument", async () => {
    await expect(run(["disclosure", "--key", "other"])).rejects.toThrow(
      /not a known token/,
    );
    await expect(run(["disclosure", "--key"])).rejects.toThrow(/needs a value/);
    await expect(
      run(["disclosure", "--kee", "shared_operator"]),
    ).rejects.toThrow(/unknown/);
    await expect(run(["disclosure", "shared_operator"])).rejects.toThrow();
  });
});

describe("amount", () => {
  const bitcoin = vectors.amount.filter(
    ([, code, scale]) => code === "BTC" && scale === 11,
  );
  it.each(bitcoin)("%s msat is %s", async (value, _code, _scale, want) => {
    expect(await run(["amount", "--msat", value])).toBe(want);
  });
  it("words a whole sat in sat and anything else in msat, never both", async () => {
    expect(await run(["amount", "--msat", "1500000"])).toBe("1,500 sat");
    expect(await run(["amount", "--msat", "1500"])).toBe("1,500 msat");
    expect(await run(["amount", "--msat", "0"])).toBe("0 sat");
    expect(await run(["amount", "--msat", "1000"])).toBe("1 sat");
  });
  it("keeps every digit past 2^53", async () => {
    expect(await run(["amount", "--msat", "9007199254740992"])).toBe(
      "9,007,199,254,740,992 msat",
    );
  });
  it("prints compared amounts one a line, all in one unit", async () => {
    expect(await run(["amount", "--msat", "3000", "--msat", "3500"])).toBe(
      "3,000 msat\n3,500 msat",
    );
    expect(await run(["amount", "--msat", "3000", "--msat", "4000"])).toBe(
      "3 sat\n4 sat",
    );
  });
  it.each(vectors.amount.filter(([, code]) => code !== "BTC"))(
    "%s %s at scale %s is %s",
    async (value, code, scale, want) => {
      expect(
        await run([
          "amount",
          "--value",
          value,
          "--code",
          code,
          "--scale",
          String(scale),
        ]),
      ).toBe(want);
    },
  );
  it("prints a currency's amounts one a line, in the page's words", async () => {
    expect(
      await run([
        "amount",
        "--value",
        "20000",
        "--value",
        "5",
        "--code",
        "USD",
        "--scale",
        "2",
      ]),
    ).toBe("$200.00\n$0.05");
  });
  it("refuses a bad currency call", async () => {
    const usd = ["--code", "USD", "--scale", "2"];
    for (const [args, message] of [
      [["--value", "1.5", ...usd], /whole number/],
      [["--value", "1"], /--code is required/],
      [["--value", "1", "--code", "USD"], /--scale is required/],
      [["--value", "1", "--code", "usd", "--scale", "2"], /currency code/],
      [["--value", "1", "--code", "BTC", "--scale", "11"], /currency code/],
      [["--value", "1", "--code", "USD", "--scale", "19"], /0 to 18/],
      [["--value", "1", "--msat", "1", ...usd], /never both/],
      [["--value", "1", "--code", "EUR", ...usd], /given once/],
      [usd, /--value is required/],
    ] as const)
      await expect(run(["amount", ...args]), args.join(" ")).rejects.toThrow(
        message,
      );
  });
  it("refuses anything but whole digits", async () => {
    for (const bad of ["", "-1", "1.5", "0001", "1e3", " 1", "abc"])
      await expect(run(["amount", "--msat", bad]), bad).rejects.toThrow(
        /whole number/,
      );
    await expect(
      run(["amount", "--msat", "01", "--msat", "1000"]),
    ).rejects.toThrow(/whole number/);
    await expect(run(["amount"])).rejects.toThrow(/--msat is required/);
    await expect(run(["amount", "--sat", "1"])).rejects.toThrow(/unknown/);
    await expect(run(["amount", "1"])).rejects.toThrow();
  });
});

describe("the command line", () => {
  // The real command: the bundle of src/words-cli.ts run by node, as a Python or Go host runs the bin.
  const dir = mkdtempSync(join(tmpdir(), "words-cli-"));
  const file = join(dir, "words-cli.mjs");
  beforeAll(async () => {
    await build({
      entryPoints: [
        fileURLToPath(new URL("../src/words-cli.ts", import.meta.url)),
      ],
      outfile: file,
      bundle: true,
      platform: "node",
      format: "esm",
      logLevel: "silent",
    });
  });
  afterAll(() => rmSync(dir, { recursive: true, force: true }));
  const bin = (args: string[]) =>
    spawnSync(process.execPath, [file, ...args], { encoding: "buffer" });
  it("exits 2 with a message and no output for disclosure with no token", () => {
    const r = bin(["disclosure"]);
    expect(r.status).toBe(2);
    expect(r.stdout.length).toBe(0);
    expect(r.stderr.toString()).toMatch(
      /capsule-viewer-words: --key is required/,
    );
  });
  it("prints the sentence and one newline", () => {
    const r = bin(["disclosure", "--key", "shared_operator"]);
    expect(r.status).toBe(0);
    expect(r.stdout.toString()).toBe(`${SENTENCE}\n`);
  });
  it("prints an amount, and exits 2 with a message on bad input", () => {
    expect(bin(["amount", "--msat", "1500"]).stdout.toString()).toBe(
      "1,500 msat\n",
    );
    const r = bin(["amount", "--msat", "1.5"]);
    expect(r.status).toBe(2);
    expect(r.stdout.length).toBe(0);
    expect(r.stderr.toString()).toMatch(/capsule-viewer-words: .*whole number/);
  });
});

describe("text", () => {
  it("prints the page's sentence with its blanks filled (actionstate#1783)", async () => {
    expect(entries["deal.problem.ruled"]).toBe(
      "{term}: ruled not met, against the {side}",
    );
    expect(
      await run([
        "text",
        "--key",
        "deal.problem.ruled",
        "--set",
        "term=delivery",
        "--set",
        "side=seller",
      ]),
    ).toBe("delivery: ruled not met, against the seller");
    expect(await run(["text", "--key", "deal.top.paid_none_said"])).toBe(
      entries["deal.top.paid_none_said"],
    );
    // A value is text, never a blank or a replacement pattern of its own.
    expect(
      await run([
        "text",
        "--key",
        "deal.step.perform.counted",
        "--set",
        "count={term} $& =1",
        "--set",
        "term=delivery",
      ]),
    ).toBe("Shipped {term} $& =1, said delivery was not met");
  });
  it.each([
    [["text"], /--key is required/],
    [["text", "--key", "page.title"], /not a sentence of the deal receipt/],
    [["text", "--key", "deal.nothing"], /not a sentence of the deal receipt/],
    [["text", "--key", "deal.problem.ruled"], /needs --set term/],
    [
      ["text", "--key", "deal.top.paid_none_said", "--set", "term=x"],
      /has no \{term\}/,
    ],
    [
      ["text", "--key", "deal.top.paid_none_said", "--set", "term"],
      /NAME=VALUE/,
    ],
    [
      ["text", "--key", "deal.status.ruled", "--key", "deal.status.ruled"],
      /given twice/,
    ],
    [["text", "--key", "deal.status.ruled", "--other", "1"], /unknown --other/],
    [
      ["text", "--key", "deal.problem.ruled.bare", "--set", "term="],
      /NAME=VALUE/,
    ],
    [
      [
        "text",
        "--key",
        "deal.problem.ruled.bare",
        "--set",
        "term=a",
        "--set",
        "term=b",
      ],
      /each name once/,
    ],
  ])("refuses %j", async (argv, why) => {
    await expect(run(argv)).rejects.toThrow(why);
  });
});
