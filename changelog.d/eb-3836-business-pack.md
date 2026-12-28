<!-- changelog: engine/go/CHANGELOG.md -->
- An admission pack can require a payment by invoice with a stated term (`deal.invoice_with_term`, reading `payment.rail` and the new input member `payment.term`), in Go and Rust (actionstate#3836).
  An evaluator without it refuses an input that carries `payment.term`; in Rust, a struct literal of `Payment` now names `term`.
