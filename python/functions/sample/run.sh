#!/bin/bash
set -euf -o pipefail

cp ../../../utils/sam/run.sh layer.sh
./layer.sh -t .aws-sam/template.yml "$@"
rm -rf .aws-sam/build .aws-sam/build.toml
rm -r layer.sh
