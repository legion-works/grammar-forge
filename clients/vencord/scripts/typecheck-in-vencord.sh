#!/usr/bin/env bash
set -euo pipefail

if [[ -z ${GF_VENCORD_DIR:-} ]] ||
    ! checkout=$(git -C "$GF_VENCORD_DIR" rev-parse --show-toplevel 2>/dev/null) ||
    ! revision=$(git -C "$checkout" rev-parse --verify HEAD 2>/dev/null) ||
    [[ $(git -C "$checkout" cat-file -t "$revision:tsconfig.json" 2>/dev/null) != blob ]] ||
    ! git -C "$checkout" show "$revision:package.json" 2>/dev/null | node -e '
        const manifest = JSON.parse(require("node:fs").readFileSync(0, "utf8"))
        process.exitCode = manifest.name === "vencord" && manifest.scripts?.["test:ts"] ? 0 : 1
    ' 2>/dev/null; then
    printf '%s\n' 'Set GF_VENCORD_DIR to a Vencord Git checkout with a committed tsconfig.json and test:ts script.' >&2
    exit 2
fi

plugin_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)
if ! scratch_parent=$(CDPATH='' cd -- "${TMPDIR:-/tmp}/." 2>/dev/null && pwd -P); then
    printf '%s\n' 'Set TMPDIR to an existing directory.' >&2
    exit 2
fi
if [[ "$scratch_parent/" == "${checkout%/}/"* ]]; then
    printf '%s\n' 'Set TMPDIR to a directory outside the Vencord checkout.' >&2
    exit 2
fi
scratch=$(mktemp -d "$scratch_parent/grammarforge-vencord.XXXXXXXX")
trap 'rm -rf -- "$scratch"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

printf 'Vencord HEAD: %s\n' "$revision"
git clone --quiet --no-checkout --no-hardlinks -- "$checkout" "$scratch/vencord"
cd -- "$scratch/vencord"
git checkout --quiet --detach "$revision"
pnpm install --frozen-lockfile --ignore-scripts --store-dir "$scratch/store"

staged=src/userplugins/grammarForge
mkdir -p -- src/userplugins
mkdir -- "$staged"
cp -R -- "$plugin_dir/src/." "$staged/"
cp -R -- "$plugin_dir/../browser/src" "$staged/browser"

node --input-type=module - "$staged" <<'JS'
import { writeFileSync } from 'node:fs'
import ts from 'typescript'

const staged = process.argv[2]
const { config, error } = ts.readConfigFile('tsconfig.json', ts.sys.readFile)
if (error) throw new Error(ts.flattenDiagnosticMessageText(error.messageText, '\n'))

const compilerOptions = config.compilerOptions ?? {}
const exclude = config.exclude ?? [
    'node_modules', 'bower_components', 'jspm_packages', compilerOptions.outDir,
].filter(Boolean)

writeFileSync('tsconfig.grammarforge.json', JSON.stringify({
    extends: './tsconfig.json',
    compilerOptions: { paths: { ...compilerOptions.paths, '@/*': [`./${staged}/browser/*`] } },
    files: [...(config.files ?? []), `${staged}/index.ts`],
    exclude: [...exclude, `${staged}/**/*.test.ts`, `${staged}/browser`],
}))
JS

pnpm run test:ts -p tsconfig.grammarforge.json
