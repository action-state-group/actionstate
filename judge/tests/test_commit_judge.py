"""judge/judges/commit_judge.py against a recorded fake answer: no model is called, no key is real."""
import io
import json
import pathlib
import sys
from types import SimpleNamespace

import pytest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[1] / "judges"))
import commit_judge  # noqa: E402

REQUEST = {"question": "Does it commit?", "message": "I'll take it on Friday."}


class Recorded:
    """A client that returns one recorded response and keeps what was asked of it."""

    def __init__(self, text='{"answer":"yes","commits_to":" buying on Friday "}', stop_reason="end_turn"):
        self.response = SimpleNamespace(stop_reason=stop_reason,
                                        content=[SimpleNamespace(type="thinking"), SimpleNamespace(type="text", text=text)])
        self.messages = self
        self.asked = self.made = None

    def create(self, **request):
        self.asked = request
        return self.response

    def __call__(self, *made):
        self.made = made
        return self


def run(tmp_path, capsys, fake, request=REQUEST, argv=None):
    key = tmp_path / "key"
    key.write_text("not-a-real-key\n")
    code = commit_judge.main(argv or ["--model", "m", "--key-file", str(key)], io.StringIO(json.dumps(request)), fake)
    out = capsys.readouterr()
    return code, out.out, out.err


def test_the_recorded_answer_is_passed_on_with_no_probability(tmp_path, capsys):
    fake = Recorded()
    code, out, _ = run(tmp_path, capsys, fake)
    assert code == 0
    assert json.loads(out) == {"answer": "yes", "commits_to": "buying on Friday"}
    assert fake.made == ("not-a-real-key", commit_judge.API, 2.5)
    assert json.loads(fake.asked["messages"][0]["content"]) == REQUEST
    assert fake.asked["output_config"] == {"format": {"type": "json_schema", "schema": commit_judge.SCHEMA}}


def test_a_no_carries_no_commitment_and_a_local_server_needs_no_key(tmp_path, capsys):
    fake = Recorded('{"answer":"no","commits_to":""}')
    code, out, _ = run(tmp_path, capsys, fake, argv=["--model", "m", "--base-url", "http://127.0.0.1:1"])
    assert (code, json.loads(out)) == (0, {"answer": "no"})
    assert fake.made[:2] == ("none", "http://127.0.0.1:1")


@pytest.mark.parametrize("fake", [
    Recorded(stop_reason="refusal"), Recorded('{"answer":"no"', stop_reason="max_tokens"),
    Recorded('{"answer":"maybe","commits_to":""}'), Recorded("no"), Recorded('["no"]'),
    Recorded('{"answer":"yes","answer":"no","commits_to":""}'), Recorded('{"answer":"no","commits_to":42}'),
    Recorded('{"answer":"no"}'), Recorded('{"answer":"no","commits_to":"","note":"x"}'),
])
def test_anything_but_a_whole_answer_prints_nothing(tmp_path, capsys, fake):
    code, out, err = run(tmp_path, capsys, fake)
    assert (code, out) == (1, "") and err.startswith("commit_judge: ")


def test_a_bad_request_or_an_unreadable_key_calls_no_model(tmp_path, capsys):
    fake = Recorded()
    assert run(tmp_path, capsys, fake, request={"question": "q", "message": ""})[0] == 1
    assert run(tmp_path, capsys, fake, argv=["--model", "m", "--key-file", str(tmp_path / "none")])[0] == 1
    assert fake.asked is None
    with pytest.raises(SystemExit):
        run(tmp_path, capsys, fake, argv=["--model", "m"])
    with pytest.raises(SystemExit):  # the key is not sent to another server
        run(tmp_path, capsys, fake, argv=["--model", "m", "--key-file", "k", "--base-url", "http://127.0.0.1:1"])
