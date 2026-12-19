#!/usr/bin/env bash
# Checks that typecheck-in-vencord.sh uses the installed Vencord dependencies
# and does not install or download packages. A stub pnpm records each call and
# stops with an error on a call that can install or download packages.
set -euo pipefail

script=$(CDPATH='' cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)/typecheck-in-vencord.sh
work_dir=$(mktemp -d "${TMPDIR:-/tmp}/gf-vencord-offline-test.XXXXXXXX")
listener=
# With set -e, the trap stops if kill gives an error. The listener can stop
# before the trap, thus "|| true" is necessary to always remove work_dir.
trap '[[ -z $listener ]] || kill "$listener" 2>/dev/null || true; rm -rf -- "$work_dir"' EXIT
trap 'exit 1' HUP INT TERM
mkdir -- "$work_dir/bin" "$work_dir/tmp"

# A local TCP listener. The stub test:ts tries to connect to it, and the
# runner must stop that connection.
node -e '
    const server = require("node:net").createServer(socket => socket.end())
    server.listen(0, "127.0.0.1", () =>
        require("node:fs").writeFileSync(process.argv[1], String(server.address().port)))
' "$work_dir/port.tmp" &
listener=$!
for _ in $(seq 50); do
    [[ -s $work_dir/port.tmp ]] && break
    sleep 0.1
done
if ! GF_TEST_PORT=$(cat "$work_dir/port.tmp" 2>/dev/null) || ! (: <>"/dev/tcp/127.0.0.1/$GF_TEST_PORT") 2>/dev/null; then
    printf '%s\n' 'FAIL: cannot connect to the local test listener' >&2
    exit 1
fi
export GF_TEST_PORT

cat >"$work_dir/bin/pnpm" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >>"$GF_TEST_PNPM_LOG"
for argument do
    case "$argument" in
        install | i | add | dlx | fetch | update | up) exit 97 ;;
    esac
done
case " $* " in
    *' --config.verify-deps-before-run=false '*'run test:ts -p tsconfig.grammarforge.json '*) ;;
    *) exit 98 ;;
esac
[[ -L node_modules && -f tsconfig.grammarforge.json ]] || exit 99
# The test:ts script of Vencord can write into node_modules. The runner must
# stop such a write before it gets to the Vencord checkout.
if (printf x >node_modules/.write-probe) 2>/dev/null ||
    (printf x >>node_modules/typescript/index.js) 2>/dev/null; then
    printf '%s\n' 'stub test:ts wrote into node_modules' >&2
    exit 96
fi
if (: <>"/dev/tcp/127.0.0.1/$GF_TEST_PORT") 2>/dev/null; then
    printf '%s\n' 'stub test:ts connected to the network' >&2
    exit 95
fi
printf '%s\n' 'stub test:ts passed'
EOF
chmod +x "$work_dir/bin/pnpm"

env_document=$'---\nlockfileVersion: \'9.0\'\n\nimporters:\n\n  .:\n    configDependencies: {}\n    packageManagerDependencies:\n      pnpm:\n        specifier: 12.15.0\n        version: 12.15.0\n\n'
main_document=$'lockfileVersion: \'9.0\'\n\nsettings:\n  autoInstallPeers: true\n\nimporters:\n\n  .: {}\n'
other_document=$'lockfileVersion: \'9.0\'\n\nsettings:\n  autoInstallPeers: false\n\nimporters:\n\n  .: {}\n'

# make_checkout NAME COMMITTED_LOCK INSTALLED_LOCK
# An INSTALLED_LOCK of "none" makes a checkout without node_modules.
# A COMMITTED_LOCK of "none" makes a checkout without a committed lockfile.
make_checkout() {
    local path=$work_dir/$1
    mkdir -- "$path"
    printf '%s\n' '{"name":"vencord","scripts":{"test:ts":"tsc --noEmit"}}' >"$path/package.json"
    printf '%s\n' '{}' >"$path/tsconfig.json"
    printf '%s\n' 'node_modules/' >"$path/.gitignore"
    if [[ $2 != none ]]; then
        printf '%s' "$2" >"$path/pnpm-lock.yaml"
    fi
    if [[ $3 != none ]]; then
        mkdir -p -- "$path/node_modules/.pnpm" "$path/node_modules/typescript"
        printf '%s' "$3" >"$path/node_modules/.pnpm/lock.yaml"
        printf '%s\n' '{"name":"typescript","main":"index.js"}' >"$path/node_modules/typescript/package.json"
        cat >"$path/node_modules/typescript/index.js" <<'EOF'
const { readFileSync } = require('node:fs')
const sys = { readFile: path => readFileSync(path, 'utf8') }
module.exports = {
    sys,
    readConfigFile: (path, readFile) => ({ config: JSON.parse(readFile(path)) }),
    flattenDiagnosticMessageText: message => String(message),
}
EOF
    fi
    git -C "$path" init --quiet
    git -C "$path" add .
    git -C "$path" -c user.name=Fixture -c user.email=fixture \
        -c core.hooksPath=/dev/null -c commit.gpgsign=false commit --quiet -m Fixture
    printf '%s\n' "$path"
}

