// SPDX-License-Identifier: Apache-2.0
// The in-browser renderer the emitted page runs. It is published only as
// dist/evidence-graph.iife.js (`npm run emitter:iife`), which exposes
// renderEvidenceGraph, and not as a package export. It bundles
// @action-state-group/agent-action-capsule (0.9.0 or later) and
// @action-state-group/cll, each through its own browser entry, by plain
// package resolution. The Go module ships the build as go/pageruntime.
export * from "./evidence-graph-view.js";
export * from "./contract-report.js";
export * from "./contract-report-wording.js";
export { conversationStatus } from "./outcome-report-view.js";
export { obligationStatus, rowStatus } from "./compliance-view.js";
export * from "./presentation-mount.js";

// The verifier functions a presentation module may call on the runtime's
// global (EvidenceGraph), beside registerPresentation: agent-action-capsule's
// own functions, re-exported by name and unchanged, so a module verifies with
// the same verifier the page does (ed25519Available is its check that the
// browser can verify Ed25519 signatures; buildResultRoot is its Result
// reader, which the Show-evidence component, static/show_evidence.js, draws
// from; buildVerifiedBundleContext verifies a bundle a module carries inside
// the one the page verified, such as each member of a composed/v1 bundle,
// capsule-viewer#167). This list is the runtime's contract
// with presentation modules: a name is added here only from
// agent-action-capsule's verifier, and removing one breaks the modules that
// call it.
export {
  buildResultRoot,
  buildVerifiedBundleContext,
  disclosureOf,
  ed25519Available,
  verifiedPayload,
  verifyDisclosureEnvelope,
  verifyProducerEnvelope,
} from "@action-state-group/agent-action-capsule";

// The reader's ML-DSA keys a bundle was verified with, for a module that verifies a copy the bundle carries (#1428).
export { candidateKeysOf } from "./candidate-keys.js";

// The reader's own witness list, and the History card's witness standing under
// it (static/standard_history_card.js; capsule-viewer#183). The check is
// agent-action-capsule's checkAnchorWitnessed, unchanged; the module calls
// readerAnchorWitness and verifies nothing itself.
export {
  readerAnchorWitness,
  readerWitnessPolicy,
  setReaderWitnessPolicy,
} from "./reader-witnesses.js";

// The deal receipt's check a module may not run (capsule-viewer#214;
// evidencebook-deal#94, 9b frame 8): a Lightning settlement's preimage
// against its payment hash (lightning-v0 `preimage_verified`). A deal
// bundle's parent-log witness is agent-action-capsule's to check, in the
// context's strict result (`parentWitness`), so the runtime has no check of
// its own for it (capsule-viewer#237).
export { paymentPreimageCheck } from "./payment-preimage.js";

// The History card's card_registered (capsule-viewer#342; standard-history-v0
// section 13): AAC's checkCardRegistered over the card statements the block
// carries, under the reader's own witness list. Existence at a time only.
export { readerCardRegistered } from "./card-registered.js";

// A deal copy's standalone report (x-deal-report/v0), checked as capsulectl
// deal verify checks it (capsule-viewer#397): the receipt module reads the
// report only once this says "pass". Built from agent-action-capsule's
// envelope and disclosure checks; the module verifies nothing.
export { dealStandaloneReport } from "./deal-standalone-report.js";

// The History card's signature (capsule-viewer#211; rule F4.7): the context's
// own strict verdict for the root record, which the module draws and does
// not decide.
export { readerCardSignature } from "./card-signature.js";

// The History view (capsule-viewer#247): a scripted page draws it with
// renderHistoryView; it verifies nothing, its caller does.
export {
  historyViewHtml,
  historyViewStyles,
  renderHistoryView,
} from "./history-view.js";

// The History view as a presentation module over the x-standard-history/v0
// bundle (capsule-viewer#478). Not registered by default: it reads the same
// bundles as the module-slot History card (capsuleviewer.standard-history/v0),
// so a page registers one of the two, with
// EvidenceGraph.registerPresentation(EvidenceGraph.historyViewModule).
export {
  buildHistoryViewModel,
  historyViewModelJson,
  historyViewModule,
} from "./history-view-module.js";

// The sent-History page as a presentation module over the
// x-history-selection/v0 bundle (capsule-viewer#524 row 8). Not registered by
// default: a page registers it with
// EvidenceGraph.registerPresentation(EvidenceGraph.historySelectionModule).
export {
  buildHistorySelectionModel,
  historySelectionModelJson,
  historySelectionModule,
} from "./history-selection-module.js";
// The Checkup (capsuleviewer.report.checkup/v0) over an actionstate.checkup/v0
// record (actionstate#3187). Not registered by default: a host registers it,
// EvidenceGraph.registerPresentation(EvidenceGraph.checkupModule).
export { checkupModule } from "./checkup-module.js";
