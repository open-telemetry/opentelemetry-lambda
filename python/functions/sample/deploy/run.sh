#!/bin/bash
set -euf -o pipefail

cp ../../../utils/sam/run.sh layer.sh
./layer.sh "$@"
rm -rf .aws-sam
rm -r layer.sh
