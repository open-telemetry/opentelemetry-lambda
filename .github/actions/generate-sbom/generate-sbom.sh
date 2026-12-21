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
    mkdir "$src"
    unzip -q "$ARTIFACT_PATH" package.json package-lock.json -d "$src/externals"
    # Let bundled packages resolve direct externals. Scan their transitive
    # dependencies separately because the bundle may use different versions.
    node -e '
      const fs = require("node:fs");
      const [src, layerVersion] = process.argv.slice(1);
      const {name, dependencies} = require("./nodejs/distros/otel/package.json");
      const manifest = {name, version: layerVersion, dependencies};
      const bundle = require("./nodejs/distros/otel/build/bundle-lock.json");
      const {packages} = require(src + "/externals/package-lock.json");
      for (const dep of Object.keys(packages[""].dependencies)) {
        const key = "node_modules/" + dep;
        const {version, integrity} = packages[key];
        bundle.packages[key] = {version, integrity};
      }
      fs.writeFileSync(src + "/package-lock.json", JSON.stringify(bundle));
      fs.writeFileSync(src + "/package.json", JSON.stringify(manifest));
    ' "$src" "$version"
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
  # Blint ignores --project-version and reports the requested versions of locally
  # replaced modules. Use the source revision in their PURLs and graph references.
  go version -m -json "$src" > "$work/build.json"
  # shellcheck disable=SC2016 # The variables in the expression belong to yq.
  build="$work/build.json" version="$version" yq -i '
    .metadata.component.version = strenv(version) |
    load(strenv(build)) as $build |
    (($build.Settings[] | select(.Key == "vcs.revision") | .Value) // strenv(GITHUB_SHA)) as $revision |
    ($build.Deps[] | select(.Replace.Version == "(devel)")) as $dep ireduce (.;
      "pkg:golang/\($dep.Path)@\($dep.Version)" as $old |
      (.components[] | select(.name == $dep.Path) | .version) = $revision |
      (.. | select(. == $old)) = "pkg:golang/\($dep.Path)@\($revision)"
    )' "$sbom"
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
{
  echo "artifact-name=${sbom##*/}"
  echo "artifact-path=$sbom"
} >> "$GITHUB_OUTPUT"
