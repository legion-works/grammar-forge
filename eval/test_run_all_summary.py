"""Tests for the run_all.sh reports and gate."""

import json
import os
import shutil
import subprocess
import sys
from pathlib import Path

import pytest

from lib_summary import build_summary, overall_gate

GOLDEN_PASS_LOG = """\
======================================================================
GrammarForge GEC eval  —  125/125 exact-match (100.0%)
======================================================================
"""

GOLDEN_FAIL_LOG = """\
======================================================================
GrammarForge GEC eval  —  123/125 exact-match (98.4%)
======================================================================

--require-exact: 2 failures → exit 1
"""

CLEAN_PASS_LOG = """\
Clean-text FP eval — 18/155 flagged (11.6%)
  golden     5/50
latency p50=140.1ms p95=300.0ms n=155
"""

CLEAN_FAIL_LOG = """\
Clean-text FP eval — 30/155 flagged (19.4%)
FAIL: fp_rate 19.4% > max 13.6%
"""

CONLL14_LOG = """\
============================================================
GrammarForge  CoNLL-2014-test  F0.5 = 60.53  (P=64.49 R=48.58)  over 1312 sents
============================================================
"""

BEA19_LOG = """\
============================================================
GrammarForge  BEA-2019-dev  F0.5 = 42.29  (P=42.93 R=39.91)  over 4384 sents  [regenerated-reference (errant-version-consistent)]
============================================================
"""

JFLEG_LOG = """\
============================================================
JFLEG dev  —  corpus GLEU = 0.4109  (+/- 0.0069)  95% CI [0.3911, 0.4308]  over 754 sentences
============================================================
"""

CALIBRATION_LOG = """\
============================================================
ECE = 0.0665
============================================================
"""


def _step(
    tmp_path: Path, name: str, status: str, log_text: str | None, detail: str = ""
):
    log = None
    if log_text is not None:
        log = tmp_path / f"{name}.out"
        log.write_text(log_text)
    return {"status": status, "detail": detail, "log": str(log) if log else None}


def test_build_summary_extracts_metrics_and_gates(tmp_path):
    steps = {
        "restart": _step(tmp_path, "restart", "ok", None),
        "golden": _step(tmp_path, "golden", "ok", GOLDEN_PASS_LOG),
        "clean": _step(tmp_path, "clean", "ok", CLEAN_PASS_LOG),
        "conll14": _step(tmp_path, "conll14", "ok", CONLL14_LOG),
        "bea19": _step(tmp_path, "bea19", "ok", BEA19_LOG),
        "jfleg": _step(tmp_path, "jfleg", "ok", JFLEG_LOG),
        "calibration": _step(tmp_path, "calibration", "ok", CALIBRATION_LOG),
    }
    s = build_summary(steps)["steps"]
    assert s["golden"]["gate"] == "pass"
    assert s["golden"]["metrics"] == {"passed": 125, "total": 125}
    assert s["clean"]["gate"] == "pass"
    assert s["clean"]["metrics"] == {"fp_count": 18, "total": 155, "rate": 11.6}
    assert s["conll14"]["metrics"] == {"p": 64.49, "r": 48.58, "f05": 60.53}
    assert s["bea19"]["metrics"] == {"p": 42.93, "r": 39.91, "f05": 42.29}
    assert s["jfleg"]["metrics"] == {"gleu": 0.4109}
    assert s["calibration"]["metrics"] == {"ece": 0.0665}
    assert all(v["gate"] == "pass" for v in s.values())


def test_skipped_step_is_skipped_not_error(tmp_path):
    steps = {
        "golden": _step(tmp_path, "golden", "ok", GOLDEN_PASS_LOG),
        "conll14": _step(tmp_path, "conll14", "skipped", None, detail="data missing"),
    }
    s = build_summary(steps)["steps"]
    assert s["conll14"]["gate"] == "skipped"
    assert "metrics" not in s["conll14"] or s["conll14"]["metrics"] is None


def test_ran_but_unparseable_is_error_never_skipped(tmp_path):
    # The step RAN (launched, produced a log) but its metrics cannot be
    # parsed — e.g. the bridge was unreachable and the script only printed
    # request errors. That is "error", NEVER "skipped".
    steps = {
        "golden": _step(
            tmp_path, "golden", "fail(rc=1)", "request error: ConnectionError(...)\n"
        ),
    }
    s = build_summary(steps)["steps"]
    assert s["golden"]["gate"] == "error"


