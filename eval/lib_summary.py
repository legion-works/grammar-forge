"""Summary/gate builder for run_all.sh — pure functions, unit-testable.

run_all.sh captures each step's output in a separate directory for each run
and records each step's shell status. This module parses THOSE log files
(never the live terminal) into headline metric values and derives a
four-state gate per step:

  "pass"    — the step ran, exited zero, and its metrics parsed
  "fail"    — the step ran and its own threshold said no (--require-exact
              failures, clean FP rate over --max-fp-rate)
  "skipped" — the step was never launched: a DECLARED precondition
              (missing corpus/venv, GF_SKIP_BENCHMARKS=1, GF_SKIP_RESTART=1)
              failed before the run
  "error"   — the step RAN but exited nonzero without a threshold verdict,
              or its metrics could not be parsed from its log

A missing/unparseable metric on a step that ran is "error", NEVER "skipped".
The gate requires every requested step to pass. Only the documented operator
opt-outs remove a step from the requested set.

CLI (invoked by run_all.sh):
  python3 lib_summary.py <status_tsv> <log_dir> <out_json> \
      <timestamp> <bridge_commit> <bridge_url> [--gate]

<status_tsv> lines: "<step>\t<status>\t<detail>". Exit code is 0 unless
--gate is given and the overall gate fails.
"""

from __future__ import annotations

import json
import re
import sys
from pathlib import Path

from lib_m2 import read_m2_sources

EXPECTED_STEPS = (
    "restart",
    "golden",
    "clean",
    "conll14",
    "bea19",
    "jfleg",
    "calibration",
)
_OPT_OUTS = {
    "restart": "GF_SKIP_RESTART=1",
    "conll14": "GF_SKIP_BENCHMARKS=1",
    "bea19": "GF_SKIP_BENCHMARKS=1",
}

# Keep the expected count for each public benchmark when the corpus is absent.
_CASE_CORPORA = {
    "golden": ("golden.jsonl", None),
    "clean": ("clean_corpus.jsonl", None),
    "conll14": ("benchmarks/conll14/official-2014.combined.m2", 1312),
    "bea19": ("benchmarks/bea19/ABCN.dev.gold.bea19.m2", 4384),
    "jfleg": ("jfleg_dev.jsonl", 754),
}

# Steps that carry no metrics by design (infrastructure, not instruments).
_INFRA_STEPS = {"restart"}

# Markers proving a nonzero exit was the step's OWN threshold verdict
# (gate "fail") rather than a crash (gate "error").
_THRESHOLD_FAIL_MARKERS = {
    "golden": "--require-exact:",
    "clean": "FAIL: fp_rate",
}

# Markers proving the step could not MEASURE (request errors): a gate that
# could not measure is "error", not "fail", even when the headline metric
# parsed (e.g. golden 0/125 against an unreachable bridge still prints its
# summary line + the --require-exact verdict).
_REQUEST_ERROR_MARKERS = {
    "golden": "] ERROR ",
    "clean": " request errors —",
    "conll14": "Request errors: ",
    "bea19": "Request errors: ",
    "jfleg": "Request errors: ",
}

_ARTIFACTS = [
    "results.json",
    "results.latency.json",
    "clean_corpus.runs.json",
    "benchmarks/conll14/conll14_results.json",
    "benchmarks/bea19/bea19_results.json",
    "jfleg_results.json",
    "calibration_results.json",
]


def _parse_golden(text: str) -> dict | None:
    m = re.search(r"GEC eval\s+—\s+(\d+)/(\d+) exact-match", text)
    if not m:
        return None
    return {"passed": int(m.group(1)), "total": int(m.group(2))}


def _parse_clean(text: str) -> dict | None:
    m = re.search(r"Clean-text FP eval — (\d+)/(\d+) flagged \(([\d.]+)%\)", text)
    if not m:
        return None
    return {
        "fp_count": int(m.group(1)),
        "total": int(m.group(2)),
        "rate": float(m.group(3)),
    }


def _parse_prf(label: str, text: str) -> dict | None:
    m = re.search(rf"{label}\s+F0\.5 = ([\d.]+)\s+\(P=([\d.]+) R=([\d.]+)\)", text)
    if not m:
        return None
    return {
        "p": float(m.group(2)),
        "r": float(m.group(3)),
        "f05": float(m.group(1)),
    }


def _parse_jfleg(text: str) -> dict | None:
    # Multi-run logs print one GLEU line per run; the LAST is the run
    # jfleg_eval.py itself reports as final.
    matches = re.findall(r"corpus GLEU = ([\d.]+)", text)
    if not matches:
        return None
    return {"gleu": float(matches[-1])}


def _parse_calibration(text: str) -> dict | None:
    matches = re.findall(r"ECE = ([\d.]+)", text)
    if not matches:
        return None
    return {"ece": float(matches[-1])}


_PARSERS = {
    "golden": _parse_golden,
    "clean": _parse_clean,
    "conll14": lambda t: _parse_prf("CoNLL-2014-test", t),
    "bea19": lambda t: _parse_prf("BEA-2019-dev", t),
    "jfleg": _parse_jfleg,
    "calibration": _parse_calibration,
}


def _read_log(info: dict) -> str:
    path = info.get("log")
    if not path:
        return ""
    p = Path(path)
    if not p.exists():
        return ""
    return p.read_text(errors="replace")


