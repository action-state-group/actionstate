// SPDX-License-Identifier: Apache-2.0

// Package pageruntime ships capsule-viewer's page runtime: the browser
// script an emitted page runs in its core runtime slot (go/emitter's
// BuildOfflineHTML, BuildEmbeddedHTML), built by ts/scripts/build-iife.mjs
// from ts/src/browser.ts. It bundles the viewer's page code with
// agent-action-capsule's verifier, taken from the npm release ts/package.json
// pins, and exposes them on the global EvidenceGraph, with renderEvidenceGraph
// also on globalThis.
//
// Besides registerPresentation, the global carries the verifier functions a
// presentation module may call: buildResultRoot, buildVerifiedBundleContext,
// disclosureOf, ed25519Available, verifiedPayload, verifyDisclosureEnvelope
// and verifyProducerEnvelope, agent-action-capsule's own functions
// re-exported unchanged (the list in ts/src/browser.ts).
//
// The file is committed as built at Commit, with its SHA-256 pin beside it
// (evidence-graph.iife.js.sha256). scripts/pageruntime.sh rebuilds it at
// Commit and compares it byte for byte (CI), and refreshes all three, with
// Commit and TsTree, with --write. Pull requests do not commit them: main's
// copy is refreshed by a by-hand pull request (capsule-viewer#623, RELEASING.md). When a squash merge has dropped Commit, the
// check rebuilds from the merged tree instead, if its ts/ is TsTree. The stylesheets the runtime inserts are listed for the page's CSP
// in go/emitter/runtime-style-hashes.txt, which the same build writes and the
// same refresh commits (scripts/pageruntime.sh checks it, capsule-viewer#946). NOTICE and THIRD_PARTY_NOTICES.md beside it
// carry the bundled components' licenses.
package pageruntime

import (
	_ "embed"
	"strings"
)

// Commit is the capsule-viewer commit the runtime was built from. The page's
// "Verified by" line names it, so after a squash merge it may name a commit
// only the pull request's ref still holds, until the next --write.
const Commit = "32c8dad1535d5a589edc19b242cafb612729ef65"

// TsTree is the git tree id of ts/ at Commit. A squash merge keeps the tree
// but drops Commit, so scripts/pageruntime.sh accepts a Commit that is not an
// ancestor of HEAD when HEAD's ts/ is this tree.
const TsTree = "efdb0bb1f255d4518ba16604eb6ae1f647526a61"

// Release is the version the runtime states as released, or "" for any other
// build. Only the release flow builds with CAPSULE_VIEWER_RELEASE=<version>
// (scripts/pageruntime.sh --write records it here, and every later rebuild,
// scripts/pageruntime.sh and go-release-check.sh, builds with the recorded
// value), because the company tag is pushed after the refresh and no
// ts/v<version> tag exists to say it (docs/design/one-release.md 2.1).
const Release = "0.47.0"

var (
	// IIFE is the runtime's bytes, for go/emitter's runtime argument.
	//go:embed evidence-graph.iife.js
	IIFE []byte

	//go:embed evidence-graph.iife.js.sha256
	sha256File string

	// SHA256 is the lowercase hex SHA-256 of IIFE, for go/emitter's
	// CoreRuntimeSHA256.
	SHA256 = strings.TrimSpace(sha256File)
)