def test_golden_request_errors_are_error_even_with_headline(tmp_path):
    # Against an unreachable bridge run_eval.py still prints its headline
    # (0/125) and the --require-exact verdict — but a gate that could not
    # MEASURE is "error", never "fail".
    log = (
        "GrammarForge GEC eval  —  0/125 exact-match (0.0%)\n"
        "[ 1|spelling] ERROR ConnectionError(...)\n"
        "--require-exact: 125 failures → exit 1\n"
    )
    steps = {"golden": _step(tmp_path, "golden", "fail(rc=1)", log)}
    s = build_summary(steps)["steps"]
    assert s["golden"]["gate"] == "error"


def test_threshold_not_met_is_fail_not_error(tmp_path):
    steps = {
        "golden": _step(tmp_path, "golden", "fail(rc=1)", GOLDEN_FAIL_LOG),
        "clean": _step(tmp_path, "clean", "fail(rc=1)", CLEAN_FAIL_LOG),
    }
    s = build_summary(steps)["steps"]
    assert s["golden"]["gate"] == "fail"
    assert s["golden"]["metrics"] == {"passed": 123, "total": 125}
    assert s["clean"]["gate"] == "fail"
    assert s["clean"]["metrics"] == {"fp_count": 30, "total": 155, "rate": 19.4}


def test_nonzero_exit_without_threshold_marker_is_error(tmp_path):
    # Metrics parsed, exit nonzero, but no threshold-fail marker: the step
    # crashed AFTER printing its headline — that's an error, not a fail.
    log = CONLL14_LOG + "Traceback (most recent call last):\n  boom\n"
    steps = {"conll14": _step(tmp_path, "conll14", "fail(rc=1)", log)}
    s = build_summary(steps)["steps"]
    assert s["conll14"]["gate"] == "error"


def test_report_marks_partial_measurements_as_error_even_with_a_score(tmp_path):
    log = CONLL14_LOG + "Request errors: 1\n"
    steps = {"conll14": _step(tmp_path, "conll14", "ok", log)}
    score = build_summary(steps)["steps"]["conll14"]
    assert score["gate"] == "error"
    assert score["metrics"]["f05"] == 60.53


def test_gate_rejects_incomplete_case_coverage_even_with_a_score(tmp_path):
    clean = _step(tmp_path, "clean", "ok", CLEAN_PASS_LOG)
    clean["attempted"] = 154
    summary = build_summary({"clean": clean}, {"clean": 155})
    assert summary["steps"]["clean"]["cases"] == {"attempted": 154, "expected": 155}
    assert summary["steps"]["clean"]["gate"] == "error"


def test_restart_step_has_no_metrics_requirement(tmp_path):
    steps = {
        "restart": _step(tmp_path, "restart", "ok", "restarted\n"),
        "golden": _step(tmp_path, "golden", "ok", GOLDEN_PASS_LOG),
    }
    s = build_summary(steps)["steps"]
    assert s["restart"]["gate"] == "pass"

    steps["restart"] = _step(tmp_path, "restart", "skipped", None, "GF_SKIP_RESTART=1")
    s = build_summary(steps)["steps"]
    assert s["restart"]["gate"] == "skipped"


def test_jfleg_multi_run_takes_last_gleu(tmp_path):
    log = (
        "JFLEG dev  —  corpus GLEU = 0.4000  (+/- 0.0069)  95% CI [0.39, 0.41]  over 754 sentences  [run 1/2]\n"
        "JFLEG dev  —  corpus GLEU = 0.4109  (+/- 0.0069)  95% CI [0.39, 0.43]  over 754 sentences  [run 2/2]\n"
    )
    steps = {"jfleg": _step(tmp_path, "jfleg", "ok", log)}
    s = build_summary(steps)["steps"]
    assert s["jfleg"]["metrics"] == {"gleu": 0.4109}


def test_overall_gate_pass_with_explicit_opt_outs(tmp_path):
    steps = {
        "restart": _step(tmp_path, "restart", "skipped", None, "GF_SKIP_RESTART=1"),
        "golden": _step(tmp_path, "golden", "ok", GOLDEN_PASS_LOG),
        "clean": _step(tmp_path, "clean", "ok", CLEAN_PASS_LOG),
        "conll14": _step(tmp_path, "conll14", "skipped", None, "GF_SKIP_BENCHMARKS=1"),
        "bea19": _step(tmp_path, "bea19", "skipped", None, "GF_SKIP_BENCHMARKS=1"),
        "jfleg": _step(tmp_path, "jfleg", "ok", JFLEG_LOG),
        "calibration": _step(tmp_path, "calibration", "ok", CALIBRATION_LOG),
    }
    assert overall_gate(build_summary(steps)) is True
    del steps["jfleg"]
    assert overall_gate(build_summary(steps)) is False
    steps["jfleg"] = _step(tmp_path, "jfleg", "skipped", None, "data missing")
    assert overall_gate(build_summary(steps)) is False


