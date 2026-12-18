#!/bin/bash
set -euf -o pipefail

cp -r ../distros/otel .
cp ../distros/otel/run.sh layer.sh
./layer.sh "$@"
rm -rf .aws-sam
rm -rf otel
rm -r layer.sh
