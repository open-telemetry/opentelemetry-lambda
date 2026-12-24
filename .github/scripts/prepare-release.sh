#!/usr/bin/env bash
set -euo pipefail

tag=${GITHUB_HEAD_REF#release/}
if [[ ! $GITHUB_HEAD_REF =~ ^release/layer-(python|ruby|nodejs|javaagent|collector)/([0-9]+\.[0-9]+\.[0-9]+)$ ]]; then
  echo "::error::Expected a release branch such as release/layer-python/0.27.0"
  exit 1
fi
distro=${BASH_REMATCH[1]}
version=${BASH_REMATCH[2]}
repo="repos/$GITHUB_REPOSITORY"
# Drafts are only returned by the list endpoint, not the release-by-tag endpoint.
release=$(gh api --paginate "$repo/releases?per_page=100" |
  jq -cse --arg tag "$tag" '
    [.[][] | select(.tag_name == $tag)] |
    if length == 1 and .[0].draft then .[0]
    else error("Expected exactly one unpublished draft for " + $tag) end')

layers=()
language_layer() {
  yq -o=json '.dist' "$1/manifest.yaml" |
    jq -ce '{name, component: .version, runtimes, architecture: "", artifact: (.name + "-layer.zip")}'
}

case "$distro" in
  collector)
    directory=collector
    languages='["all"]'
    component=$(awk '$1 == "go.opentelemetry.io/collector/otelcol" {print $2; exit}' collector/go.mod)
    for arch in amd64 arm64; do
      layer=$(jq -cn --arg arch "$arch" --arg component "$component" '{
        name: "opentelemetry-collector", component: $component, runtimes: "",
        architecture: $arch, artifact: ("opentelemetry-collector-layer-" + $arch + ".zip")
      }')
      layers+=("$layer")
    done
    ;;
  javaagent)
    directory=java/distros/otel_agent
    languages='["javaagent","javawrapper"]'
    layers[0]=$(language_layer "$directory")
    layers[1]=$(language_layer java/layer-wrapper)
    ;;
  *)
    directory="$distro/distros/otel"
    languages="[\"$distro\"]"
    layers[0]=$(language_layer "$directory")
    ;;
esac

for layer in "${layers[@]}"; do
  artifact=$(jq -er '.artifact' <<< "$layer")
  asset=$(jq -ce --arg name "$artifact" '
    .assets[] | select(.name == $name and .state == "uploaded")
  ' <<< "$release") || { echo "::error::Missing $artifact on $tag"; exit 1; }
  id=$(jq -er '.id' <<< "$asset")
  digest=$(jq -er '.digest | capture("^sha256:(?<hash>[a-f0-9]{64})$").hash' <<< "$asset")
  gh api -H 'Accept: application/octet-stream' "$repo/releases/assets/$id" > "$artifact"
  echo "$digest  $artifact" | sha256sum -c -
done

{
  echo "tag=$tag"
  echo "version=$version"
  echo "release-id=$(jq -r '.id' <<< "$release")"
  echo "assets=$(jq -c '[.assets[] | {id, name, digest}] | sort_by(.id)' <<< "$release")"
  echo "directory=$directory"
  echo "languages=$languages"
  echo "layers=$(printf '%s\n' "${layers[@]}" | jq -cs '.')"
} >> "$GITHUB_OUTPUT"
