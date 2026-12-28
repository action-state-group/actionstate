# Business rules pack

Status: design for [actionstate#3836](https://github.com/action-state-group/actionstate/issues/3836);
the product reviewer agreed to the plan
([comment](https://github.com/action-state-group/actionstate/issues/3836#issuecomment-8138049286)). File references are to `main` at
d66b2ff98.

## 1. What is asked

A person or their agent orders from a seller and pays by invoice with a payment term. Today only the
retail pack can be admitted with `deal admit --pack`
(`deal/go/internal/deal/deal_pack.go:103-108`), and its `refundable-card` row refuses any order of
$10 or more that is not paid by a refundable card (`packs/admission-retail/pack-source.yaml:457-463`).
The baseline pack has no such row; its external path asks for answers instead of admitting.

## 2. The pack

`asg/admission_business/1.0.0`, modelled on the retail pack, with the same currencies. Two tiers: T0
holds no priced order; T1 holds every priced order, with no cap of the pack's own.

| Row | From | On fail | Reads |
|---|---|---|---|
| deny-list | T0 | NO | the person's deny list |
| adverse-adjudication | T0 | NO | final rulings in the person's own records, 180 days |
| no-conflicting-deal | T1 | LIMIT | the person's own records |
| buyer-limit | T1 | LIMIT | the limit stated for the order |
| card-verified, card-fresh, disputes-against | T1 | LIMIT | a History card, if the seller shows one |
| invoice-with-term | T1 | LIMIT | the opening's rail and the offer's payment term |

## 3. The new check

`deal.invoice_with_term` passes when the recorded rail is `invoice` and the payment term is not blank;
it fails for another rail or a missing or blank term, and is not read when no rail is recorded. The
rail is the opening's `recourse.rail`; the term is the offer's `terms.conditions.payment_term`. The
admission input gains `payment.term`, sent only under a business pack, so retail inputs are unchanged.
The check does not read the term's text, a due date or an invoice.

At pay time the rules run again on the checkout. The checkout names no term, so the term sealed at
admission is carried into that evaluation (`deal_admission.go:968` rebuilds the payment from the checkout). A rail other than `invoice` is refused, and the only
payment reference accepted is the merchant order number. The retail guard (external decisions refused,
approval withdrawal binding) is generalised to cover the business pack.

## 4. Cases

`packs/admission-business/fixtures/cases.json`, decided the same by the Go and Rust evaluators.

## 5. What is checked on the seller's papers, and what is not

`deal check` compares the item, quantity, price, deposit, currency, dates, place and agreed
`conditions` it is given, and pauses naming the old and new value
(`deal/go/internal/deal/deal_rules.go:1662-1702`, `:2081-2087`); it asks above the person's limit
(`:1949`). The bank account and the payment term are agreed as `conditions` and passed again at each
check. An installment is agreed as its own condition and checked as that condition, not against the
total quantity.

An agreed condition that a check does not pass again must not pass in silence. At a pay check the
check asks and names each omitted agreed condition; at other checks it lists them as not compared
without asking. Either way the readable result says "not compared", never that the papers match, and the
machine output lists the conditions asked about. Only a deal admitted under the business rules does this;
`termFieldDiffs` still skips an omitted value for every other deal. A bank account that first appears on the invoice and was never agreed is reported as
not compared; the skill agrees the account as a condition as soon as an offer or confirmation states one,
and passes it at every check, payment included. An order over the buyer's limit is refused at admission
as in retail, and the refusal names the limit, the amount and what the person can do.

Not checked: what a paper says beyond the fields passed (the plugin does not read it), a field not
passed, a field the offer never agreed, delivered quantities and credit notes.

## 6. Delivery

Two pull requests, because the plugin pins a released or merged engine: first the check in the Go and
Rust evaluators, the compiler schema and the profile; then the pack, its vectors, the plugin, the
skill and these tests.
