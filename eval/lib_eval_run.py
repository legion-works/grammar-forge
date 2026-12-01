import json
import os
import sys
import urllib.request
from pathlib import Path


def record_case_attempt() -> None:
    path = os.environ.get("GF_EVAL_CASE_LOG")
    if path:
        # Keep the count if the scorer stops before it can report results.
        with Path(path).open("ab") as coverage:
            coverage.write(b"\n")


def request_errors_fail_gate(count: int) -> bool:
    if count:
        print(f"Request errors: {count}", file=sys.stderr)
    return count > 0 and os.environ.get("GF_GATE") == "1"


def request_correction(bridge_url, text, source, *, timeout=60, advisory=False):
    payload = {"text": text, "source": source}
    if advisory:
        payload["advisory"] = True
    request = urllib.request.Request(
        f"{bridge_url}/correct",
        data=json.dumps(payload).encode(),
        headers={"Content-Type": "application/json"},
    )
    record_case_attempt()
    with urllib.request.urlopen(request, timeout=timeout) as response:
        return json.loads(response.read())


def parse_spelling_detection_flags(argv):
    advisory_flag = "--advisory"
    spelling_flag = "--spelling-detection"
    advisory = advisory_flag in argv
    detect_spelling = advisory or spelling_flag in argv
    remaining = [arg for arg in argv if arg not in {advisory_flag, spelling_flag}]
    return remaining, advisory, detect_spelling


def is_applyable_suggestion(suggestion) -> bool:
    return suggestion.get("applyable", True) is True


def apply_suggestions(text, suggestions):
    """Use reverse byte-offset order to keep earlier offsets valid."""
    result = bytearray(text.encode("utf-8"))
    for suggestion in sorted(
        suggestions, key=lambda s: s["span"]["start"], reverse=True
    ):
        if not is_applyable_suggestion(suggestion):
            continue
        start, end = suggestion["span"]["start"], suggestion["span"]["end"]
        if start < 0 or end > len(result) or start > end:
            continue
        result[start:end] = suggestion["replacement"].encode("utf-8")
    return result.decode("utf-8", errors="replace")


def span_underlined(start, end, suggestions):
    for suggestion in suggestions:
        left, right = suggestion["span"]["start"], suggestion["span"]["end"]
        # The spelling study also counts insertions at either boundary.
        if left < end and start < right or left == right and start <= left <= end:
            return True
    return False