def test_empty_status_map_does_not_pass():
    assert overall_gate(build_summary({})) is False


@pytest.mark.parametrize("gate_mode", [False, True])
def test_cli_reports_reached_stages_and_attempted_cases(tmp_path, gate_mode):
    status = tmp_path / "steps.tsv"
    status.write_text("golden\tok\t\n")
    with Path(__file__).with_name("golden.jsonl").open(encoding="utf-8") as corpus:
        golden_count = sum(bool(line.strip()) for line in corpus)
    golden_log = (
        f"GrammarForge GEC eval  —  {golden_count}/{golden_count} exact-match (100.0%)\n"
    )
    _step(tmp_path, "golden", "ok", golden_log)
    (tmp_path / "golden.cases").write_bytes(b"\n" * golden_count)
    output = tmp_path / "summary.json"
    result = subprocess.run(
        [
            sys.executable,
            str(Path(__file__).with_name("lib_summary.py")),
            str(status),
            str(tmp_path),
            str(output),
            "timestamp",
            "commit",
            "fixture",
            *(["--gate"] if gate_mode else []),
        ],
        capture_output=True,
        text=True,
        check=False,
    )
    assert result.returncode == int(gate_mode)
    assert f"STAGES reached 1/7; CASES ran {golden_count}/" in result.stdout
    summary = json.loads(output.read_text())
    assert summary["steps"]["golden"]["cases"] == {
        "attempted": golden_count,
        "expected": golden_count,
    }
    assert summary["steps"]["clean"]["status"] == "not run"


def test_run_all_does_not_calibrate_a_previous_golden_result(tmp_path):
    eval_dir = tmp_path / "eval"
    eval_dir.mkdir()
    source = Path(__file__).parent
    for name in ("run_all.sh", "lib_summary.py", "lib_m2.py", "calibration_eval.py"):
        shutil.copy(source / name, eval_dir / name)
    (eval_dir / "run_eval.py").write_text("raise SystemExit(7)\n")
    (eval_dir / "clean_eval.py").write_text("raise SystemExit(7)\n")
    stale = [
        {
            "suggestions": [
                {"confidence": 1, "correct": True, "model": "fixture", "category": ""}
            ]
        }
    ]
    (eval_dir / "results.json").write_text(json.dumps(stale))
    result = subprocess.run(
        ["bash", str(eval_dir / "run_all.sh"), "http://fixture.invalid"],
        cwd=eval_dir,
        env={
            **os.environ,
            "GF_GATE": "1",
            "GF_SKIP_RESTART": "1",
            "GF_SKIP_BENCHMARKS": "1",
        },
        capture_output=True,
        text=True,
        check=False,
    )
    assert result.returncode == 1, result.stdout + result.stderr
    summary = json.loads((eval_dir / "run_all_summary.json").read_text())
    assert summary["steps"]["calibration"]["gate"] != "pass"
    assert "ECE =" not in result.stdout


def test_overall_gate_fails_on_any_fail_or_error(tmp_path):
    base = {
        "restart": _step(tmp_path, "restart", "ok", None),
        "golden": _step(tmp_path, "golden", "ok", GOLDEN_PASS_LOG),
        "clean": _step(tmp_path, "clean", "ok", CLEAN_PASS_LOG),
        "conll14": _step(tmp_path, "conll14", "ok", CONLL14_LOG),
        "bea19": _step(tmp_path, "bea19", "ok", BEA19_LOG),
        "jfleg": _step(tmp_path, "jfleg", "ok", JFLEG_LOG),
        "calibration": _step(tmp_path, "calibration", "ok", CALIBRATION_LOG),
    }
    assert overall_gate(build_summary(base)) is True
    base["clean"] = _step(tmp_path, "clean", "fail(rc=1)", CLEAN_FAIL_LOG)
    assert overall_gate(build_summary(base)) is False

    base["clean"] = _step(tmp_path, "clean", "fail(rc=2)", "boom, no metrics\n")
    assert overall_gate(build_summary(base)) is False


