// Record addresses when one document holds more than one render
// (capsule-viewer#1152). A render alone in its document keeps every record at
// `record-<capsule id>`, and nothing here touches it. With more than one, the
// outermost and then earliest render holds that address, each other render's
// copy is `record-<capsule id>~<n>`, and each render's record links point at
// its own. A render's `n` never changes, and one that comes to hold the plain
// address still answers its `~<n>` one, so a copied link never lands in
// another render. A render drawn for a page that runs no script is never
// registered: it is its own page, whatever else the building document holds.

const scopes = new WeakSet<Element>();
const renders = new WeakMap<Document, number>();
const numbers = new WeakMap<Element, number>();
const lastNumber = new WeakMap<Document, number>();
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

/** An anchor's `record-<capsule id>`, whatever id it carries now. */
export const addressOf = (anchor: Element): string =>
  (anchor as HTMLElement).dataset.recordAddress ?? anchor.id;

const numberOf = (scope: Element): number => {
  let n = numbers.get(scope);
  if (n === undefined) {
    const doc = scope.ownerDocument;
    n = (lastNumber.get(doc) ?? 1) + 1;
    lastNumber.set(doc, n);
    numbers.set(scope, n);
  }
  return n;
};

// The second address of an anchor that took the plain one after answering to
// `~<n>`.
function alias(anchor: HTMLElement, id: string | undefined): void {
  const next = anchor.nextElementSibling;
  const old = next?.classList.contains("cv-record-alias") ? next : null;
  if (old?.id === id) return;
  old?.remove();
  if (id === undefined) return;
  const span = anchor.ownerDocument.createElement("span");
  span.className = "cv-record-alias";
  span.id = id;
  anchor.after(span);
}

/** Gives every anchor and link its address; returns the ids newly given. */
function reconcile(doc: Document): Set<string> {
  const given = new Set<string>();
  const anchors = [...doc.querySelectorAll<HTMLElement>(".cv-record-anchor")]
    .map((anchor) => ({ anchor, scope: scopeOf(anchor) }))
    .filter((a): a is { anchor: HTMLElement; scope: Element } => !!a.scope)
    .sort((a, b) => depth(a.scope) - depth(b.scope));
  const held = new Set<string>();
  const own = new Map<Element, Map<string, HTMLElement>>();
  for (const { anchor, scope } of anchors) {
    const address = addressOf(anchor);
    const holds = !held.has(address);
    held.add(address);
    const mine = own.get(scope) ?? new Map<string, HTMLElement>();
    own.set(scope, mine.set(address, anchor));
    const id = holds ? address : `${address}~${numberOf(scope)}`;
    if (anchor.id !== id) {
      anchor.dataset.recordAddress = address;
      anchor.id = id;
      given.add(id);
    }
    const n = numbers.get(scope);
    alias(anchor, holds && n !== undefined ? `${address}~${n}` : undefined);
  }
  for (const link of doc.querySelectorAll<HTMLElement>(
    'a[href^="#record-"], a[data-record-link]',
  )) {
    const scope = scopeOf(link);
    if (scope === null) continue;
    const href = link.getAttribute("href");
    const address = link.dataset.recordLink ?? href!.slice(1);
    const target = own.get(scope)?.get(address);
    // A record this render does not list, but another does: no link, rather
    // than one into the other render.
    const to =
      target === undefined && held.has(address)
        ? null
        : target === undefined
          ? `#${address}`
          : // A render with a number keeps naming it, so a link copied from
            // it stays its own when another render takes the plain address.
            `#${numbers.has(scope) ? `${address}~${numbers.get(scope)}` : target.id}`;
    if (to === href) continue;
    link.dataset.recordLink = address;
    if (to === null) link.removeAttribute("href");
    else link.setAttribute("href", to);
  }
  return given;
}

// Whether a change brings or takes a record anchor or link: opening other
// content costs no pass over the page.
const RECORDS = '.cv-record-anchor, a[href^="#record-"], a[data-record-link]';
const touchesRecords = (changes: readonly MutationRecord[]): boolean =>
  changes.some((change) =>
    [...change.addedNodes, ...change.removedNodes].some(
      (node) =>
        node.nodeType === 1 &&
        ((node as Element).matches(RECORDS) ||
          (node as Element).querySelector(RECORDS) !== null),
    ),
  );

/**
 * Registers `root` as one render's own records, once it is drawn. `arrived`
 * is run when a later change gives the document the address it is open at.
 */
export function addRecordScope(root: Element, arrived: () => void): void {
  const doc = root.ownerDocument;
  if (!scopes.has(root)) renders.set(doc, (renders.get(doc) ?? 0) + 1);
  scopes.add(root);
  if (!watched.has(doc)) {
    if (renders.get(doc)! < 2) return;
    // Hosts mounted, removed or redrawn later move the addresses with them.
    const Observer = doc.defaultView?.MutationObserver;
    if (Observer !== undefined) {
      watched.add(doc);
      new Observer((changes) => {
        if (!touchesRecords(changes)) return;
        const given = reconcile(doc);
        if (given.has(doc.defaultView!.location.hash.slice(1))) arrived();
      }).observe(doc.documentElement, {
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
    return (
      [...scope.querySelectorAll(".cv-record-anchor")].find(
        (anchor) => addressOf(anchor) === address && scopeOf(anchor) === scope,
      ) ?? null
    );
  return doc.getElementById(address);
}
