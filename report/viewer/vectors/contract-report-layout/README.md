# Contract-report layout vectors

Shared vectors for the layout checker of
`docs/design/contract-report-custom-layouts.md` §4.1 and §4.2
(capsule-viewer#1231): the `contract-report-layout/v1` document, its closed
format, and the composition checks made against a Result at render time.

They are normative for every implementation of the checker. Today that is
the TypeScript checker (`ts/src/contract-report-layout.ts`) and the Go
reference (`go/presentation/layout.go`); both run every case in CI, and a
result that differs from a case is a bug in the implementation. The
TypeScript test generates them from literal documents
(`ts/test/helpers/layout-vectors.ts`):

```bash
cd ts && AAC_WRITE_VECTORS=1 npx vitest run test/contract-report-layout-vectors.test.ts
```

Without `AAC_WRITE_VECTORS` the same test checks that the committed files are
exactly what the generator writes.

The format and the catalog are internal in phase 1: no host pack may name a
layout, and these vectors are not a public contract yet.

## Files

- `catalog.json`: the internal catalog (`blocks_api`, the frames, the `when`
  values, the disclosure obligations, and each block's placement, parameters,
  dependencies and the obligations it satisfies). `go/presentation` holds an
  equal copy in code, and a test keeps the two equal.
- `test-catalog.json`: a catalog only the vectors use. It has a block of
  every parameter type, one allowed in `L0open`, a dependency, and view
  blocks, so every refusal code can be reached.
- `cases.json`: document cases. Each is `{name, note, catalog, shipped?,
  document, refusal?, base?, expect}`. `document` is the document's exact
  text (a duplicate member and a digest over exact bytes are only
  expressible as text). `expect` is `{valid: true, id, frame, sha256,
  blocks}` or the refusal `{code, pointer, obligation?}`. A negative's
  hand-written `refusal` must equal its `expect`, and its `base` names the
  positive it changes in one way. `shipped` lifts the reserved `aac.` prefix.
- `render.json`: the composition checks again at render time. Each is
  `{name, note, catalog, document, context: {case_set}, triggered?, expect}`
  where `triggered` lists the disclosure obligations the Result triggers
  (omitted: the ones every Result triggers). `expect` is `{valid: true,
  active}`, the pointers of the blocks that draw, or the refusal.

## Order of the checks

A document is refused with the first of these that applies: not JSON (also a
non-object, trailing text, nesting deeper than 32, and, in the Go checker only,
invalid UTF-8: the TS port takes an already decoded string); the first
duplicate member in document order; the document's own members (an unknown
member, then a missing or mistyped one, `layout_version`, `id`, the reserved
prefix, `blocks_api`, `frame`); each level in the order `L0open`, `L0`, `L1`,
`L2`, then each view in the order `day`, `contact`, `obligation`, entry by
entry (an unknown block, an unknown member, `when`, each parameter in
document order, placement, `L0open`, a frame the block does not allow,
repetition); and last, for each of the two kinds of Result (case set and
not), the dependencies, a home for every claim in `L1`, and the obligations
every Result triggers. A dependency is a block in the same level, counted only
when it draws for that Result.
