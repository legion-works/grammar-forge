#!/usr/bin/env bash
# Build bridge/internal/correction/afrikaans_lexicon.txt from the Afrikaans
# spelling dictionary of LibreOffice and the English words of Harper.
#
# This is a MAINTAINER-ONLY dev tool. The build and the runtime do not use it.
# The generated file is committed and embedded with //go:embed in
# afrikaans_lexicon.go, thus no network is necessary there.
#
# The script needs curl, python3, unmunch (package hunspell or hunspell-tools)
# and libharper_c.so of the pinned Harper. Its path is the first argument.
# The same input gives the same file. After a Harper update, change HARPER_REV
# and HARPER_WORDS_SHA256, then run the script again.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BRIDGE_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
OUT_PATH="${BRIDGE_ROOT}/internal/correction/afrikaans_lexicon.txt"
HARPER_LIB="${1:-${BRIDGE_ROOT}/native/libharper_c.so}"

LIBREOFFICE_REV="892f0f402cf8347aa3273f774365c094c310cf1b"
LIBREOFFICE_URL="https://raw.githubusercontent.com/LibreOffice/dictionaries/${LIBREOFFICE_REV}/af_ZA"
DIC_SHA256="8d806f90146059ea18b49c2352d188bd27dcc571a06815794facaa176aa5a5de"
AFF_SHA256="fdfcdd04d700fc4ac94be63930167fa942ee5ffb471b52a6f4e0c68362dd63d2"

# Keep this revision equal to harper-core in native/harper-c/Cargo.toml.
HARPER_REV="73b3e753ac7ed448882c76867b977919943399f4"
# Checksum of the sorted words that the library gives.
HARPER_WORDS_SHA256="a7799f09b9b178b3d1c02a167993d2d36d9fa71e3ddac377f16f543167041087"

WORK="${AFRIKAANS_CACHE:-/tmp/afrikaans-lexicon-build}"

log() { printf '==> %s\n' "$*" >&2; }
fail() { printf 'ERROR: %s\n' "$*" >&2; exit 1; }

checksum_ok() { printf '%s  %s\n' "$2" "$1" | sha256sum --check --status 2>/dev/null; }

fetch() { # url file sha256
    if [ -f "$2" ] && checksum_ok "$2" "$3"; then
        log "reusing $2"
        return
    fi
    log "downloading $1"
    curl -fL --retry 3 --max-time 120 -o "$2" "$1" || fail "download failed: $1"
    if ! checksum_ok "$2" "$3"; then
        rm -f "$2"
        fail "sha256 mismatch: $1"
    fi
}

for tool in curl python3 unmunch; do
    command -v "${tool}" >/dev/null || fail "${tool} is not installed"
done
[ -f "${HARPER_LIB}" ] || fail "Harper library not found: ${HARPER_LIB}"
grep -q "rev = \"${HARPER_REV}\"" "${BRIDGE_ROOT}/native/harper-c/Cargo.toml" \
    || fail "HARPER_REV is not the revision in native/harper-c/Cargo.toml"

mkdir -p "${WORK}"
fetch "${LIBREOFFICE_URL}/af_ZA.dic" "${WORK}/af_ZA.dic" "${DIC_SHA256}"
fetch "${LIBREOFFICE_URL}/af_ZA.aff" "${WORK}/af_ZA.aff" "${AFF_SHA256}"

log "expanding the affixes"
unmunch "${WORK}/af_ZA.dic" "${WORK}/af_ZA.aff" 2>/dev/null >"${WORK}/afrikaans.txt"

log "writing ${OUT_PATH}"
python3 - "${WORK}/afrikaans.txt" "${HARPER_LIB}" "${HARPER_WORDS_SHA256}" \
    "${LIBREOFFICE_REV}" "${OUT_PATH}" <<'PY'
"""Mark each Afrikaans word that is also English or near to an English word."""
import ctypes
import hashlib
import sys
from pathlib import Path

