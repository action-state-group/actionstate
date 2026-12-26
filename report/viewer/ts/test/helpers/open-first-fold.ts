// SPDX-License-Identifier: BSD-3-Clause
// TEST ONLY (actionstate#3307): a rule report holds its page behind the first
// screen's fold. A test about that page opens it, as a reader does, as soon as
// the page draws it.

export function openFirstFold(): void {
  const open = (): void => {
    for (const fold of document.querySelectorAll(
      'details[data-first-fold="full"]:not([data-opened])',
    )) {
      fold.setAttribute("data-opened", "");
      fold.setAttribute("open", "");
    }
  };
  new MutationObserver(open).observe(document, {
    childList: true,
    subtree: true,
  });
  open();
}
