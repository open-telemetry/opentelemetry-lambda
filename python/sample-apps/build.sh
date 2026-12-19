#!/bin/sh
set -e

mkdir -p build/python
uv pip install --compile-bytecode --python "$(command -v python3)" -r function/requirements.txt -t build/python
cp function/lambda_function.py build/python
cd build/python
zip -r ../function.zip ./*
