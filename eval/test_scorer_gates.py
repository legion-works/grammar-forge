import io
import json
import os
import runpy
import subprocess
import sys
import urllib.request
from pathlib import Path
from types import SimpleNamespace

import pytest

import bea19_eval
import calibration_eval
import clean_eval
import conll14_eval
import jfleg_eval
import run_eval
import typo_eval
from lib_summary import build_summary


@pytest.fixture
def fake_bridge(monkeypatch):
    calls = []

    def urlopen(request, timeout):
        assert request.full_url == "http://fixture.invalid/correct"
        body = json.loads(request.data)
        calls.append(request.data)
        if body["text"].startswith("Broken"):
            raise TimeoutError("fixture request error")
        response = {"original": body["text"], "suggestions": [], "score": 100}
        return io.BytesIO(json.dumps(response).encode())

    monkeypatch.setattr(urllib.request, "urlopen", urlopen)
    return calls


def _prepare_scorer(scorer, tmp_path, monkeypatch, second_sentence):
    monkeypatch.setattr(sys, "argv", [scorer.__file__, "http://fixture.invalid"])
    monkeypatch.setitem(sys.modules, "errant", None)
    monkeypatch.setattr(scorer, "HERE", tmp_path)
    monkeypatch.setattr(scorer, "RESULTS_FILE", tmp_path / "scores.json")
    good = "This is a good sentence."
    if scorer is jfleg_eval:
        (tmp_path / "jfleg_dev.jsonl").write_text(
            "".join(
                json.dumps({"id": i, "input": text, "refs": [text]}) + "\n"
                for i, text in enumerate([good, second_sentence])
            )
        )
    else:
        gold = tmp_path / "gold.m2"
        gold.write_text(f"S {good}\n\nS {second_sentence}\n\n")
        monkeypatch.setattr(scorer, "GOLD", gold)
        tool = tmp_path / "compare"
        if scorer is conll14_eval:
            tool.write_text("#!/bin/sh\nprintf 'Precision: 1\nRecall: 1\nF_0.5: 1\n'\n")
            monkeypatch.setattr(scorer, "M2SCORER", tool)
            monkeypatch.setattr(scorer, "word_tokenize", str.split)
            (tmp_path / "benchmarks" / "conll14").mkdir(parents=True)
        else:
            tool.write_text("#!/bin/sh\nprintf 'TP FP FN P R F0.5\n1 0 0 1 1 1\n'\n")
            monkeypatch.setattr(scorer, "BEA", tmp_path)
            monkeypatch.setattr(scorer, "ERRANT_PARALLEL", "/bin/true")
            monkeypatch.setattr(scorer, "ERRANT_COMPARE", tool)
            sys.argv.append("--legacy-gold")
        tool.chmod(0o755)


@pytest.mark.parametrize("mode", ["off", "on"])
@pytest.mark.parametrize(
    "scorer, expected",
    [
        (conll14_eval, rb'{"text": "Caf\u00e9.", "source": "conll14"}'),
        (bea19_eval, rb'{"text": "Caf\u00e9.", "source": "bea19"}'),
        (typo_eval, rb'{"text": "Caf\u00e9.", "source": "languagetool"}'),
        (run_eval, rb'{"text": "Caf\u00e9.", "source": "eval"}'),
    ],
    ids=["conll14", "bea19", "typo", "run_eval"],
)
def test_scorer_request_body_bytes(
    scorer, expected, mode, tmp_path, monkeypatch, fake_bridge
):
    flags = ["--advisory"] if mode == "on" else []
    if scorer in (conll14_eval, bea19_eval):
        _prepare_scorer(scorer, tmp_path, monkeypatch, "Café.")
        scorer.GOLD.write_text("S Café .\n\n", encoding="utf-8")
        monkeypatch.setattr(
            scorer,
            "report_spelling_detection",
            lambda *_: {"underlined": 0, "total": 0},
        )
        sys.argv.extend(flags)
        assert scorer.main() == 0
        report = json.loads(scorer.RESULTS_FILE.read_bytes())
        assert ("spelling_detection" in report) == (mode == "on")
    else:
        inputs = tmp_path / "inputs.jsonl"
        if scorer is typo_eval:
            row = {"typo_text": "Café.", "changed_word": "Cafés", "offset": [0, 4]}
        else:
            row = {"id": "1", "cat": "clean", "input": "Café.", "golden": "Café."}
        inputs.write_text(json.dumps(row) + "\n")
        monkeypatch.setattr(
            sys,
            "argv",
            [scorer.__file__, "http://fixture.invalid", str(inputs), *flags],
        )
        if scorer is typo_eval:
            typo_eval.main()
        else:
            with pytest.raises(SystemExit) as exit_info:
                runpy.run_path(scorer.__file__, run_name="__main__")
            assert exit_info.value.code == 0

    if mode == "on":
        expected = expected[:-1] + b', "advisory": true}'
    assert fake_bridge == [expected]