ALSO_ENGLISH = "="
NEAR_ENGLISH = "~"
MIN_FAR_LETTERS = 5
LETTERS = "abcdefghijklmnopqrstuvwxyz"


def harper_words(library: str) -> list[str]:
    harper = ctypes.CDLL(library)
    harper.harper_create_merged_dict.restype = ctypes.c_void_p
    harper.harper_create_merged_dict.argtypes = [ctypes.c_char_p]
    harper.harper_get_dictionary_words.restype = ctypes.c_char_p
    harper.harper_get_dictionary_words.argtypes = [ctypes.c_void_p]
    raw = harper.harper_get_dictionary_words(harper.harper_create_merged_dict(None))
    return sorted(set(raw.decode("utf-8").split("\n")) - {""})


def typing_targets(names: list[str]) -> set[str]:
    """English words that a typing error can change into an Afrikaans word.

    A name is not a target, because too many Afrikaans words are near to a name.
    People also write contractions without the apostrophe ("doesnt"). Possessive forms are not targets.
    """
    words = [name for name in names if name == name.lower() and "-" not in name]
    plain = {word for word in words if "'" not in word}
    contractions = {word.replace("'", "") for word in words if "'" in word and not word.endswith("'s")}
    return plain | contractions


def one_edit(word: str) -> set[str]:
    splits = [(word[:i], word[i:]) for i in range(len(word) + 1)]
    return (
        {a + b[1:] for a, b in splits if b}
        | {a + b[1] + b[0] + b[2:] for a, b in splits if len(b) > 1}
        | {a + c + b[1:] for a, b in splits if b for c in LETTERS}
        | {a + c + b for a, b in splits for c in LETTERS}
    )


def is_plain(word: str) -> bool:
    """The bridge removes marks around a word, thus it never looks for a word that has them."""
    return word[0].isalpha() and word[-1].isalpha() and all(c.isalpha() or c in "'-" for c in word)


def main() -> int:
    source, library, words_sha256, revision, out = sys.argv[1:]
    names = harper_words(library)
    digest = hashlib.sha256("\n".join(names).encode("utf-8")).hexdigest()
    if digest != words_sha256:
        print(f"ERROR: the Harper library has different words: sha256 {digest}", file=sys.stderr)
        return 1
    english = {word.lower() for word in names}
    targets = typing_targets(names)
    afrikaans = {w.lower() for w in Path(source).read_text(encoding="utf-8").split("\n") if w}

    def is_compound(word: str) -> bool:
        parts = [part for part in word.split("-") if part]
        return (
            "-" in word
            and all(part in afrikaans or part in english for part in parts)
            and any(part in afrikaans and part not in english for part in parts)
        )

    # The bridge accepts a compound with a hyphen if it finds the parts. English compounds must thus
    # be in the list as full words.
    extra = {word for word in english if is_compound(word)}

    marks = {}
    for word in filter(is_plain, afrikaans | extra):
        if word in english:
            marks[word] = ALSO_ENGLISH
        elif len(word) < MIN_FAR_LETTERS or one_edit(word) & targets:
            marks[word] = NEAR_ENGLISH
        else:
            marks[word] = ""
    header = (
        "# Afrikaans words, made by bridge/scripts/build-afrikaans-lexicon.sh. Do not edit this file.\n"
        f"# Changed from af_ZA of LibreOffice/dictionaries, commit {revision}.\n"
        "# Licence: LGPL 2.1 or later. See THIRD_PARTY_NOTICES.md.\n"
        "# Sorted by the bytes of the word. = after a word: also English. ~ after a word: near to English.\n"
    )
    ordered = sorted(marks, key=lambda word: word.encode("utf-8"))
    Path(out).write_text(header + "".join(f"{w}{marks[w]}\n" for w in ordered), encoding="utf-8")
    count = {mark: sum(m == mark for m in marks.values()) for mark in (ALSO_ENGLISH, NEAR_ENGLISH, "")}
    print(f"wrote {len(marks)} words: {count}, {len(extra)} from compounds", file=sys.stderr)
    return 0


raise SystemExit(main())
PY

log "done"
