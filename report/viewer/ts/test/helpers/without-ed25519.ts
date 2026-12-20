// SPDX-License-Identifier: Apache-2.0
import { onTestFinished, vi } from "vitest";

/**
 * For the rest of this test, a runtime with SHA-256 but no Ed25519. A new
 * `subtle`, so that a support probe answered earlier does not apply.
 */
export function withoutEd25519(): void {
  const real = globalThis.crypto.subtle;
  vi.stubGlobal("crypto", {
    subtle: {
      digest: real.digest.bind(real),
      importKey: () =>
        Promise.reject(new DOMException("no Ed25519", "NotSupportedError")),
    },
  });
  onTestFinished(() => void vi.unstubAllGlobals());
}
