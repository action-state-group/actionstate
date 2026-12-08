// Record addresses when one document holds more than one render
// (capsule-viewer#1152). A render alone in its document keeps every record at
// `record-<capsule id>`, and nothing here touches it. With more than one, the
// outermost and then earliest render keeps that address, each other copy gets
// `record-<capsule id>~<n>`, and each render's record links point at its own.
// A render drawn for a page that runs no script is never registered: it is
// its own page, whatever else the building document holds.

const scopes = new WeakSet<Element>();
const firstScope = new WeakMap<Document, Element>();
const watched = new WeakSet<Document>();

const scopeOf = (node: Element): Element | null => {
  for (let at: Element | null = node; at !== null; at = at.parentElement)
    if (scopes.has(at)) return at;
  return null;
};

const depth = (scope: Element): number => {
  let n = 0;
  for (let at = scope.parentElement; at !== null; at = at.parentElement)
    if (scopes.has(at)) n++;
  return n;
};

const addressOf = (anchor: Element): string =>
  (anchor as HTMLElement).dataset.recordAddress ?? anchor.id;

// The anchor for `address` that belongs to `scope`: its own, else one of a
// render drawn inside it.
const anchorIn = (scope: Element, address: string): Element | undefined => {
  const found = [...scope.querySelectorAll(".cv-record-anchor")].filter(
    (anchor) => addressOf(anchor) === address,
  );
  return found.find((anchor) => scopeOf(anchor) === scope) ?? found[0];
};

function reconcile(doc: Document): void {
  const anchors = [...doc.querySelectorAll<HTMLElement>(".cv-record-anchor")]
    .map((anchor) => ({ anchor, scope: scopeOf(anchor) }))
    .filter((a): a is { anchor: HTMLElement; scope: Element } => !!a.scope)
    .sort((a, b) => depth(a.scope) - depth(b.scope));
  const copies = new Map<string, number>();
  for (const { anchor } of anchors) {
    const address = addressOf(anchor);
    const n = (copies.get(address) ?? 0) + 1;
    copies.set(address, n);
    const id = n === 1 ? address : `${address}~${n}`;
    if (anchor.id === id) continue;
    anchor.dataset.recordAddress = address;
    anchor.id = id;
  }
  for (const link of doc.querySelectorAll<HTMLElement>(
    'a[href^="#record-"], a[data-record-link]',
  )) {
    const scope = scopeOf(link);
    if (scope === null) continue;
    const href = link.getAttribute("href");
    const address = link.dataset.recordLink ?? href!.slice(1);
    const own = anchorIn(scope, address);
    // A record this render does not list, but another does: no link, rather
    // than one into the other render.
    const to =
      own === undefined && copies.has(address)
        ? null
        : `#${own?.id ?? address}`;
    if (to === href) continue;
    link.dataset.recordLink = address;
    if (to === null) link.removeAttribute("href");
    else link.setAttribute("href", to);
  }
}

/** Registers `root` as one render's own records, once it is drawn. */
export function addRecordScope(root: Element): void {
  scopes.add(root);
  const doc = root.ownerDocument;
  const first = firstScope.get(doc);
  if (first === undefined) firstScope.set(doc, root);
  if (first === undefined || first === root) {
    if (!watched.has(doc)) return;
  } else if (!watched.has(doc)) {
    // Hosts mounted, removed or redrawn later move the addresses with them.
    const Observer = doc.defaultView?.MutationObserver;
    if (Observer !== undefined) {
      watched.add(doc);
      new Observer(() => reconcile(doc)).observe(doc.documentElement, {
        childList: true,
        subtree: true,
      });
    }
  }
  reconcile(doc);
}

/**
 * The element a record link at `from` lands on: its own render's, where the
 * document holds more than one.
 */
export function recordTarget(from: Node, address: string): Element | null {
  const doc = from.nodeType === 9 ? (from as Document) : from.ownerDocument!;
  const scope = from.nodeType === 1 ? scopeOf(from as Element) : null;
  if (scope !== null && watched.has(doc))
    return anchorIn(scope, address) ?? null;
  return doc.getElementById(address);
}
