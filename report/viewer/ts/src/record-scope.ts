// Record addresses when one document holds more than one render
// (capsule-viewer#1152). At the end of a draw the render takes the lowest
// suffix no other render's records in the document carry: none where there are
// none, so a page with one receipt keeps `record-<capsule id>`, else `~<n>` on
// each of its record anchors and record links. It keeps that suffix while it
// stays free. The document is the only state: each embedded snippet runs its
// own copy of this code, and a host can be drawn into from another window.
// Two hosts both drawn while detached cannot see each other and both keep the
// plain address. A render drawn for a page that runs no script is never
// registered: it is its own page, whatever else the building document holds.

// On the host element, for every copy to read: its suffix, and that its lazily
// built links are being watched.
const SUFFIX = Symbol.for("capsule-viewer.record-suffix");
const WATCHED = Symbol.for("capsule-viewer.record-watched");
type Render = Element & { [SUFFIX]?: string; [WATCHED]?: true };

const ANCHORS = ".cv-record-anchor";
const LINKS = 'a[href^="#record-"], a[data-record-link]';

const scopeOf = (node: Element): Element | null => {
  for (let at: Element | null = node; at !== null; at = at.parentElement)
    if ((at as Render)[SUFFIX] !== undefined) return at;
  return null;
};

/** An anchor's `record-<capsule id>`, whatever its render's suffix. */
export const addressOf = (anchor: Element): string =>
  (anchor as HTMLElement).dataset.recordAddress ?? anchor.id;

// Puts `root`'s own suffix on its anchors and links; a render inside it has
// its own.
function suffix(root: Element): void {
  const end = (root as Render)[SUFFIX]!;
  for (const node of root.querySelectorAll<HTMLElement>(
    `${ANCHORS}, ${LINKS}`,
  )) {
    if (scopeOf(node) !== root) continue;
    if (node.matches(ANCHORS)) {
      const address = addressOf(node);
      if (node.id === address + end) continue;
      node.dataset.recordAddress = address;
      node.id = address + end;
    } else {
      const address =
        node.dataset.recordLink ?? node.getAttribute("href")!.slice(1);
      if (node.getAttribute("href") === `#${address}${end}`) continue;
      node.dataset.recordLink = address;
      node.setAttribute("href", `#${address}${end}`);
    }
  }
}

/** Gives `root`'s records their addresses, each time a draw of it ends. */
export function addRecordScope(root: Render): void {
  if (root.querySelector(ANCHORS) === null) return;
  const doc = root.ownerDocument;
  // Another render's: any outside this one, and any of a render inside it that
  // finished first.
  const another = (anchor: Element): boolean => {
    const scope = scopeOf(anchor);
    if (scope === null || scope === root) return false;
    return !root.contains(anchor) || root.contains(scope);
  };
  const used = new Set(
    [...doc.querySelectorAll(ANCHORS)]
      .filter(another)
      .map((a) => a.id.slice(addressOf(a).length)),
  );
  let end = root[SUFFIX];
  if (end === undefined || used.has(end)) {
    end = "";
    for (let n = 2; used.has(end); n++) end = `~${n}`;
  }
  root[SUFFIX] = end;
  suffix(root);
  // A record's body, and its links, are built when it is opened.
  const Observer = doc.defaultView?.MutationObserver;
  if (end !== "" && !root[WATCHED] && Observer !== undefined) {
    root[WATCHED] = true;
    new Observer(() => suffix(root)).observe(root, {
      childList: true,
      subtree: true,
    });
  }
}

/** The element a record link at `from` lands on: its own render's. */
export function recordTarget(from: Node, address: string): Element | null {
  const doc = from.nodeType === 9 ? (from as Document) : from.ownerDocument!;
  const scope = from.nodeType === 1 ? scopeOf(from as Element) : null;
  return doc.getElementById(
    address + (scope === null ? "" : (scope as Render)[SUFFIX]!),
  );
}
