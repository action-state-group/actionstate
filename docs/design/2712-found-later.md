# "Found later": a payment nobody agreed through a deal (evidencebook#2712)

`deal audit-host` lists host actions with no deal record and seals nothing.
`deal found-later add` records one such payment afterwards. The words a person
reads are the issue's agreed text and its correction; this note is the record.

## The record

An ordinary evidence-book record, `producer_claim`, record type `found_later`,
in the shelf's log `deal/found-later`, signed and checkpointed with the store's
own keys. It is not an x-deal record: there is no profile or AAC change. The
log's name matches no deal or sale id, so no deal reader takes it for a deal,
and `deal node` refuses every `deal/` book. No History, copy or export carries
it.

The statement, `found-later/v0`, has a closed set of members:

| Member | Meaning |
|---|---|
| `schema` | `found-later/v0` |
| `source` | `muse_stripe_link` or `goose_activity` |
| `source_id` | the host's id for the row |
| `source_at` | the row's time, the host's own word |
| `found_at` | when it was recorded, this computer's clock |
| `merchant_domain` | optional |
| `amount_minor`, `amount_kind`, `currency` | all three or none; `amount_kind` is `charged` (a purchase only), `listed` (an exact amount on anything else) or `ceiling` |
| `status` | `succeeded`, `failed`, `declined`, `expired` or `unknown` |
| `observed` | `action` or `approval` |
| `reference_sha256` | optional |
| `earlier_check` | optional: `deal_id`, `step`, `at` of the latest earlier `deal check` of the same action, amount, currency and shop |

There is no member for an item, a refund, an offer, a seller, a signature or
an approval by the person. The title and lines are derived, never stored. Among them: the first line says it
was not checked, or names the earlier check; a status of paid, declined, expired or failed,
and the date (not an approval's), are said as the list's word (#4326); a card whose charge
is not known (not one that is declined or expired) says after its status where
to find it out, and every card but a declined or expired one says that whether
the order went through is not known (#4326). A listed amount on such a card
also says that the amount charged is not known.

## What a reader checks

It is the user's own store, read on the machine that wrote it: the shelf checks
the log against its records when it opens it, and, as for the store's other
books, no per-record signature is re-checked. No command exports the record, so
there is no third party's verification of it. A reader then checks the record
type and `producer_claim`, and the statement: every member exactly
named, none unknown, empty or null, no earlier check after the row, the enums, a domain that
looks like a host name, RFC 3339 times, a non-negative amount with a 3-letter
currency, and a `muse_stripe_link` row only as an `approval` with a `ceiling`.
A reader that does not know the record type shows a generic record.

A reader shows no record until a checkpoint covers it.

## Updates

A row recorded as outcome not known or approval seen is updated when the list
later shows another outcome (#2814): a second record for the same source and id
is sealed and nothing is rewritten. It may change the status (never back to not
known) and the amount; the shop and the currency stay, and every check of `add`
runs again. The latest record counts, and its card says after the status when
it changed and what was first recorded. A record that may not follow the one
before it is an error to a reader. The earlier record stays in the log, and
`show` and `list` name it beside the latest one (`earlier_record_id`). The
card's "Updated" date is the day the second record was sealed, not a time the
host reports.

## Which rows

A `pay` row inside the period that the audit matches to no deal step. A row is
a purchase only for a `goose_activity` action that `succeeded`: what
`succeeded` means in Muse's list is not known (actionstate-muse#432).

## The page

`found-later show --html FILE` writes the card of one record to a new file
(#4326): the title, every line in order and the host's id under details, from
the same card the command prints. It is a small static page with the deal
page's theme, no script and no request to anywhere. It is not the receipt
writer's page, which would make it look like a checked receipt, and it carries
no seal or mark. It is the user's own: there is no copy for someone else in the
first version, since a sent page would be a claim about a shop that its reader
cannot check.

## Judged and not chosen

A step on a deal (a flag on a deal, which the agreed text refuses), and a new
x-deal-v1 record type (a closed profile in three languages, whose books open
with an agreement).

## Not here

A page drawn by the viewer, and the Muse and Goose callers.
