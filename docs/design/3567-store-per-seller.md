# A separate store per seller (#3567)

Status: proposal. Nothing here is built until it is read.

## The rule and the test

By default a person's agent shows a different record key to each seller (Steven, 2026-12-26). A record key alone does
not do it: the buyer's agreement also carries the checkpoint key and the shelf log id (`deal/go/open.go:470-471`), and
every Capsule carries the profile's name as its `operator` (`deal/go/internal/deal/deal_shelf.go:157-159`). So four
things change together, per seller: **record key, checkpoint key, log id, operator name**.

Every signing identity is per seller, not only the record key: an ML-DSA store also has an Ed25519 signer, which
signs answers and History cards (`deal/go/internal/deal/deal_shelf.go:123,158-159`). A new seller store never copies an
existing key: `deal init --signing-key-file` and `--checkpoint-key-file` can (`deal/go/internal/deal/deal.go:1496-1497`),
and the per-seller path does not use them.

The offerer's evidence address (`ask.url`, `ask.digest`, `deal/go/dealprofile/xdealv1/types.go:188-193`) is a fifth
value that can repeat: a buyer who makes offers must give each seller its own address, or none.

Test of the built thing: two sellers put their full copies of a deal with the same buyer side by side and find none of the
five (record key, checkpoint key, log id, operator name, evidence address) in both, nor any other value that identifies
the buyer, apart from what the buyer gave each to deliver and to pay. Protocol constants, roles and a shared pack digest
are the same for any buyer and do not count. It is described as "your records do not match
across sellers", never "sellers cannot match you": the paying account can still show.

The test covers: the first enquiry, offers in both directions, a kept key, an ML-DSA store, the evidence address, a
second purchase from a seller of the old store, two sellers who send the same deal id, and a restore from backup.

## Shape

One **store per seller**, not many keys inside one store. A shelf has one signer, one record identity, one checkpoint
key, one cadence log and one operator (`capsule-evidence` `go/store/shelf.go:42-57`, v0.13.1). A store per seller keeps
all of that as it is, record format and readers included.

- **capsule-evidence, first.** A way to derive a seller's keys, log id and operator name from one kept secret, and to
  open a set of such stores as one person's: list them, open one, run the cadence of each.
- **deal tools, second.** A deal is opened in its seller's store, chosen before the first signature or shown key (below) and
  fixed for the deal. Commands that take `--deal` find the store by deal id. Listings and `status` read across stores.

**The seller is chosen before anything of the person's is signed or shown**, the first enquiry included: an offer sent
to a buyer names the buyer's key (`deal/go/open.go:440-441`), and a message fixes it (`docs/design/3410-kind1-signed-messages.md:89-91`),
so it cannot be swapped afterwards. The person therefore gets a new key to give out per seller, before the seller sends
anything that names one.

Which store: the one for the seller the person names. A seller's key is the only identity the tool has for them before
agreement; how two shops under one owner, or one shop with a new key, are treated is open. A deal id is chosen by the
offerer (`deal/go/dealprofile/x-deal-v1/PROFILE.md:62`), so two stores can hold the same one: a command that finds it in
more than one store writes nothing and asks which seller.

## Keys from one secret

One root secret, kept with the profile's keys. Each seller's Ed25519 signer (which is also the record key, except in an
ML-DSA store, where the record key is a second one), checkpoint key, log id and operator name are derived from it and a random seller index, each with its own label, so no two can be computed from
each other without the root. Each store keeps its index and checks at open that its keys derive from the root; a store
that does not match is refused. A backup needs the root and the stores. The keys of stores made before this (signing,
checkpoint and the optional ML-DSA seed) stay in the backup as today.

ML-DSA: the 32-byte record seed (`internal/plugin/recordkey/recordkey.go:32-39`) is derived the same way.

Keys are already derived for a deal's fingerprints (`deal/go/dealprofile/keys.go:195-207`); no derivation of signing
keys exists. The function and its labels need a written test vector before use.

## What the witness sees

Today one cadence log per profile (`deal/go/internal/deal/deal.go:1363-1367`). With a store per seller: one log per
seller, each registering under its own key and log id. The witness does not learn from the records that they are one
person's, but it can see the same network address and matching tick times. Jitter per store and a host that stamps for
many people reduce this; neither is proved to hide it. So the claim stays about sellers, not about the witness.

The cost grows with the number of sellers: each store registers its own log and checkpoints its active logs on each
tick. With a host, the witness registers the host's checkpoint instead (`deal/go/internal/deal/deal_host.go:57`).

## Old deals

The existing store stays as it is and stays readable; its deals finish in it, under its keys. Nothing is re-signed or
moved. The line is per deal, not per seller: a new deal goes to a seller store by default, also with a seller of the old
store, and keeping the old identity is the person's explicit choice. Old deals stay matchable among the sellers who
hold the old keys.

## The History card

A card is counted from one shelf's deals (`deal/go/internal/deal/deal_standard_history3.go:117-137`) and signed by that
shelf's signer. With a store per seller, one card covers one seller.

The person chooses per card (Sherlock, 2026-12-26); which choices exist is asked of Steven:

- "This shop only": the deals in that shop's store. A new shop has none, so there the real choice is all or nothing.
- "All my deals": the person is told, "The shop that gets this card can then match you with your records at your other
  sellers." Only the shop that gets the card learns it.

No card that picks some sellers in version 1. Every card says what it covers, to the shop too: "covers this person's
deals with {n} sellers they chose to show; other deals may exist." No card reads as a whole history.

**Today's card format has no place for this.** A card's members are a fixed list per derivation and any other member is
refused (`internal/plugin/standardhistory/standardhistory.go:246-266,1570-1578`); none holds a number of sellers or a
sentence. It needs a new derivation (`standard_history/10`), with `{n}` as a member and the sentence as the reader's
wording, and a way to count a card over several stores, which does not exist either.
A reader that does not know a derivation refuses its card, so readers ship before anything writes the new one.

## Not covered

The delivery address, name, contact and the paying account are given to the seller to do the deal. No key change hides
them.