def test_conll_request_text_matches_spelling_detection_gold_source(
    tmp_path, monkeypatch, fake_bridge
):
    _prepare_scorer(conll14_eval, tmp_path, monkeypatch, "Café has n't openned .")
    conll14_eval.GOLD.write_text(
        "S Café has n't openned .\nA 3 4|||Mec|||opened|||REQUIRED|||-NONE-|||0\n\n",
        encoding="utf-8",
    )
    sys.argv.append("--spelling-detection")
    gold_pairs = []

    def capture_gold_pairs(pairs, suggestions_by_sentence):
        gold_pairs.extend(pairs)
        return {"underlined": 0, "total": 1}

    monkeypatch.setattr(conll14_eval, "report_spelling_detection", capture_gold_pairs)
    assert conll14_eval.main() == 0
    [request] = fake_bridge
    assert json.loads(request)["text"] == "Café hasn't openned."
    assert "advisory" not in json.loads(request)
    assert gold_pairs == [(json.loads(request)["text"], "Café hasn't opened.")]


@pytest.mark.parametrize("scorer", [conll14_eval, bea19_eval, jfleg_eval])
@pytest.mark.parametrize("gate_mode", [False, True])
def test_scorer_rejects_partial_measurement_only_in_gate(
    scorer, gate_mode, tmp_path, monkeypatch, capsys, fake_bridge
):
    monkeypatch.setenv("GF_GATE", str(int(gate_mode)))
    _prepare_scorer(scorer, tmp_path, monkeypatch, "Broken request for this sentence.")
    assert scorer.main() == int(gate_mode)
    assert len(fake_bridge) == 2
    captured = capsys.readouterr()
    assert "Request errors: 1" in captured.out + captured.err


@pytest.mark.parametrize(
    "scorer,stage,zero_metrics",
    [
        pytest.param(
            conll14_eval, "conll14", "Precision: 0\nRecall: 0\nF_0.5: 0\n", id="conll14"
        ),
        pytest.param(
            bea19_eval, "bea19", "TP FP FN Prec Rec F0.5\n0 0 1 0 0 0\n", id="bea19"
        ),
    ],
)
@pytest.mark.parametrize("failure", ["nonzero-exit", "empty-output", "none"])
def test_comparator_measurement_controls_step_gate(
    scorer, stage, zero_metrics, failure, tmp_path, monkeypatch, capsys, fake_bridge
):
    monkeypatch.setenv("GF_GATE", "1")
    case_log = tmp_path / "cases"
    monkeypatch.setenv("GF_EVAL_CASE_LOG", str(case_log))
    _prepare_scorer(scorer, tmp_path, monkeypatch, "This is also a good sentence.")
    comparator = tmp_path / "compare"
    metrics = "" if failure == "empty-output" else zero_metrics
    status = 7 if failure == "nonzero-exit" else 0
    comparator.write_text(f"#!/bin/sh\nprintf '%s' '{metrics}'\nexit {status}\n")

    code = scorer.main()
    captured = capsys.readouterr()
    output = tmp_path / "scorer.log"
    output.write_text(captured.out + captured.err)
    steps = {
        stage: {
            "status": f"fail(rc={code})" if code else "ok",
            "log": str(output),
            "attempted": len(case_log.read_bytes()),
        }
    }
    step = build_summary(steps, {stage: 2})["steps"][stage]
    assert len(fake_bridge) == 2
    assert step["gate"] == ("pass" if failure == "none" else "error")
    assert code == int(failure != "none")
    if failure == "none":
        assert step["metrics"] == {"p": 0, "r": 0, "f05": 0}
    else:
        assert "metrics" not in step
        assert "F0.5 =" not in captured.out
        assert not (tmp_path / "scores.json").exists()


