import os
import sys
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
