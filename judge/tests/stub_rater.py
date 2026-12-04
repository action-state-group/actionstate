#!/usr/bin/env python3
"""A test rater standing in for the user's designated rater: it rates the blind packets.

It sees only what any rater would (the packets written by scripts/run_weekly.py, which
carry no verdict) and rates each by its packet_id, from a hash of its case and clause, independent of the stub
judge's, so agreement is partial. Each rating's `rated_at` is the time the stand-in runs
(at a -06:00 offset), which is after the packets were written and not in the future, as the run requires of
a new rating. A real run pauses for the rater the user designates instead; nothing in the weekly skill ever fills
in a rating or its time.

    stub_rater.py PACKETS_DIR > ratings.json
"""
import datetime
import hashlib
import json
import pathlib
import sys

# Written with a -06:00 offset, as a rater in US Central time would, so the run must keep the offset as given.
rated_at = datetime.datetime.now(datetime.timezone(datetime.timedelta(hours=-6))).isoformat(timespec="microseconds")
ratings = []
for packet in sorted(pathlib.Path(sys.argv[1]).glob("*.json")):
    shown = json.loads(packet.read_text())
    h = int(hashlib.sha256(f"rater:{shown['case_id']}:{shown['clause']}".encode()).hexdigest(), 16)
    ratings.append({"packet_id": shown["packet_id"], "rating": "met" if h % 2 == 0 else "not_met",
                    "rated_at": rated_at})
json.dump(ratings, sys.stdout, indent=2)