@pytest.mark.parametrize(
    "scorer,headline",
    [
        (
            conll14_eval,
            "GrammarForge  CoNLL-2014-test  F0.5 = 100.00  (P=100.00 R=100.00)  over 2 sents",
        ),
        (
            bea19_eval,
            "GrammarForge  BEA-2019-dev  F0.5 = 100.00  (P=100.00 R=100.00)  over 2 sents"
            "  [LEGACY-GOLD (errant 2.0.0 vs 3.0.2, non-comparable)]",
        ),
        (
            jfleg_eval,
            "JFLEG dev  —  corpus GLEU = 1.0000  (+/- 0.0000)  95% CI [1.0000, 1.0000]  over 2 sentences",
        ),
    ],
)
def test_clean_scorer_report_metrics_bytes(
    scorer, headline, tmp_path, monkeypatch, capsys, fake_bridge
):
    monkeypatch.delenv("GF_GATE", raising=False)
    _prepare_scorer(scorer, tmp_path, monkeypatch, "This is also a good sentence.")
    assert scorer.main() == 0
    captured = capsys.readouterr()
    line = next(
        line
        for line in captured.out.splitlines()
        if line.startswith(headline.split("=")[0])
    )
    assert line.encode() == headline.encode()
    assert "Request errors:" not in captured.out + captured.err
    assert len(fake_bridge) == 2


def _write_bea_hash_seed_fixture(directory):
    with pytest.MonkeyPatch.context() as monkeypatch:
        _prepare_scorer(bea19_eval, directory, monkeypatch, "We hav appls now.")
        bea19_eval.GOLD.write_text(
            "S We hav appls now .\n"
            "A 1 2|||R:VERB|||have|||REQUIRED|||-NONE-|||0\n"
            "A 2 3|||R:SPELL|||apples|||REQUIRED|||-NONE-|||0\n\n"
        )

        class Annotator:
            def parse(self, text):
                return text

            def annotate(self, source, target):
                assert source == "We hav appls now."
                if target == source:
                    return []
                assert target == "We have apples now."
                return [
                    SimpleNamespace(o_start=1, o_end=2, c_str="have", type="R:VERB"),
                    SimpleNamespace(o_start=2, o_end=3, c_str="apples", type="R:SPELL"),
                ]

        monkeypatch.setitem(
            sys.modules, "errant", SimpleNamespace(load=lambda _: Annotator())
        )
        monkeypatch.setattr(
            urllib.request, "urlopen", lambda request, timeout: io.BytesIO(b"{}")
        )
        monkeypatch.setattr(bea19_eval.time, "perf_counter", iter([0, 0.005]).__next__)
        assert bea19_eval.main() == 0


def test_bea_report_bytes_do_not_depend_on_python_hash_seed(tmp_path):
    reports = []
    for seed in ("0", "2"):
        directory = tmp_path / seed
        directory.mkdir()
        subprocess.run(
            [
                sys.executable,
                "-c",
                "import sys; from pathlib import Path; from test_scorer_gates import "
                "_write_bea_hash_seed_fixture; _write_bea_hash_seed_fixture(Path(sys.argv[1]))",
                str(directory),
            ],
            cwd=Path(__file__).parent,
            env={**os.environ, "PYTHONHASHSEED": seed},
            check=True,
        )
        reports.append((directory / "scores.json").read_bytes())
    parsed = [json.loads(report) for report in reports]
    assert parsed[0] == parsed[1]
    assert set(parsed[0]["by_error_type"]) == {"R:VERB", "R:SPELL"}
    assert reports[0] == reports[1]


