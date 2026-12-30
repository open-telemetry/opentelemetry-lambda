#!/bin/sh
set -e

GOARCH=${GOARCH-amd64}

script_dir=$(cd -- "$(dirname -- "$0")" && pwd)
build_dir="$script_dir/build"

mkdir -p "$build_dir"
cd "$script_dir"
GOARCH="$GOARCH" CGO_ENABLED=0 GOOS=linux go build -o "$build_dir/bootstrap" ./handler
cp "$script_dir/collector.yaml" "$build_dir/collector.yaml"
cd "$build_dir"
zip bootstrap.zip bootstrap collector.yaml
