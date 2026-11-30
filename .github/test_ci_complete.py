import re
import subprocess
import unittest
from pathlib import Path

import yaml


class CICompleteTest(unittest.TestCase):
    filtered_jobs = ("go", "harper-cgo", "proto", "docker", "clients", "gate-regressions")

    @classmethod
    def setUpClass(cls):
        workflow = Path(__file__).with_name("workflows") / "ci.yml"
        cls.jobs = yaml.safe_load(workflow.read_text())["jobs"]
        cls.guard = cls.jobs["ci-complete"]["steps"][0]["run"]

    def test_ci_complete_references_declared_changes_filters(self):
        referenced = set(
            re.findall(
                r"\bneeds\.changes\.outputs\.([\w-]+)",
                yaml.safe_dump(self.jobs["ci-complete"]),
            )
        )
        changes = self.jobs["changes"]
        self.assertSetEqual(referenced, set(changes["outputs"]))

        filter_step = next(
            step for step in changes["steps"] if step.get("id") == "filter"
        )
        filters = filter_step["with"]["filters"]
        if isinstance(filters, str):
            filters = yaml.safe_load(filters)
        self.assertFalse(
            referenced - filters.keys(), "ci-complete references missing path filters"
        )

    def run_guard(self, job, result, filter_value):
        filter_name = "go" if job == "harper-cgo" else job
        values = {f"needs.{job}.result": result,
                  f"needs.changes.outputs.{filter_name}": filter_value}

        def substitute(match):
            expression = match[1]
            return values.get(expression, "success" if expression.endswith(".result") else "true")

        shell = re.sub(r"\$\{\{ ([\w.-]+) \}\}", substitute, self.guard)
        return subprocess.run(["bash", "-ec", shell], capture_output=True, text=True, check=False)

    def test_skipped_job_requires_explicit_false_filter(self):
        for job in self.filtered_jobs:
            for output in ("false", "true", "", "False"):
                with self.subTest(job=job, output=output):
                    result = self.run_guard(job, "skipped", output)
                    self.assertEqual(result.returncode, int(output != "false"), result.stdout)

    def test_failure_and_cancellation_are_not_optional(self):
        for job in ("changes", "secrets", *self.filtered_jobs):
            for conclusion in ("failure", "cancelled"):
                with self.subTest(job=job, conclusion=conclusion):
                    result = self.run_guard(job, conclusion, "false")
                    self.assertEqual(result.returncode, 1, result.stdout)


if __name__ == "__main__":
    unittest.main()