# Prints one hash of the names, types, sizes, modes, times and contents of
# all files in a directory tree.
tree_hash() {
    (
        cd -- "$1"
        find . -print0 | LC_ALL=C sort -z | xargs -0 stat -c '%n %F %s %a %Y'
        find . -type f -print0 | LC_ALL=C sort -z | xargs -0 sha256sum
    ) | sha256sum
}

check_runner() {
    local name=$1 expected_status=$2 checkout status=0 output before
    shift 2
    checkout=$(make_checkout "$name" "$1" "$2")
    shift 2
    before=$(tree_hash "$checkout")
    : >"$work_dir/pnpm.log"
    output=$(GF_VENCORD_DIR=$checkout TMPDIR=$work_dir/tmp GF_TEST_PNPM_LOG=$work_dir/pnpm.log \
        PATH="$work_dir/bin:$PATH" bash "$script" 2>&1) || status=$?
    if [[ $status != "$expected_status" ]]; then
        printf 'FAIL (%s): expected exit %s, got %s: %s\npnpm calls:\n%s\n' \
            "$name" "$expected_status" "$status" "$output" "$(cat "$work_dir/pnpm.log")" >&2
        exit 1
    fi
    for expected do
        if [[ $output != *"$expected"* ]]; then
            printf 'FAIL (%s): expected "%s" in: %s\n' "$name" "$expected" "$output" >&2
            exit 1
        fi
    done
    if [[ $expected_status != 0 && -s $work_dir/pnpm.log ]]; then
        printf 'FAIL (%s): pnpm ran after a refusal: %s\n' "$name" "$(cat "$work_dir/pnpm.log")" >&2
        exit 1
    fi
    if [[ $(tree_hash "$checkout") != "$before" ]]; then
        printf 'FAIL (%s): the Vencord checkout changed\n' "$name" >&2
        exit 1
    fi
    if [[ -n $(find "$work_dir/tmp" -mindepth 1 -print -quit) ]]; then
        printf 'FAIL (%s): the scratch clone was not removed\n' "$name" >&2
        exit 1
    fi
    printf 'PASS: %s\n' "$name"
}

not_installed='Vencord dependencies are not installed for'
no_download='this check does not download packages'
bad_shape='has an unexpected pnpm-lock.yaml shape'

check_runner single-document-match 0 "$main_document" "$main_document" 'stub test:ts passed'
check_runner env-and-main-document-match 0 "$env_document---"$'\n'"$main_document" "$main_document" \
    'stub test:ts passed'
check_runner single-document-mismatch 2 "$main_document" "$other_document" "$not_installed" "$no_download"
check_runner env-and-main-document-mismatch 2 "$env_document---"$'\n'"$main_document" "$other_document" \
    "$not_installed" "$no_download"
check_runner whole-file-is-not-the-installed-lock 2 "$env_document---"$'\n'"$main_document" \
    "$env_document---"$'\n'"$main_document" "$not_installed"
check_runner missing-node-modules 2 "$main_document" none "$not_installed" "$no_download"
check_runner missing-committed-lock 2 none "$main_document" "$not_installed" "$no_download"
check_runner three-documents 2 "$env_document---"$'\n'"$main_document---"$'\n'"$main_document" \
    "$main_document" "$bad_shape"
check_runner unknown-first-document 2 "---"$'\n'"$other_document---"$'\n'"$main_document" "$main_document" \
    "$bad_shape"
check_runner empty-main-document 2 "$env_document---"$'\n' "" "$bad_shape"
check_runner separator-in-single-document 2 "$main_document---"$'\n'"$main_document" "$main_document" \
    "$bad_shape"
