# capsule-engine (Rust)

The Rust port of capsule-engine's guard and admission evaluator: it loads the
`asg/inference` pack, decides an agent action against an operator's policy
profile, and evaluates admission, the same way as the Go and Python
implementations (the shared conformance vectors are under `vectors/engine/`
in the [repository](https://github.com/action-state-group/actionstate)).

The pack and definition files it embeds are a copy of `engine/go/packs`
under `packs/`; the crate's tests fail when the copy and the Go tree differ.

Licensed under Apache-2.0.
