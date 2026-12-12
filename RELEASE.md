# OpenTelemetry Lambda Layer Release Procedure

Releases are PR based. The last released version of each component is tracked in
[.github/release-tracker.yaml](.github/release-tracker.yaml); that file is the
only thing a release PR changes.

## Prepare a release

1. A maintainer/approver manually runs the
   [Prepare release PR workflow](https://github.com/open-telemetry/opentelemetry-lambda/actions/workflows/prepare-release.yml)
   and selects the component to release (`layer-collector`, `layer-python`,
   `layer-nodejs`, `layer-javaagent`, or `layer-ruby`).
2. The workflow minor-bumps the component's version in the release tracker,
   opens a draft PR that only changes the tracker (via
   [create-pull-request](https://github.com/marketplace/actions/create-pull-request))
   on `release/{{component}}-{{version}}`, and points the git tag
   `{{component}}/{{version}}` at that PR branch's head. (Components with a
   manifest in `python/nodejs/ruby` also trigger
   this automatically when their manifest lands on `main`, via
   [release-on-manifest-change.yml](.github/workflows/release-on-manifest-change.yml).)
3. The workflow builds the layer artifact(s) with the existing build actions,
   creates a draft GitHub release for the tag with
   [softprops/action-gh-release](https://github.com/softprops/action-gh-release),
   attaches the artifact(s), and fills in release notes generated with
   [Release Drafter](https://github.com/release-drafter/release-drafter) using
   the component's dedicated config in its folder (`collector/`, `python/`,
   `nodejs/`, `java/`, or `ruby/` `release-drafter.yml`, so templates can be
   customized per component), from the component labels, filtered to only
   that component. The release version is the version from the tracker bump.

While the PR is open, a maintainer can comment `/regenerate-release-notes` to
regenerate the draft release notes and move the tag to the latest head of the
release branch (see
[regenerate-release-notes.yml](.github/workflows/regenerate-release-notes.yml)).
Re-running the prepare workflow for the same component reuses the open PR.

## Publish a release

Merging the release PR triggers
[publish-release.yml](.github/workflows/publish-release.yml), which:

1. verifies the merged PR only changed the release tracker,
2. moves the `{{component}}/{{version}}` tag to the merge commit,
3. dispatches the component's existing release workflow
   (`release-layer-*.yml`, which builds the layer, runs integration tests where
   applicable, and publishes it to AWS in all regions),
4. publishes the draft GitHub release, and
5. comments a summary of the result on the merged PR.

If publishing to AWS fails, the GitHub release stays a draft.

## Legacy tag pushes

Manually pushing a `layer-*/{{version}}` tag still works: the existing
`release-layer-*.yml` workflows trigger on the tag, create a draft release if
one does not exist yet, publish the layer to AWS, and leave the release as a
draft for manual review/publication.
