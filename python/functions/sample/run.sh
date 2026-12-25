#!/bin/bash
set -euf -o pipefail

cd "$(dirname "$0")"
template=
archive=${OTEL_LAMBDA_LAYER-otel-layer}
stack=${OTEL_LAMBDA_STACK-otel-stack}
region_args=()
build=false
deploy=false

while getopts "hbdlr:t:s:n:" opt; do
    case "$opt" in
        h) echo "Usage: $0 [-b] [-d] [-r region] [-s stack] [-t template] [-n zip-name]"; exit 0 ;;
        b) build=true ;;
        d) deploy=true ;;
        l) echo "The sample uses a published layer. See Layers in the SAM template." >&2; exit 1 ;;
        r) region_args=(--region "$OPTARG") ;;
        s) stack=$OPTARG ;;
        t) template=$OPTARG ;;
        n) archive=$OPTARG ;;
        *) exit 1 ;;
    esac
done

if [[ $build == false && $deploy == false ]]; then
    build=true
    deploy=true
fi
if [[ $build == true ]]; then
    bash ../../../utils/sam/run.sh -b -t "${template:-.aws-sam/template.yml}" -n "$archive"
    template=.aws-sam/build/template.yaml
fi
if [[ $deploy == true ]]; then
    sam deploy --stack-name "$stack" "${region_args[@]}" --capabilities CAPABILITY_NAMED_IAM \
        --resolve-s3 --template-file "${template:-.aws-sam/build/template.yaml}"
fi
if [[ $build == true && $deploy == true ]]; then
    rm -f -- "$archive.zip"
    rm -rf .aws-sam/build .aws-sam/build.toml
fi
