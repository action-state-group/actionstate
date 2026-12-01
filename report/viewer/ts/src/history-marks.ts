// SPDX-License-Identifier: Apache-2.0
/**
 * The source marks of the History view (capsule-viewer#533, family 2; the same
 * scheme as go/receipt/receipt_core.js's marks for the x-deal-v0 receipts).
 *
 * The History drawer builds many of its lines as strings (`say` results
 * concatenated, joined, put in templates) and only then hands them to `el()`.
 * While the view draws, a word of the pack, a placeholder and a value read from
 * the model are strings that carry their marks in noncharacters (U+FDD0 to
 * U+FDDA), which survive concatenation; `el()` turns each into the nodes the
 * x-deal-v1 drawer draws (`data-src`, `data-key`, `data-ph`, `data-ptr`,
 * `data-fmt`, `data-derive`, `data-sep`, `data-when`). The marks change no text
 * a reader sees. Each mark carries a nonce made when the module loads (below),
 * so a model string that holds a noncharacter is text and is drawn as it is
 * held.
 *
 *   word:         WORD key [PTR ptr] [WHEN state] SEP body WORD_END
 *                 body: literal text and placeholders
 *   placeholder:  PH name SEP value PH_END    value: text, a word or a value
 *   value:        VAL ref SEP fmt-or-"d:"derivation SEP time SEP text VAL_END
 *   list:         LIST sep SEP items LIST_END
 */
import type { HistoryElement } from "./history-view.js";

/**
 * Each mark is a noncharacter followed by a nonce made when the module loads,
 * so only this view's own marks are marks: a model string that holds a
 * noncharacter (or a forged mark of another run) is text, drawn as it is held,
 * and never a mark (no escaping to keep at every place text enters).
 */
const NONCE = (() => {
  const bytes = new Uint8Array(12);
  // Some runtimes the view is built into (a vm context, an old page) have no
  // crypto; the nonce then comes from Math.random, which still tells text from
  // marks (no document is written to guess it).
  const c = (globalThis as { crypto?: Crypto }).crypto;
  if (c !== undefined && typeof c.getRandomValues === "function")
    c.getRandomValues(bytes);
  else for (let i = 0; i < bytes.length; i++) bytes[i] = Math.random() * 256;
  return Array.from(bytes, (b) => String.fromCharCode(97 + (b % 26))).join("");
})();
const mark = (code: number): string => String.fromCharCode(code) + NONCE;
export const MK = {
  word: mark(0xfdd0),
  sep: mark(0xfdd1),
  wordEnd: mark(0xfdd2),
  ph: mark(0xfdd3),
  phEnd: mark(0xfdd4),
  val: mark(0xfdd5),
  valEnd: mark(0xfdd6),
  ptr: mark(0xfdd7),
  list: mark(0xfdd8),
  listEnd: mark(0xfdd9),
  when: mark(0xfdda),
} as const;
type Role = keyof typeof MK;
const ROLES = Object.keys(MK) as Role[];
const MARK_CHARS = /[\ufdd0-\ufdda]/u;

/** Whether a string may hold marks (a cheap test before the scan). */
export const hasMarks = (text: string): boolean => MARK_CHARS.test(text);

/** The mark that starts at `at`, if any. */
const roleAt = (text: string, at: number): Role | undefined => {
  if (!MARK_CHARS.test(text.charAt(at))) return undefined;
  return ROLES.find((r) => text.startsWith(MK[r], at));
};

/** A source as the check reads it: a reference string (the adapter's grammar). */
export type SourceRef = string;

/** The words a marked string says, with the marks and the names they carry left out. */
export function stripMarks(text: string): string {
  let out = "";
  let i = 0;
  const skipTo = (times: number): void => {
    for (let n = 0; n < times; n++) {
      const at = text.indexOf(MK.sep, i);
      i = at < 0 ? text.length : at + MK.sep.length;
    }
  };
  while (i < text.length) {
    const role = roleAt(text, i);
    if (role === undefined) {
      out += text.charAt(i++);
      continue;
    }
    i += MK[role].length;
    if (role === "word" || role === "ph" || role === "list") skipTo(1);
    else if (role === "val") skipTo(3);
  }
  return out;
}

/** The same marked string with the first letter a reader sees upper-cased (a sentence's start); marks untouched. */
export function upperFirstVisible(text: string): string {
  let i = 0;
  const skipTo = (times: number): void => {
    for (let n = 0; n < times; n++) {
      const at = text.indexOf(MK.sep, i);
      i = at < 0 ? text.length : at + MK.sep.length;
    }
  };
  while (i < text.length) {
    const role = roleAt(text, i);
    if (role === undefined)
      return (
        text.slice(0, i) + text.charAt(i).toUpperCase() + text.slice(i + 1)
      );
    i += MK[role].length;
    if (role === "word" || role === "ph" || role === "list") skipTo(1);
    else if (role === "val") skipTo(3);
  }
  return text;
}

