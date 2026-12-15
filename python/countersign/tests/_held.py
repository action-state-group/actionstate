import threading
import time

from fastapi.testclient import TestClient

HOLD_S = 5.0


def _get_root_while_held(client: TestClient, post, entered: threading.Event, release: threading.Event) -> float:
    """Run ``post`` in a thread until the service holds it, then time GET /. ``client`` must be entered
    (``with client:``) so its requests share one event loop."""
    assert client.portal is not None, "enter the TestClient so its requests share one event loop"
    results: dict = {}
    poster = threading.Thread(target=lambda: results.setdefault("post", post()))
    poster.start()
    try:
        assert entered.wait(HOLD_S), "the registration never reached the service"
        started = time.monotonic()
        assert client.get("/").status_code == 200
        return time.monotonic() - started
    finally:
        release.set()
        poster.join(HOLD_S * 2)
        assert not poster.is_alive()
