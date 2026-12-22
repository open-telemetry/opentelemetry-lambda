#!//bin/sh
set -e

GOARCH=${GOARCH-amd64}

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
handler_dir="$script_dir/../handler"
build_dir="$script_dir/build"

mkdir -p "$build_dir"
cd "$handler_dir"
GOARCH="$GOARCH" CGO_ENABLED=0 GOOS=linux go build -o "$build_dir/bootstrap" .
cd "$build_dir"
zip bootstrap.zip bootstrap
