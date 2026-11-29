#!/bin/sh
set -eu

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
    printf '%s\n' 'NVIDIA runtime is not registered. Install and configure the NVIDIA Container Toolkit for Docker.' >&2
fi

printf '%s\n' 'To run without a GPU, follow README.md#cpu-only. Docker is necessary for that setup.' >&2
exit 1
