#!/bin/sh
set -eu

cpu_help='To run without a GPU, follow README.md#cpu-only. Docker is necessary for that setup.'
if ! command -v docker >/dev/null 2>&1; then
    printf '%s\n' 'Docker is not installed or is not on PATH.' >&2
elif ! runtimes=$(docker info --format '{{range $name, $_ := .Runtimes}}{{println $name}}{{end}}' 2>/dev/null); then
    printf '%s\n' 'Cannot query Docker. Start Docker and check your access to the daemon.' >&2
elif grep -Fxq nvidia <<EOF
$runtimes
EOF
then
    printf '%s\n' 'NVIDIA runtime is registered. This check does not test GPU access.'
    exit 0
else
    match_status=$?
    if [ "$match_status" -eq 1 ]; then
        printf '%s\n' \
            'GPU support is inconclusive: Docker does not list the NVIDIA runtime, but CDI can provide GPU access.' \
            'To test GPU access, replace LOCAL_IMAGE with an image already on this Docker daemon that supports nvidia-smi:' \
            "  docker run --rm --pull=never --gpus 'driver=nvidia,count=1' LOCAL_IMAGE nvidia-smi -L" \
            "$cpu_help" >&2
        exit 0
    fi
    printf 'Cannot check Docker runtimes: matcher exited %s.\n' "$match_status" >&2
fi

printf '%s\n' "$cpu_help" >&2
exit 1