def _run_fake_bridge(tmp_path, gate_mode, fail_request=""):
    eval_dir = tmp_path / "eval"
    eval_dir.mkdir()
    source = Path(__file__).parent
    for name in (
        "run_all.sh",
        "lib_summary.py",
        "lib_eval_run.py",
        "lib_m2.py",
        "lib_edit_match.py",
        "lib_latency.py",
        "run_eval.py",
        "clean_eval.py",
        "jfleg_eval.py",
        "calibration_eval.py",
    ):
        shutil.copy(source / name, eval_dir / name)

    (eval_dir / "golden.jsonl").write_text(
        '{"id":1,"cat":"sva","input":"She go home every day.","golden":"She goes home every day."}\n'
    )
    (eval_dir / "clean_corpus.jsonl").write_text(
        '{"id":"c1","register":"golden","text":"Fine."}\n'
    )
    (eval_dir / "jfleg_dev.jsonl").write_text(
        '{"id":1,"input":"The cat sat on the mat.","refs":["The cat sat on the mat."]}\n'
    )
    (eval_dir / "sitecustomize.py").write_text("""\
import io
import json
import os
import urllib.request

def fake_bridge(request, timeout):
    assert request.full_url == "http://fixture.invalid/correct"
    payload = json.loads(request.data)
    with open("requests.jsonl", "a") as log:
        log.write(json.dumps(payload) + "\\n")
    suggestions = []
    if payload["text"] == "She go home every day.":
        if os.environ["FIXTURE_FAIL_REQUEST"] == "exit":
            os._exit(7)
        if os.environ["FIXTURE_FAIL_REQUEST"] == "timeout":
            raise TimeoutError("fixture request error")
        suggestions = [{"span": {"start": 4, "end": 6}, "replacement": "goes",
                        "model": "fixture", "confidence": 0.9}]
    result = {"original": payload["text"], "suggestions": suggestions, "score": 100}
    return io.BytesIO(json.dumps(result).encode())

urllib.request.urlopen = fake_bridge
""")
    result = subprocess.run(
        ["bash", str(eval_dir / "run_all.sh"), "http://fixture.invalid"],
        cwd=eval_dir,
        env={
            **os.environ,
            "PYTHONPATH": str(eval_dir),
            "GF_GATE": gate_mode,
            "GF_SKIP_RESTART": "1",
            "GF_SKIP_BENCHMARKS": "1",
            "FIXTURE_FAIL_REQUEST": fail_request,
        },
        capture_output=True,
        text=True,
        check=False,
    )
    summary = json.loads((eval_dir / "run_all_summary.json").read_text())
    requests = (eval_dir / "requests.jsonl").read_text().splitlines()
    return result, summary, requests


def test_run_all_fake_bridge_report_metrics_snapshot(tmp_path):
    result, summary, _ = _run_fake_bridge(tmp_path, "0")
    assert result.returncode == 0, result.stdout + result.stderr
    metrics = {
        name: step["metrics"]
        for name, step in summary["steps"].items()
        if "metrics" in step
    }
    assert json.dumps(metrics, sort_keys=True).encode() == (
        b'{"calibration": {"ece": 0.1}, "clean": {"fp_count": 0, "rate": 0.0, "total": 1}, '
        b'"golden": {"passed": 1, "total": 1}, "jfleg": {"gleu": 1.0}}'
    )


@pytest.mark.parametrize("gate_mode", ["0", "1"])
def test_run_all_fake_bridge_counts_requests_in_both_modes(tmp_path, gate_mode):
    result, summary, requests = _run_fake_bridge(tmp_path, gate_mode)
    assert result.returncode == 0, result.stdout + result.stderr
    assert summary["overall_gate"] == "pass"
    assert summary["requested_steps"] == ["golden", "clean", "jfleg", "calibration"]
    assert summary["opt_outs"] == {
        "restart": "GF_SKIP_RESTART=1",
        "conll14": "GF_SKIP_BENCHMARKS=1",
        "bea19": "GF_SKIP_BENCHMARKS=1",
    }
    assert "STAGES reached 4/4; CASES ran 3/3" in result.stdout
    assert len(requests) == 3


@pytest.mark.parametrize("failure", ["timeout", "exit"])
def test_run_all_counts_failed_requests_and_runs_later_stages(tmp_path, failure):
    result, summary, requests = _run_fake_bridge(tmp_path, "1", fail_request=failure)
    assert result.returncode == 1, result.stdout + result.stderr
    reached = 4 if failure == "timeout" else 3
    assert f"STAGES reached {reached}/4; CASES ran 3/3" in result.stdout
    assert len(requests) == 3
    assert summary["steps"]["golden"]["gate"] == "error"
    assert summary["steps"]["clean"]["gate"] == "pass"
    assert summary["steps"]["calibration"]["gate"] != "pass"
