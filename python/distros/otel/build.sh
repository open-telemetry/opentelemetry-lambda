#!/bin/sh
set -e

mkdir -p build
docker build --progress plain -t aws-otel-lambda-python-layer .
docker run --rm -v "$(pwd)/build:/out" aws-otel-lambda-python-layer