/** A pack word with its placeholders filled, marked as that pack key. */
export function markedWord(
  key: string,
  template: string,
  values: Readonly<Record<string, string>>,
  placeholder: RegExp,
  when?: string,
  /** A token: the source whose value the key ends in. */
  ptr?: string,
): string {
  const re = new RegExp(placeholder.source, "gu");
  let last = 0;
  let body = "";
  for (let m = re.exec(template); m !== null; m = re.exec(template)) {
    body += template.slice(last, m.index);
    const name = m[1] as string;
    const v = values[name];
    if (v === undefined)
      throw new Error(`history-view: ${key} needs {${name}}`);
    body += MK.ph + name + MK.sep + v + MK.phEnd;
    last = re.lastIndex;
  }
  body += template.slice(last);
  return (
    MK.word +
    key +
    (ptr !== undefined ? MK.ptr + ptr : "") +
    (when !== undefined ? MK.when + when : "") +
    MK.sep +
    body +
    MK.wordEnd
  );
}

/** A value read from the model: its text, marked with its source and format. */
export function markedValue(
  src: SourceRef,
  fmt: string,
  text: string,
  time = "",
): string {
  return (
    MK.val +
    src +
    MK.sep +
    fmt +
    MK.sep +
    time +
    MK.sep +
    stripMarks(text) +
    MK.valEnd
  );
}

/** A value the view works out from its sources (`srcs`). */
export function markedDerived(
  how: string,
  srcs: readonly SourceRef[],
  text: string,
  time = "",
): string {
  return markedValue(srcs.join(" "), `d:${how}`, text, time);
}

/** Items joined by a punctuation separator the drawer writes. */
export function markedList(items: readonly string[], sep: string): string {
  return MK.list + sep + MK.sep + items.join(sep) + MK.listEnd;
}

/**
 * The element a mark is: `data`, which has no style of its own and which no
 * rule of the view's stylesheet names (`span span{display:block}` in a proof
 * row would make a wrapper span a block, and a mark must change no layout).
 */
export const MARK_TAG = "data";

const node = (
  tag: string,
  attrs: readonly (readonly [string, string])[],
  children: readonly (HistoryElement | string)[],
): HistoryElement => ({ tag, attrs, children });

/** A marked string as the nodes it stands for. */
export function expandMarked(
  str: string,
  /** The `data-src` a value mark is drawn with: `field` here; a page whose stylesheet styles `field` nodes names its own. */
  valueSrc = "field",
): (HistoryElement | string)[] {
  let pos = 0;
  // A header whose separator is missing names nothing and consumes nothing.
  const readTo = (m: string): string => {
    const at = str.indexOf(m, pos);
    if (at < 0) return "";
    const out = str.slice(pos, at);
    pos = at + m.length;
    return out;
  };
  const seq = (end: Role | null): (HistoryElement | string)[] => {
    const out: (HistoryElement | string)[] = [];
    let text = "";
    const flush = (): void => {
      if (text !== "") {
        out.push(text);
        text = "";
      }
    };
    while (pos < str.length) {
      const role = roleAt(str, pos);
      if (role !== undefined && role === end) break;
      if (role === undefined) {
        text += str.charAt(pos++);
        continue;
      }
      pos += MK[role].length;
      if (role === "word") {
        const head = readTo(MK.sep).split(MK.when);
        const [key = "", ...ptrs] = (head[0] as string).split(MK.ptr);
        const kids = seq("wordEnd");
        pos += MK.wordEnd.length;
        flush();
        const attrs: [string, string][] = [
          ["data-src", "pack"],
          ["data-key", key],
        ];
        if (ptrs.length > 0) attrs.push(["data-ptr", ptrs.join(MK.ptr)]);
        if (head.length > 1)
          attrs.push(["data-when", head.slice(1).join(MK.when)]);
        out.push(node(MARK_TAG, attrs, kids));
      } else if (role === "ph") {
        const name = readTo(MK.sep);
        const inner = seq("phEnd");
        pos += MK.phEnd.length;
        flush();
        const only = inner.length === 1 ? inner[0] : undefined;
        const asValue =
          only !== undefined &&
          typeof only !== "string" &&
          only.attrs.some(([k]) => k === "data-src") &&
          !only.attrs.some(([k]) => k === "data-ph");
        out.push(
          asValue
            ? node(only.tag, [...only.attrs, ["data-ph", name]], only.children)
            : node(MARK_TAG, [["data-ph", name]], inner),
        );
      } else if (role === "val") {
        const ref = readTo(MK.sep);
        const how = readTo(MK.sep);
        const time = readTo(MK.sep);
        const shown = readTo(MK.valEnd);
        flush();
        const attrs: [string, string][] = [
          ["data-src", valueSrc],
          ["data-ptr", ref],
        ];
        attrs.push(
          how.startsWith("d:")
            ? ["data-derive", how.slice(2)]
            : ["data-fmt", how],
        );
        if (time !== "") attrs.push(["data-time", time]);
        out.push(node(MARK_TAG, attrs, [shown]));
      } else if (role === "list") {
        const sep = readTo(MK.sep);
        const items = seq("listEnd");
        pos += MK.listEnd.length;
        flush();
        out.push(
          node(
            MARK_TAG,
            [
              ["data-src", "list"],
              ["data-sep", sep],
            ],
            items,
          ),
        );
      }
      // A stray separator, end or pointer mark opens nothing.
    }
    flush();
    return out;
  };
  return seq(null);
}
