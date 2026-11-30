#!/bin/sh
set -eu

script=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)/preflight-gpu.sh
work_dir=$(mktemp -d "${TMPDIR:-/tmp}/gf-preflight-test.XXXXXXXX")
trap 'rm -f "$work_dir/docker" "$work_dir/grep"; rmdir "$work_dir"' 0
trap 'exit 1' HUP INT TERM
ln -s "$(command -v grep)" "$work_dir/grep"

cat >"$work_dir/docker" <<'EOF'
#!/bin/sh
[ "$#" = 3 ] && [ "$1" = info ] && [ "$2" = --format ] || exit 70
case "$GPU_TEST_DOCKER" in
    present) printf 'io.containerd.runc.v2\nnvidia\nrunc\n' ;;
    absent) printf 'io.containerd.runc.v2\nnvidia-legacy\nrunc\n' ;;
    empty) : ;;
    unavailable) exit 1 ;;
    *) exit 70 ;;
esac
EOF
chmod +x "$work_dir/docker"

check_preflight() {
    status=0
    output=$(GPU_TEST_DOCKER=$1 PATH="$work_dir" /bin/sh "$script" 2>&1) || status=$?
    if [ "$status" != "$2" ]; then
        printf 'FAIL (%s): expected exit %s, got %s: %s\n' "$1" "$2" "$status" "$output" >&2
        exit 1
    fi
    state=$1
    shift 2
    for expected do
        case "$output" in
            *"$expected"*) ;;
            *) printf 'FAIL (%s): expected "%s" in: %s\n' "$state" "$expected" "$output" >&2; exit 1 ;;
        esac
    done
    printf 'PASS: %s\n' "$state"
}

check_preflight present 0 'NVIDIA runtime is registered'
check_preflight absent 0 'GPU support is inconclusive' 'CDI' 'docker run --rm --pull=never --gpus' 'nvidia-smi -L' 'README.md#cpu-only'
check_preflight empty 0 'GPU support is inconclusive' 'CDI'
check_preflight unavailable 1 'Cannot query Docker' 'README.md#cpu-only'
rm "$work_dir/docker"
check_preflight missing 1 'Docker is not installed' 'README.md#cpu-only'
cat >"$work_dir/docker" <<'EOF'
#!/bin/sh
printf 'nvidia\n'
EOF
rm "$work_dir/grep"
cat >"$work_dir/grep" <<'EOF'
#!/bin/sh
exit 2
EOF
chmod +x "$work_dir/docker" "$work_dir/grep"
check_preflight matcher-error 1 'Cannot check Docker runtimes' 'README.md#cpu-only'
