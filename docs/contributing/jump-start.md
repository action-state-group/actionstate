# Contributor jump-start

This page gets you from nothing to a first pull request. It has four parts: what the demo shows, how to run it on your own Mac, what you can work on, and what you do not get. Read the demo part first: it shows the whole cycle the code in this repository exists for, so the issues make sense afterwards.

## 1. What the ARD demo shows

The demo is a shopping deal between software agents, run in four Goose windows on your Mac. It is sample history on a simulated payment rail: no money moves, and you run every party, including the adjudicator. By default the demo sends checkpoints of its records to the hosted witness Action State Group runs, which time-stamps them; `ARD_WITNESS=off` turns that off.

Maya asks her agent for 200 conference badges by Friday, under 3,000 msat. Two sellers answer: Aldermoss Badge Works at 2,000 msat and Kestrelwick Badge Works at 1,000 msat, each with sample history of past deals. The cycle, in order:

1. **Discovery.** Maya's agent finds the sellers through ARD discovery (a registry lookup) and reads each seller's offer and its signed evidence commitment.
2. **History cards.** Each seller shares a History card: a signed summary of its deal history, including any disputes it lost. Maya checks the card with `capsulectl verify`. The history in it is still the seller's own record.
3. **Assessment and limits.** Rules run over the card and over Maya's own records of earlier deals (`capsule-engine`), and her spending limits are checked before she is asked to pay. A rule can refuse a seller outright, and a payment the rules only hold back becomes one question to her, listing every reason.
4. **Deal 1.** She buys from Kestrelwick, the cheaper one. Kestrelwick ships 150 of 200 badges and its own record says so.
5. **Dispute and ruling.** Maya disputes the delivery. The adjudicator window gathers each side's books and rules against Kestrelwick on that record alone, with no person deciding.
6. **Deal 2.** Kestrelwick's card now counts the lost dispute, and Maya's own records hold the ruling. Her rules say no to Kestrelwick and she buys from Aldermoss.

Every deal record in the demo is written by the code in this repository (`capsulectl-deal`, the `evidencebook` library and `capsule-engine`) and drawn by `capsule-viewer`; the demo's own scripts only drive them. The demo's design is in [`examples/ard/README.md`](../../examples/ard/README.md), and each step you type is in [`examples/ard/RUNBOOK.md`](../../examples/ard/RUNBOOK.md).

## 2. Run it on your own Mac

You need a Mac on Apple silicon with an internet connection and its password, and a model for the agents: a Claude Code subscription, else a ChatGPT account, else an API key. The set-up refuses any other machine, so the demo does not run on Windows, Linux or an Intel Mac. (On a Mac, if Goose misbehaves, item 8 of the RUNBOOK's [Troubleshooting](../../examples/ard/RUNBOOK.md#troubleshooting) runs both deals in one terminal with `demo.py run`.)

1. Open the Terminal app and run the set-up command under "Anyone outside Action State" in [RUNBOOK.md, "1. Set up, once"](../../examples/ard/RUNBOOK.md#1-set-up-once). Use that one: the `--main` variants are for our own runs. It installs the latest released set of tools and has you pick a model once.
2. Follow steps 2 to 8 of the RUNBOOK in order, then Run 1 onward in the four Goose windows. Each step names the command or the window, and its **Expect** line says what you should see.
3. The released set can word or lay out a page a little differently from what the RUNBOOK describes, so a small difference in wording is not a problem. If a screen shows something clearly different from an Expect line (an error, a missing window, a wrong fact), stop at that step and note which one: open an issue in this repository quoting the step and what you saw.

When you are done, run ["Shut down and reset"](../../examples/ard/RUNBOOK.md#shut-down-and-reset-after-run-16) at the end of the RUNBOOK (the reset with `--end-of-run`), so nothing keeps running. To start the demo over instead, use [step 3, "Quit Goose and reset"](../../examples/ard/RUNBOOK.md#3-quit-goose-and-reset).

## 3. What you can work on

Work comes from open issues in this repository's [issue list](https://github.com/action-state-group/evidencebook/issues). Issues labelled `help wanted` are chosen to be small, independent of our larger efforts, and doable with only the public repositories. Each carries a "how to start" comment: the files to change, how to see the problem, and the test or check to run.

The flow:

1. Comment on the issue that you are taking it, so two people do not do the same work.
2. Fork the repository and branch from `main`.
3. Make the change with a test in the same pull request, including the error path. A change you can see (a command, a page, an output) also adds a changelog fragment as [`changelog.d/README.md`](../../changelog.d/README.md) says.
4. Sign off each commit (`git commit -s`, the Developer Certificate of Origin) and write a conventional commit message such as `fix(compiler): ...`. Do not add AI attribution trailers to your commits.
5. Run [`scripts/pre-push.sh`](../../scripts/pre-push.sh) before you push (`--plan` lists the steps it would run). It checks formatting and the tests of what you touched. Commit first: it refuses uncommitted changes. It needs bash 4 or newer (`brew install bash` on a Mac). Do not run the whole suite: the pull request's CI does.
6. Open the pull request and say which issue it closes.

What to expect: our maintainers review every pull request. Our agents help with review; a maintainer decides. Nothing merges without that review and green required checks. A pull request from a fork cannot receive the secrets that two checks (`leak-lint` and `neutrality`) need, so both fail on it by design; a maintainer then re-creates your pull request on a branch of this repository, and the review goes on from there. [`CLAUDE.md`](../../CLAUDE.md) at the repository root lists the layout and the checks CI runs; its rules about adding a new component or format apply to you too. It also mentions our own tools and private issues (`asg-local-check`, `asg-agent-team-ethan`); you can skip those.

Side issues are the right place to start. Changes to the demo's scenario, to a published record format or to what a person is shown in a release are decided by the maintainers: open an issue and talk first.

## 4. What you do not get

Contributing needs only public material, and the following stay with us:

- **Our internal agents' working context.** The agents that triage, plan and review our work keep their notes, memory and conversations private. You work from the issue and the code; a maintainer answers questions on the issue or the pull request.
- **Private repositories.** Some of our repositories are not public. Nothing a `help wanted` issue asks for lives in one; if an issue seems to need one, say so on the issue instead of looking for access.
- **Keys and credentials.** No signing keys, tokens, API keys or accounts of ours. The demo runs on keys it generates on your Mac, and the model account it uses is your own.
- **Merge, release and service access.** Maintainers merge pull requests, publish releases and run our hosted services; contributing does not need or give access to any of these.

Never put a key, token or private link in an issue, a commit or a pull request. If you find a security problem, do not post the details publicly: report it privately through [GitHub's private vulnerability reporting](https://github.com/action-state-group/evidencebook/security/advisories/new).