def test_clean_gate_rejects_empty_corpus(tmp_path, monkeypatch, fake_bridge):
    corpus = tmp_path / "clean.jsonl"
    corpus.write_text("\n")
    monkeypatch.setattr(
        sys,
        "argv",
        [
            clean_eval.__file__,
            "http://fixture.invalid",
            str(corpus),
            "--max-fp-rate",
            "13.6",
            "--out",
            str(tmp_path / "clean.json"),
        ],
    )
    assert clean_eval.main() == 1
    assert fake_bridge == []


def test_clean_fp_report_bytes_with_no_request_errors(
    tmp_path, monkeypatch, capsys, fake_bridge
):
    corpus = tmp_path / "clean.jsonl"
    corpus.write_text('{"id":"c1", "register":"golden", "text":"Fine."}\n')
    monkeypatch.delenv("GF_GATE", raising=False)
    monkeypatch.setattr(clean_eval.time, "perf_counter", iter([0.0, 0.005]).__next__)
    monkeypatch.setattr(
        sys,
        "argv",
        [
            clean_eval.__file__,
            "http://fixture.invalid",
            str(corpus),
            "--out",
            str(tmp_path / "clean.json"),
        ],
    )
    assert clean_eval.main() == 0
    expected = (
        "Clean-text FP eval — 0/1 flagged (0.0%)\n"
        "  golden     0/1\n"
        "  by model:    {}\n"
        "  by category: {}\n"
        "Latency (n=1): mean=5.0ms p50=5.0ms p95=5.0ms p99=5.0ms min=5.0ms max=5.0ms\n"
    )
    assert capsys.readouterr().out.encode() == expected.encode()
    assert fake_bridge == [b'{"text": "Fine.", "source": "languagetool"}']


def test_advisory_underline_flags_clean_casual_text(tmp_path, monkeypatch, capsys):
    corpus = tmp_path / "clean.jsonl"
    corpus.write_text('{"id":"c1", "register":"casual", "text":"Fine."}\n')
    monkeypatch.setattr(
        sys,
        "argv",
        [
            clean_eval.__file__,
            "http://fixture.invalid",
            str(corpus),
            "--advisory",
            "--out",
            str(tmp_path / "clean.json"),
        ],
    )

    def urlopen(request, timeout):
        assert request.full_url == "http://fixture.invalid/correct"
        assert (
            request.data
            == b'{"text": "Fine.", "source": "languagetool", "advisory": true}'
        )
        return io.BytesIO(
            b'{"suggestions": [{"span": {"start": 0, "end": 4}, "applyable": false}]}'
        )

    monkeypatch.setattr(urllib.request, "urlopen", urlopen)
    assert clean_eval.main() == 0
    assert "1/1 flagged" in capsys.readouterr().out
    report = json.loads((tmp_path / "clean.json").read_bytes())
    assert report["runs"][0]["summary"]["by_register"] == {
        "casual": {"total": 1, "fp": 1}
    }


def test_typo_advisory_sets_target_flag_without_restoring_word(
    tmp_path, monkeypatch, capsys
):
    inputs = tmp_path / "typos.jsonl"
    inputs.write_text(
        '{"typo_text":"chese", "changed_word":"cheese", "offset":[0,5]}\n'
    )
    monkeypatch.setattr(
        sys,
        "argv",
        [typo_eval.__file__, "http://fixture.invalid", str(inputs), "--advisory"],
    )

    def urlopen(request, timeout):
        assert (
            request.data
            == b'{"text": "chese", "source": "languagetool", "advisory": true}'
        )
        response = {
            "suggestions": [
                {
                    "span": {"start": 0, "end": 5},
                    "replacement": "cheese",
                    "model": "harper",
                    "applyable": False,
                }
            ]
        }
        return io.BytesIO(json.dumps(response).encode())

    monkeypatch.setattr(urllib.request, "urlopen", urlopen)
    typo_eval.main()
    expected = "fixed=0 target_flag=1 any_flag=1 harper=0 gector=0"
    assert capsys.readouterr().out == f"all {expected}\nstrict {expected}\n"


