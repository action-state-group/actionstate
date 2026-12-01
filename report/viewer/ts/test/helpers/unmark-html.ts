// SPDX-License-Identifier: Apache-2.0
// The History view's source marks (src/history-marks.ts) are wrapper elements
// that carry only data-* attributes. A page with them unwrapped must be the
// page the view drew before it was marked (the goldens), so a mark can change
// no word, order or element a reader sees.
const MARK_ATTRS = new Set([
  "data-src",
  "data-key",
  "data-ph",
  "data-ptr",
  "data-fmt",
  "data-derive",
  "data-time",
  "data-sep",
  "data-when",
]);

/** An HTML page with the mark spans (a data element with only mark attributes) unwrapped. */
export function unmarkHtml(html: string): string {
  const tag =
    /<(\/?)([a-zA-Z][a-zA-Z0-9-]*)((?:\s+[^\s=>]+(?:="[^"]*")?)*)\s*(\/?)>/gu;
  const VOID = new Set(["meta", "link", "br", "hr", "img", "input"]);
  const stack: boolean[] = [];
  let out = "";
  let last = 0;
  // Scripts and styles hold text that is not markup.
  const skip = /<(script|style)\b[\s\S]*?<\/\1>/gu;
  const raw: [number, number][] = [];
  for (let m = skip.exec(html); m !== null; m = skip.exec(html))
    raw.push([m.index, m.index + m[0].length]);
  const inRaw = (i: number): boolean => raw.some(([a, b]) => i >= a && i < b);
  for (let m = tag.exec(html); m !== null; m = tag.exec(html)) {
    if (inRaw(m.index)) continue;
    out += html.slice(last, m.index);
    last = m.index + m[0].length;
    const [whole, close, name, attrs, selfClose] = m as unknown as [
      string,
      string,
      string,
      string,
      string,
    ];
    if (close === "/") {
      const dropped = stack.pop();
      if (!dropped) out += whole;
      continue;
    }
    if (VOID.has(name) || selfClose === "/") {
      out += whole;
      continue;
    }
    const names = [
      ...attrs.replace(/="[^"]*"/gu, "").matchAll(/\s+([^\s=>]+)/gu),
    ].map((a) => a[1] as string);
    const markOnly =
      name === "data" &&
      names.length > 0 &&
      names.every((n) => MARK_ATTRS.has(n));
    stack.push(markOnly);
    if (!markOnly) out += whole;
  }
  return out + html.slice(last);
}

/** The same unwrapping on a DOM tree, in place: each mark-only `data` element is replaced by its children. */
export function unmarkDom<T extends ParentNode>(root: T): T {
  for (const el of Array.from(root.querySelectorAll("data"))) {
    const names = Array.from(el.attributes).map((a) => a.name);
    if (names.length > 0 && names.every((n) => MARK_ATTRS.has(n)))
      el.replaceWith(...Array.from(el.childNodes));
  }
  root.normalize?.();
  return root;
}
