# OpenTelemetry Lambda Layer Release Procedure

## Publish a draft by merging a release PR

1. Prepare a draft with a tag such as `layer-python/0.27.0` and the layer ZIPs attached.
   For Python and Ruby, run [Distro CI](.github/workflows/ci-distro.yml) with the
   desired distro and `dry-run` disabled. Do not push a new tag first.
2. Open a PR to `main` from a branch in this repository named `release/<tag>`,
   for example `release/layer-python/0.27.0`. Apply the `release` label before merging.
   The tag must use `layer-<component>/X.Y.Z` with component `python`, `ruby`,
   `nodejs`, `javaagent` (both Java ZIPs), or `collector` (amd64 and arm64 ZIPs).
3. Merge the PR and monitor [release-publish](.github/workflows/release-publish.yml).
   It verifies the draft ZIPs, tests them on both architectures, updates the draft
   notes, publishes the tested ZIPs to AWS, and publishes the GitHub release.

If a required job fails, the release stays in draft. After resolving the failure,
use **Re-run failed jobs** to avoid publishing another version in successful regions.
If the draft assets changed, review the AWS results before retrying.

## Publish directly by pushing a tag

The tag workflows skip tags with an existing draft or published release.
For a new tag, follow these steps.

1. Create a new tag for the layer to publish. For example, to create a new collector layer, the following command is used:
        `git tag layer-collector/0.0.8`
2. Push the tag to [opentelemetry-lambda](https://github.com/open-telemetry/opentelemetry-lambda) repository to trigger the publish action:
        `git push origin tag layer-collector/0.0.8`
3. Wait for the [release workflow](https://github.com/open-telemetry/opentelemetry-lambda/actions/workflows/release-layer-collector.yml) to finish.
4. Review the generated draft in [GitHub Releases](https://github.com/open-telemetry/opentelemetry-lambda/releases)
   and publish it. The tag workflow has already published the layers to AWS.
