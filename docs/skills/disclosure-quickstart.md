# Disclosure pack quickstart

A disclosure pack says what you answer when someone asks, to whom, and how often. This page goes from a first
source file to the compiled member.

`capsulectl book pack compile` does not compile this kind of pack; it answers
`scope.kind 'disclosure' is not supported by the Go compiler`. Use `compiler/pack_compile.py`, as below.

## 1. Set up

From the root of this repository, with Python 3:

```bash
python3 -m venv .venv
.venv/bin/pip install rfc8785 pyyaml
```

## 2. Write the source

```bash
mkdir -p my-disclosure
cat > my-disclosure/pack-source.yaml <<'YAML'
scope:
  kind: disclosure
pack_id: my-disclosure
pack_version: 0.1.0
title: My disclosure
statement: Anyone may ask for my checkpoints.
tiers:
  stranger:
    answers: [checkpoints]
    budget: {asks: 100, per: P7D}
  identified:
    answers: [checkpoints, history_card/2]
    budget: {asks: null, per: P7D}
  counterparty:
    answers: [checkpoints, history_card/2, record]
    budget: {asks: null, per: P7D}
max_request_bytes: 65536
YAML
```

- `tiers` has exactly `stranger`, `identified` and `counterparty`.
- `answers` lists what that tier is answered. Each tier has a ceiling; a name above it is refused, with the name.
- `budget` allows at most `asks` requests in any period `per`, a nonzero ISO 8601 duration in days, hours, minutes
  or seconds (not months or years); `asks: null` sets no limit. What the stranger tier lists is never counted:
  its budget, one shared by all strangers, counts their other requests
  ([profile section 4](../disclosure-pack-profile-v0.md)). So `asks: 100` above does not limit `checkpoints`.
- `max_request_bytes` is the largest request you read.

The names each tier may list are in `CEILING` in [disclosure_pack.py](../../compiler/disclosure_pack.py).

## 3. Check it

```bash
.venv/bin/python compiler/pack_compile.py validate my-disclosure/pack-source.yaml
```

It prints `"valid": true`, or every issue it found.

## 4. Compile it

```bash
.venv/bin/python compiler/pack_compile.py compile my-disclosure/pack-source.yaml --out my-disclosure/compiled
```

This writes `my-disclosure/compiled/compiled.json`, the `disclosure-pack/0` member, and prints its
`definition_digest`. The compiler adds the profile's seven private classes, each disclosed only to the party
entitled to it ([section 2.1](../disclosure-pack-profile-v0.md)), and marks every budget `placeholder: true`.

The compiled file is not yet a signed policy: it is the `policy` member of a `disclosure-policy/0` file, under the
[disclosure pack profile](../disclosure-pack-profile-v0.md). The demo pack
[ard-demo-disclosure](../../packs/ard-demo-disclosure/pack-source.yaml) is a worked example.
