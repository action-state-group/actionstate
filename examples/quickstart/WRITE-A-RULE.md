# Write a rule and run it

This page runs your rule on 50 sample conversations. It does not yet cover running a rule on your own conversations.

## What a rule is

A rule is one test on recorded conversations. It has a name, a plain description and a condition. This page shows a rule that code checks from the records: no model reads anything.

## 1. Set up

Follow steps 1, 2, 6 and 7 of the [quickstart runbook](https://github.com/action-state-group/actionstate/blob/actionstate/v0.47.0/examples/quickstart/RUNBOOK.md). They install the tools and put 50 sample airline conversations into a book named `tau2`. Run the commands below in the same folder.

## 2. Write the rule

```bash
cat > my-rules.yaml <<'EOF'
spec_version: report-spec/v1
id: my-rules
version: 1
title: "My rules"
group_by: day
switches:
  out_of_scope_verdict: true
sources:
  - name: conversations
    kind: case
    fields:
      domain: case.domain
claims:
  - id: at_most_ten_tool_calls
    description: "each conversation used at most 10 tool calls"
    kind: forall
    source: conversations
    assert: "tool_call_count <= 10"
presentation:
  card: outcome
  title_template: "{title} \u2014 {period}"
EOF
```

In `assert`, a condition may read these fields of a conversation: `case_id`, `day` (the date you pass with `--date`, not when the conversation happened), `tool_call_count` (how many tool calls it made), `task_message_first`, `call_results_in_order` and `final_reply` (each `"yes"`, `"no"`, `"cannot_tell"` or `"not_applicable"`), and any field you name under `fields:`. It may use `==`, `!=`, `<`, `<=`, `>`, `>=`, `in`, `not in`, `and`, `or`, `not`, `+`, `-`, `*`, `/`, `%`, text, numbers and lists. It cannot call a function.

## 3. Run it

```bash
python3 judge/run_case_set.py --profile tau2 --spec my-rules.yaml \
  --date "$(date -u +%F)" --generated-at "$(date -u +%FT%TZ)" \
  --holder-checkpoint-key "$(jq -r .public_key checkpoint.json)" \
  --out ./my-report --seal > my-run.json
```

To try another limit, change the number in `assert`. The `id` and the `description` also say 10, so change them with it, or the rule's name will say one limit while it checks another. Running again with the same `--out` replaces the first report.

## 4. Check the page and open it

```bash
capsulectl book report check --profile tau2 --page ./my-report/report.html
```

It prints `"page":"match"` and `"bundle_verification":"VALID"`. Then open `my-report/report.html`.

## What the result shows, and what it does not

The page shows one rule check, **Not met**: at least one of the 50 conversations used more than 10 tool calls. This rule gives one answer for all 50 conversations together: **Met** only if every one of them used at most 10 tool calls. Running it this way cannot give a separate answer for each conversation. The page does not list which conversations used more than 10.

It shows the result the rule, as written, gave over the 50 sealed records on your machine, and the check in step 4 confirms this is the page your book sealed. The file leaves out the conversation text, so someone who has only this file cannot count the tool calls again. It does not show that the records are complete, that they were written when things happened (these sample records were added afterwards), or that 10 is the right limit. No outside party has signed or witnessed them, which is why the top of the page says **Incomplete**.

For rules that a model judges, see step 8a of the runbook.