@pytest.mark.parametrize("scorer", [conll14_eval, bea19_eval])
@pytest.mark.parametrize("flag", ["--advisory", "--spelling-detection"])
def test_spelling_detection_counts_underline_without_fixing_it(
    scorer, flag, tmp_path, monkeypatch, capsys
):
    _prepare_scorer(scorer, tmp_path, monkeypatch, "Érrror.")
    sys.argv.append(flag)
    scorer.GOLD.write_text(
        "S Fine .\n\nS Érrror .\nA 0 1|||Mec|||Error|||REQUIRED|||-NONE-|||0\n\n"
    )
    calls = []

    class Annotator:
        def parse(self, text):
            return [SimpleNamespace(idx=0, text=text[:-1])]

        def annotate(self, source, target):
            if source[0].text == "Érrror" and target[0].text == "Error":
                return [
                    SimpleNamespace(o_start=0, o_end=1, c_str="Error", type="R:SPELL")
                ]
            return []

    monkeypatch.setitem(
        sys.modules, "errant", SimpleNamespace(load=lambda _: Annotator())
    )

    def urlopen(request, timeout):
        assert request.full_url == "http://fixture.invalid/correct"
        calls.append(json.loads(request.data))
        return io.BytesIO(
            b'{"suggestions": [{"span": {"start": 6, "end": 7}, "applyable": false, "replacement": "!"}]}'
            if calls[-1]["text"] == "Érrror."
            else b'{"suggestions": []}'
        )

    monkeypatch.setattr(urllib.request, "urlopen", urlopen)
    assert scorer.main() == 0
    assert "spelling spans underlined 1/1" in capsys.readouterr().out
    extra = {"advisory": True} if flag == "--advisory" else {}
    assert calls == [
        {"text": text, "source": scorer.__name__.split("_")[0], **extra}
        for text in ["Fine.", "Érrror."]
    ]
    hyp = "benchmarks/conll14/system.txt" if scorer is conll14_eval else "hyp.txt"
    assert (tmp_path / hyp).read_text() == "Fine.\nÉrrror.\n"


@pytest.mark.parametrize(
    "rows",
    [
        [],
        [{"score": 100, "pass": True}],
        [{"suggestions": []}],
        [{"suggestions": [{"correct": True}]}],
    ],
)
def test_calibration_gate_rejects_unmeasurable_input(
    rows, tmp_path, monkeypatch, capsys
):
    monkeypatch.setenv("GF_GATE", "1")
    start = tmp_path / "start"
    start.touch()
    results = tmp_path / "results.json"
    results.write_text(json.dumps(rows))
    output = tmp_path / "calibration.json"
    monkeypatch.setattr(calibration_eval, "DEFAULT_OUT", output)
    assert calibration_eval.main([str(results), "--fresh-after", str(start)]) == 1
    assert not output.exists()
    assert "ECE =" not in capsys.readouterr().out


def test_calibration_gate_accepts_measured_zero_ece_but_not_stale_data(
    tmp_path, monkeypatch, capsys
):
    monkeypatch.setenv("GF_GATE", "1")
    start = tmp_path / "start"
    start.touch()
    results = tmp_path / "results.json"
    results.write_text(
        '[{"suggestions":[{"confidence":1,"correct":true,"model":"fixture"}]}]'
    )
    output = tmp_path / "calibration.json"
    monkeypatch.setattr(calibration_eval, "DEFAULT_OUT", output)
    args = [str(results), "--fresh-after", str(start)]
    assert calibration_eval.main(args) == 0
    assert json.loads(output.read_text())["ece"] == 0
    assert "ECE = 0.0000" in capsys.readouterr().out
    os.utime(results, ns=(1, 1))
    assert calibration_eval.main(args) == 1
    assert "ECE =" not in capsys.readouterr().out
