### Changed: a pay check's `proceed` says whether to pay, its `verdict` whether to ask

- Programs that drive `capsulectl deal check`: decide whether to ask the person by `verdict` ("pass" asks nothing, and a yes to it is refused), and whether to pay by `proceed`. A check that passes can answer `"proceed": false` with a `next`.

### Fixed

- A pay check says to proceed only when the payment would be taken.
