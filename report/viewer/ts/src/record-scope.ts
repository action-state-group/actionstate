// Record addresses when one document holds more than one render
// (capsule-viewer#1152). A render's suffix is chosen once, when it is first
// drawn, and never moves: none where no other render's records are in the
// document, so a page with one receipt keeps `record-<capsule id>`, else
// `~<n>` on each of its record anchors and record links. Two hosts both drawn
// while detached cannot see each other and both keep the plain address. A
// render drawn for a page that runs no script is never registered: it is its
// own page, whatever else the building document holds.

interface Renders {
  readonly suffixes: WeakMap<Element, string>;
  /** The renders that drew records, kept off the DOM so no saved page carries it. */
  readonly holders: WeakSet<Element>;
  last: number;
}

// Kept on the document, not in this module: each embedded snippet inlines its
// own copy of the runtime, and the copies share one page's addresses.
const KEY = Symbol.for("capsule-viewer.record-renders");
const rendersOf = (doc: Document): Renders =>
  ((doc as Document & { [KEY]?: Renders })[KEY] ??= {
    suffixes: new WeakMap(),
    holders: new WeakSet(),
    last: 1,
  });
const suffixOf = (root: Element): string | undefined =>
  rendersOf(root.ownerDocument).suffixes.get(root);

const ANCHORS = ".cv-record-anchor";
const LINKS = 'a[href^="#record-"], a[data-record-link]';

const scopeOf = (node: Element): Element | null => {
  for (let at: Element | null = node; at !== null; at = at.parentElement)
    if (suffixOf(at) !== undefined) return at;
  return null;
};

/** An anchor's `record-<capsule id>`, whatever its render's suffix. */
export const addressOf = (anchor: Element): string =>
  (anchor as HTMLElement).dataset.recordAddress ?? anchor.id;

// Puts `root`'s own suffix on its anchors and links; a render inside it has
// its own.
function suffix(root: Element): void {
  const end = suffixOf(root)!;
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

/**
 * Registers `root` as one render's own records, each time a draw of it ends.
 * One that ends with no records lets its address go.
 */
export function addRecordScope(root: Element): void {
  const doc = root.ownerDocument;
  const renders = rendersOf(doc);
  const { suffixes, holders } = renders;
  let end = suffixes.get(root);
  if (root.querySelector(ANCHORS) === null) {
    holders.delete(root);
    // A suffix stays this render's own; the plain address is decided again.
    if (end === "") suffixes.delete(root);
    return;
  }
  if (end === undefined) {
    end = "";
    // By holder, not by its anchors: a render being redrawn has none for
    // the moment and still holds its address.
    const taken = [...doc.querySelectorAll("*")].some(
      (other) => holders.has(other) && !root.contains(other),
    );
    if (taken) {
      end = `~${++renders.last}`;
    }
    suffixes.set(root, end);
    // A record's body, and its links, are built when it is opened.
    const Observer = doc.defaultView?.MutationObserver;
    if (end !== "" && Observer !== undefined)
      new Observer(() => suffix(root)).observe(root, {
        childList: true,
        subtree: true,
      });
  }
  if (end !== "") suffix(root);
  holders.add(root);
}

/** The element a record link at `from` lands on: its own render's. */
export function recordTarget(from: Node, address: string): Element | null {
  const doc = from.nodeType === 9 ? (from as Document) : from.ownerDocument!;
  const scope = from.nodeType === 1 ? scopeOf(from as Element) : null;
  return doc.getElementById(address + (scope === null ? "" : suffixOf(scope)!));
}
