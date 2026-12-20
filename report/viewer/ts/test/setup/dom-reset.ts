// A test file keeps one document for all of its tests, and many tests append
// a rendered page to document.body without removing it, so each later test's
// queries walk every earlier page too: test/compliance-eu-page.test.ts took
// 513 s alone and 6 s with the body emptied after each test
// (capsule-viewer#971, #973, diagnosis on #604). Vitest runs after-hooks in
// stack order, so a file's own afterEach still sees its page before this one
// empties the body. A file with no global document (most node-environment
// files) skips it; one that installs a jsdom document on globalThis gets it too.
import { afterEach } from "vitest";

afterEach(() => {
  if (typeof document !== "undefined") document.body.replaceChildren();
});
