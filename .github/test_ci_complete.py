import re
import subprocess
from pathlib import Path

import pytest
import yaml


# ci-complete does not wait for the jobs of these filters.
ADVISORY_FILTERS = {"macos"}
FILTERED_JOBS = ("go", "harper-cgo", "proto", "docker", "clients", "gate-regressions")


@pytest.fixture(scope="module")
def jobs():
    workflow = Path(__file__).with_name("workflows") / "ci.yml"
    return yaml.safe_load(workflow.read_text())["jobs"]


def test_ci_complete_references_declared_changes_filters(jobs):
    referenced = set(
        re.findall(
            r"\bneeds\.changes\.outputs\.([\w-]+)",
            yaml.safe_dump(jobs["ci-complete"]),
        )
    )
    changes = jobs["changes"]
    assert referenced == set(changes["outputs"]) - ADVISORY_FILTERS

    filter_step = next(step for step in changes["steps"] if step.get("id") == "filter")
    filters = filter_step["with"]["filters"]
    if isinstance(filters, str):
        filters = yaml.safe_load(filters)
    assert referenced <= filters.keys()


def run_guard(jobs, job, result, filter_value):
    filter_name = "go" if job == "harper-cgo" else job
    values = {
        f"needs.{job}.result": result,
        f"needs.changes.outputs.{filter_name}": filter_value,
    }

    def substitute(match):
        expression = match[1]
        return values.get(
            expression, "success" if expression.endswith(".result") else "true"
        )

    guard = jobs["ci-complete"]["steps"][0]["run"]
    shell = re.sub(r"\$\{\{ ([\w.-]+) \}\}", substitute, guard)
    return subprocess.run(
        ["bash", "-ec", shell], capture_output=True, text=True, check=False
    )


@pytest.mark.parametrize("job", FILTERED_JOBS)
@pytest.mark.parametrize("output", ("false", "true", "", "False"))
def test_skipped_job_requires_explicit_false_filter(jobs, job, output):
    result = run_guard(jobs, job, "skipped", output)
    assert result.returncode == int(output != "false"), result.stdout


@pytest.mark.parametrize("job", ("changes", "secrets", *FILTERED_JOBS))
@pytest.mark.parametrize("conclusion", ("failure", "cancelled"))
def test_failure_and_cancellation_are_not_optional(jobs, job, conclusion):
    result = run_guard(jobs, job, conclusion, "false")
    assert result.returncode == 1, result.stdout


def test_required_native_job_runs_ort_tests(jobs):
    native = jobs["harper-cgo"]
    assert "harper-cgo" in jobs["ci-complete"]["needs"]
    assert native["env"]["CGO_ENABLED"] == "1"
    assert any(
        step.get("run")
        == "go test -race -count=1 -tags ORT ./internal/gector/... ./cmd/grammarforge/..."
        and "if" not in step
        and not step.get("continue-on-error")
        for step in native["steps"]
    ), "the required cgo job must run both ORT test packages"


def test_ort_test_step_uses_workspace_runtime(jobs):
    native = jobs["harper-cgo"]
    step = next(
        step for step in native["steps"] if step.get("name") == "Test ORT packages"
    )
    runtime_dir = "${{ github.workspace }}/bridge/native"
    assert step["env"].get("GF_ORT_LIB_DIR") == runtime_dir
    assert step["env"].get("LD_LIBRARY_PATH") == runtime_dir
    assert step["env"].get("CI", native["env"].get("CI")) == "true"