def _gate_step(name: str, info: dict, text: str) -> tuple[str, dict | None]:
    """Return (gate, metrics) for one step."""
    status = info.get("status", "")
    if status == "skipped":
        return "skipped", None

    ran_ok = status == "ok"
    if name in _INFRA_STEPS:
        return ("pass", None) if ran_ok else ("error", None)

    parser = _PARSERS.get(name)
    metrics = parser(text) if parser else None
    if parser and metrics is None:
        # The step ran but its headline never made it to the log.
        return "error", None
    error_marker = _REQUEST_ERROR_MARKERS.get(name)
    if error_marker and error_marker in text:
        return "error", metrics
    if ran_ok:
        return "pass", metrics
    marker = _THRESHOLD_FAIL_MARKERS.get(name)
    if marker and marker in text:
        return "fail", metrics
    return "error", metrics


def _corpus_sizes(root: Path) -> dict[str, int | None]:
    counts = {}
    for name, (relative, default) in _CASE_CORPORA.items():
        corpus = root / relative
        try:
            if corpus.suffix == ".m2":
                counts[name] = len(read_m2_sources(str(corpus)))
            else:
                with corpus.open(encoding="utf-8") as cases:
                    counts[name] = sum(bool(line.strip()) for line in cases)
        except FileNotFoundError:
            counts[name] = default
        except (OSError, UnicodeError):
            counts[name] = None
    return counts


def build_summary(steps: dict, case_sizes: dict[str, int | None] | None = None) -> dict:
    out: dict = {
        "steps": {},
        "requested_steps": [],
        "opt_outs": {},
        "unexpected_steps": sorted(steps.keys() - set(EXPECTED_STEPS)),
    }
    reached = attempted = expected = 0
    unknown_case_counts = []
    for name in EXPECTED_STEPS:
        info = steps.get(name, {})
        status = info.get("status", "not run")
        detail = info.get("detail", "")
        text = _read_log(info) if status not in ("not run", "skipped") else ""
        gate, metrics = _gate_step(name, info, text)
        entry: dict = {
            "status": status,
            "detail": detail,
            "gate": gate,
        }
        if status == "skipped" and _OPT_OUTS.get(name) == detail:
            out["opt_outs"][name] = detail
        else:
            out["requested_steps"].append(name)
            if status in ("ok", "warn") or status.startswith("fail(rc="):
                reached += 1
            if case_sizes is not None and name in _CASE_CORPORA:
                count = info.get("attempted", 0)
                size = case_sizes.get(name)
                entry["cases"] = {"attempted": count, "expected": size}
                attempted += count
                if size is None:
                    unknown_case_counts.append(name)
                else:
                    expected += size
                if gate == "pass" and (not size or count != size):
                    entry["gate"] = "error"
                    entry["detail"] = "case coverage incomplete"
        if metrics is not None:
            entry["metrics"] = metrics
        if info.get("log"):
            entry["log"] = info["log"]
        out["steps"][name] = entry
    out["coverage"] = {
        "stages_reached": reached,
        "stages_expected": len(out["requested_steps"]),
        "cases_attempted": attempted,
        "cases_expected": expected,
        "unknown_case_counts": unknown_case_counts,
    }
    return out


def overall_gate(summary: dict) -> bool:
    return not summary["unexpected_steps"] and all(
        summary["steps"][name]["gate"] == "pass" for name in summary["requested_steps"]
    )


def _main(argv: list[str]) -> int:
    gate_mode = "--gate" in argv
    args = [a for a in argv if a != "--gate"]
    if len(args) != 6:
        print(__doc__, file=sys.stderr)
        return 2
    status_tsv, log_dir, out_json, timestamp, bridge_commit, bridge_url = args

    steps: dict = {}
    for line in Path(status_tsv).read_text().splitlines():
        if not line.strip():
            continue
        parts = line.split("\t", 2)
        name = parts[0]
        if name in steps:
            steps[name] = {"status": "invalid", "detail": "duplicate status rows"}
            continue
        if name not in EXPECTED_STEPS:
            steps[name] = {"status": "invalid"}
            continue
        status = parts[1] if len(parts) > 1 else ""
        detail = parts[2] if len(parts) > 2 else ""
        log_path = Path(log_dir) / f"{name}.out"
        steps[name] = {
            "status": status,
            "detail": detail,
            "log": str(log_path) if log_path.exists() else None,
        }
    for name in _CASE_CORPORA:
        case_log = Path(log_dir) / f"{name}.cases"
        if case_log.exists():
            steps.setdefault(name, {})["attempted"] = len(case_log.read_bytes())

    summary = build_summary(steps, _corpus_sizes(Path(__file__).parent))
    ok = overall_gate(summary)
    payload = {
        "timestamp": timestamp,
        "bridge_commit": bridge_commit,
        "bridge_url": bridge_url,
        "artifacts": _ARTIFACTS,
        **summary,
        "overall_gate": "pass" if ok else "fail",
    }
    Path(out_json).write_text(json.dumps(payload, indent=2) + "\n")
    coverage = summary["coverage"]
    cases_expected = str(coverage["cases_expected"])
    if coverage["unknown_case_counts"]:
        cases_expected += (
            "+? (unknown: " + ", ".join(coverage["unknown_case_counts"]) + ")"
        )
    print("Requested stages: " + ", ".join(summary["requested_steps"]))
    print(
        f"STAGES reached {coverage['stages_reached']}/{coverage['stages_expected']}; "
        f"CASES ran {coverage['cases_attempted']}/{cases_expected}"
    )
    print(f"overall gate: {'pass' if ok else 'FAIL'}")
    if gate_mode and not ok:
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(_main(sys.argv[1:]))
