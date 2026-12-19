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

# This check does not download packages. It uses the dependencies that are
# installed in the checkout, but only when they agree with the lockfile of
# HEAD. Thus the check does not use dependencies of a different revision.
not_installed="Vencord dependencies are not installed for $revision; this check does not download packages. Run pnpm install in the Vencord checkout, then try again."
if ! git -C "$checkout" show "$revision:pnpm-lock.yaml" >"$scratch/pnpm-lock.yaml" 2>/dev/null ||
    [[ ! -f $checkout/node_modules/.pnpm/lock.yaml ]]; then
    printf '%s\n' "$not_installed" >&2
    exit 2
fi
# The pnpm 12 tool can write two YAML documents to pnpm-lock.yaml. The first
# document is for the pnpm version (packageManagerDependencies). The second
# document is the lockfile of the dependencies. The file
# node_modules/.pnpm/lock.yaml contains only the second document. Thus the
# check compares that document and ignores the pnpm version document. The check refuses all other lockfile shapes, because
# it cannot know which part agrees with node_modules.
lock_status=0
node - "$scratch/pnpm-lock.yaml" "$checkout/node_modules/.pnpm/lock.yaml" <<'JS' || lock_status=$?
const { readFileSync } = require('node:fs')

// latin1 keeps one character for each byte, so the compare is byte for byte.
const committed = readFileSync(process.argv[2], 'latin1')
const installed = readFileSync(process.argv[3], 'latin1')
const documents = committed.split(/^---[ \t]*\r?$\n?/m)

let lockfile
if (documents.length === 1) {
    lockfile = committed
} else if (documents.length === 3 && documents[0] === '' &&
    /^lockfileVersion:/m.test(documents[1]) &&
    /^ +packageManagerDependencies:/m.test(documents[1]) &&
    /^lockfileVersion:/m.test(documents[2])) {
    lockfile = documents[2]
} else {
    process.exit(3)
}
process.exitCode = lockfile === installed ? 0 : 1
JS
if ((lock_status == 3)); then
    printf 'Vencord %s has an unexpected pnpm-lock.yaml shape. This check accepts one lockfile document, or a pnpm version document and one lockfile document.\n' "$revision" >&2
    exit 2
elif ((lock_status != 0)); then
    printf '%s\n' "$not_installed" >&2
    exit 2
fi

# The check runs the Vencord scripts with `unshare --user --mount --net`.
# The checkout is read-only there, so the scripts cannot change the installed
# dependencies through `node_modules`. The scripts also have no network, so
# they cannot download packages.
if ! command -v unshare >/dev/null 2>&1 ||
    ! unshare --user --map-root-user --mount --net -- true 2>/dev/null; then
    printf '%s\n' 'This check needs the unshare command and unprivileged user namespaces. It uses them to keep the Vencord checkout read-only and to stop network access.' >&2
    exit 2
fi
isolate() {
    # The inner shell expands its own arguments.
    # shellcheck disable=SC2016
    unshare --user --map-root-user --mount --net -- \
        sh -c 'mount --bind "$1" "$1" && mount -o remount,bind,ro "$1" "$1" || exit 2; shift; exec "$@"' \
        sh "$checkout" "$@"
}

printf 'Vencord HEAD: %s\n' "$revision"
git clone --quiet --no-checkout --no-hardlinks -- "$checkout" "$scratch/vencord"
cd -- "$scratch/vencord"
git checkout --quiet --detach "$revision"
ln -s -- "$checkout/node_modules" node_modules
while IFS= read -r -d '' manifest; do
    package_dir=$(dirname -- "$manifest")
    if [[ $package_dir != . && -d $checkout/$package_dir/node_modules && ! -e $package_dir/node_modules ]]; then
        ln -s -- "$checkout/$package_dir/node_modules" "$package_dir/node_modules"
    fi
done < <(git ls-files -z -- 'packages/*/package.json')

staged=src/userplugins/grammarForge
mkdir -p -- src/userplugins
mkdir -- "$staged"
cp -R -- "$plugin_dir/src/." "$staged/"
cp -R -- "$plugin_dir/../browser/src" "$staged/browser"

isolate node --input-type=module - "$staged" <<'JS'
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

# The lock compare above is the dependency check. The pnpm check cannot work
# here, because its install state records the paths of the checkout, not of
# this clone. If pnpm installs, it writes into the checkout through `node_modules`.
isolate pnpm --config.verify-deps-before-run=false run test:ts -p tsconfig.grammarforge.json
