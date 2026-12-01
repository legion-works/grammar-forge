#!/usr/bin/env python3
import argparse
import json
from collections import Counter
from difflib import SequenceMatcher
from pathlib import Path

from lib_eval_run import apply_suggestions, request_correction, span_underlined


def located_word(text, corrected, start, end):
    matches = SequenceMatcher(
        None, text, corrected, autojunk=False
    ).get_matching_blocks()

    def map_unchanged(index):
        for old, new, length in matches:
            if old <= index < old + length:
                return new + index - old
        return None

    left = map_unchanged(start - 1) if start else -1
    right = map_unchanged(end) if end < len(text) else len(corrected)
    if left is None or right is None or left >= right:
        return None
    return corrected[left + 1 : right]


def score_typos(rows, bridge_url, *, advisory=False):
    counts, words_at_least_five_chars = Counter(), Counter()
    for row in rows:
        text, original = row["typo_text"], row["changed_word"]
        start, end = row["offset"]
        response = request_correction(
            bridge_url, text, "languagetool", advisory=advisory
        )
        suggestions = response.get("suggestions") or []
        byte_start, byte_end = (len(text[:index].encode()) for index in (start, end))
        target_flag = span_underlined(byte_start, byte_end, suggestions)
        sentence = {"any_flag": int(bool(suggestions)), "target_flag": int(target_flag)}
        corrected = apply_suggestions(text, suggestions)
        if located_word(text, corrected, start, end) == original:
            assert target_flag, "restored word had no intersecting suggestion"
            sentence["fixed"] = 1
            for model in ("harper", "gector"):
                model_edits = [s for s in suggestions if s["model"] == model]
                model_only = apply_suggestions(text, model_edits)
                sentence[model] = int(
                    located_word(text, model_only, start, end) == original
                )
        counts.update(sentence)
        if len(original) >= 5:
            words_at_least_five_chars.update(sentence)
    assert (
        0 <= counts["fixed"] <= counts["target_flag"] <= counts["any_flag"] <= len(rows)
    )
    return counts, words_at_least_five_chars


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("bridge_url")
    parser.add_argument("inputs", type=Path)
    parser.add_argument("--advisory", action="store_true")
    args = parser.parse_args()
    rows = [
        json.loads(line)
        for line in args.inputs.read_text(encoding="utf-8").splitlines()
    ]
    counts, words_at_least_five_chars = score_typos(
        rows, args.bridge_url.rstrip("/"), advisory=args.advisory
    )
    for label, values in (("all", counts), ("strict", words_at_least_five_chars)):
        print(
            label,
            *(
                f"{key}={values[key]}"
                for key in ("fixed", "target_flag", "any_flag", "harper", "gector")
            ),
        )


if __name__ == "__main__":
    main()
