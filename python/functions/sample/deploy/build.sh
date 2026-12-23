#!/bin/sh
set -e

script_dir=$(cd -- "$(dirname -- "$0")" && pwd)
cd "$script_dir"

mkdir -p build
build_dir=$(mktemp -d build/function.XXXXXX)
trap 'rm -rf "$build_dir"' EXIT

uv export --project ../handler --locked --no-dev --no-emit-project --format requirements-txt --quiet --output-file "$build_dir/requirements.txt"
uv pip install --compile-bytecode --require-hashes --python "$(command -v python3)" -r "$build_dir/requirements.txt" --target "$build_dir/python"
cp ../handler/lambda_function.py "$build_dir/python"
(cd "$build_dir/python" && zip -r ../function.zip ./*)
mv "$build_dir/function.zip" build/function.zip
