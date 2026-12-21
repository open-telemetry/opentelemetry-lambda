#!/usr/bin/env bash
set -euo pipefail

work=$(mktemp -d)
layer=$(basename "$ARTIFACT_PATH" .zip)
version=$GITHUB_SHA
if [[ "$GITHUB_REF_TYPE" == tag ]]; then
  version=${GITHUB_REF_NAME##*/}
fi

# The Java agent and wrapper share one runner.
curl -fsSL --skip-existing https://github.com/cdxgen/cdxgen/releases/download/v13.10.1/cdxgen-linux-amd64 -o "$RUNNER_TEMP/cdxgen"
echo "9123ac8c4f4033e74b5217d61f39557495e13c9fcf1fd8f9644af928ca2f62e1  $RUNNER_TEMP/cdxgen" | sha256sum -c
chmod +x "$RUNNER_TEMP/cdxgen"

src="$work/$layer"
args=(--fail-on-error)
case "$PROJECT_TYPE" in
  go)
    # cdxgen uses blint to read the dependencies linked into the Go binary.
    curl -fsSL https://github.com/owasp-dep-scan/blint/releases/download/v4.1.1/blint-linux-amd64 -o "$work/blint"
    echo "a61450fd408ccc4b9a1114eb50714b3c6485b9adc3bfd6989925f66eec3f21d3  $work/blint" | sha256sum -c
    chmod +x "$work/blint"
    export PATH="$work:$PATH"
    # Blint uses the binary's filename as the component name.
    unzip -p "$ARTIFACT_PATH" extensions/collector > "$src"
    ;;
  js)
    # Keep the bundle and installed externals separate, even when versions differ.
    mkdir "$src"
    unzip -q "$ARTIFACT_PATH" package.json package-lock.json -d "$src/externals"
    cp nodejs/distros/otel/build/bundle-lock.json "$src/package-lock.json"
    version="$version" yq -o=json '{"name": .name, "version": strenv(version), "dependencies": .dependencies}' \
      nodejs/distros/otel/package.json > "$src/package.json"
    args+=(--no-babel --project-group @opentelemetry-lambda)
    ;;
  ruby)
    # The lockfile includes other platforms. Scan only the installed gem specifications.
    unzip -joq "$ARTIFACT_PATH" 'ruby/gems/*/specifications/*.gemspec' -d "$src"
    args=() # cdxgen warns when scanning gemspecs without a lockfile.
    ;;
  jar|python)
    unzip -q "$ARTIFACT_PATH" -d "$src"
    ;;
esac

sbom="$RUNNER_TEMP/$layer.sbom.json"
"$RUNNER_TEMP/cdxgen" "$src" -t "$PROJECT_TYPE" --project-name "$layer" --project-version "$version" \
  --no-install-deps --no-include-formulation "${args[@]}" -o "$sbom"

if [[ "$PROJECT_TYPE" == go ]]; then
  # Blint ignores cdxgen's --project-version.
  version="$version" yq -i '.metadata.component.version = strenv(version)' "$sbom"
elif [[ "$layer" == opentelemetry-javaagent-layer ]]; then
  # The upstream SBOM lists the dependencies shaded into the agent JAR.
  yq -i 'with(.components[] | select(.name == "opentelemetry-javaagent");
    .externalReferences += [{"type": "bom", "url": "https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/download/v\(.version)/opentelemetry-java-instrumentation-SBOM.zip"}]
  )' "$sbom"
fi
yq -e '.components | length > 0' "$sbom" >/dev/null || {
  echo "No components found for $layer" >&2
  exit 1
}
echo "file=$layer.sbom.json" >> "$GITHUB_OUTPUT"
