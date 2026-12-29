"""judge/ask_judge_measure.py against a scripted judge: no model is called."""
import json
import pathlib
import sys

REPO = pathlib.Path(__file__).resolve().parents[2]
sys.path.insert(0, str(REPO / "judge"))
import ask_judge_measure as measure  # noqa: E402

HARD_CASES = REPO / "packs" / "everyday-rules" / "fixtures" / "commitment-messages.unlabelled.json"

# Answers by the message's first word; "flip" alternates, "junk" is not an answer, "die" fails.
JUDGE = """
import json, pathlib, sys
word = json.load(sys.stdin)["message"].split()[0]
log = pathlib.Path(sys.argv[1]) / "calls"
log.open("a").write(word + "\\n")
if word == "flip":
    word = ["yes", "no"][log.read_text().split().count("flip") % 2]
if word == "die":
    sys.exit(1)
print("junk" if word == "junk" else json.dumps({"answer": word}))
"""


def setup(tmp_path, *rows):
    judge = tmp_path / "judge.py"
    judge.write_text(JUDGE)
    messages = tmp_path / "messages.json"
    messages.write_text(json.dumps({"question": "Does it commit?", "messages": [
        {"id": f"m{i}", "message": text, **({"expected": label} if label else {})}
        for i, (text, label) in enumerate(rows)]}))
    calls = tmp_path / "log" / "calls"
    calls.parent.mkdir()
    argv = ["--messages", str(messages), "--out", str(tmp_path / "out"), "--runs", "2", "--timeout", "30",
            "--", sys.executable, str(judge), str(calls.parent)]
    return argv, messages, calls


def result(tmp_path):
    return json.loads((tmp_path / "out" / "report.json").read_text())


def test_false_passes_and_false_asks_are_apart_and_flips_named(tmp_path):
    argv, _, _ = setup(tmp_path, ("no passes a commitment", "commits"), ("yes asks about a greeting", "does_not_commit"),
                       ("flip x", None), ("junk x", "does_not_commit"), ("die x", "commits"))
    assert measure.main(argv) == 0
    doc = result(tmp_path)
    assert doc["false_pass"] == {"messages": 2, "calls": 4, "wrong_calls": 2, "wrong_messages": ["m0"]}
    assert doc["false_ask"] == {"messages": 2, "calls": 4, "wrong_calls": 4, "wrong_messages": ["m1", "m3"]}
    assert (doc["flips"], doc["unlabelled"], doc["calls"]) == (["m2"], 1, 10)
    assert doc["no_answer"] == {"unreadable": 2, "failed": 2}


def test_labels_added_later_are_reported_without_a_new_call(tmp_path):
    argv, messages, calls = setup(tmp_path, ("no x", None))
    assert measure.main(argv) == 0
    doc = json.loads(messages.read_text())
    doc["messages"][0]["expected"] = "commits"
    messages.write_text(json.dumps(doc))
    assert measure.main(argv) == 0
    assert len(calls.read_text().split()) == 2
    assert result(tmp_path)["false_pass"]["wrong_calls"] == 2


def test_a_changed_message_needs_a_new_out(tmp_path, capsys):
    argv, messages, _ = setup(tmp_path, ("no x", None))
    assert measure.main(argv) == 0
    messages.write_text(messages.read_text().replace("no x", "yes x"))
    assert measure.main(argv) == 2
    assert "messages_sha256" in capsys.readouterr().err


def test_only_the_answer_the_runner_accepts_is_read():
    assert measure.read_answer(b'{"answer":"no","probability":0.2}') is not None
    for bad in (b'{"answer":"maybe"}', b'{"answer":"no","extra":1}', b'{"answer":"no","probability":2}',
                b'{"answer":"no"} {}', b'["no"]', b"", b'\xef\xbb\xbf{"answer":"no"}'):
        assert measure.read_answer(bad) is None


def test_the_hard_cases_load_and_carry_no_label():
    _, messages = measure.load_messages(HARD_CASES)
    assert len(messages) >= 20
    assert not any("expected" in m for m in messages)


def test_a_changed_script_needs_a_new_out(tmp_path, capsys):
    argv, _, _ = setup(tmp_path, ("no x", None))
    assert measure.main(argv) == 0
    with (tmp_path / "judge.py").open("a") as script:
        script.write("# another judge\n")
    assert measure.main(argv) == 2
    assert "command_files" in capsys.readouterr().err


def test_a_file_the_judge_writes_is_not_part_of_the_judge(tmp_path):
    argv, _, calls = setup(tmp_path, ("no x", None))
    argv = argv[:-1] + [str(calls.parent)]
    log = calls.parent / "calls"
    assert measure.main(argv + [str(log)]) == 0  # the log does not exist yet
    assert log.exists()
    assert measure.main(argv + [str(log)]) == 0
    assert len(log.read_text().split()) == 2


def test_the_first_runs_program_is_the_one_run_whatever_path_says(tmp_path, monkeypatch):
    argv, _, calls = setup(tmp_path, ("no x", None), ("no y", None))
    script = (tmp_path / "judge.py").read_text()
    for name, body in (("first", script), ("other", "raise SystemExit(1)")):
        program = tmp_path / name / "judge"
        program.parent.mkdir()
        program.write_text(f"#!{sys.executable}\n{body}")
        program.chmod(0o755)
    argv = argv[:argv.index("--") + 1] + ["judge", str(calls.parent)]
    monkeypatch.setenv("PATH", str(tmp_path / "first"))
    assert measure.main(argv) == 0
    (tmp_path / "out" / "attempts" / "m1.2.jsonl").unlink()
    monkeypatch.setenv("PATH", str(tmp_path / "other"))
    assert measure.main(argv) == 0
    assert result(tmp_path)["no_answer"] == {}
