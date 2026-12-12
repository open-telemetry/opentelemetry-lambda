#!/usr/bin/env python3
# Copyright The OpenTelemetry Authors
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

"""Helpers for the PR-based release process.

The release tracker (``.github/release-tracker.yaml``) records the last
released version of each component. A release PR bumps exactly one component
by one minor version; the bumped version is used as ``{{component}}/{{version}}``
for the git tag, the draft GitHub release, and the AWS layer name.

This module is deliberately dependency free (standard library only) so it can
run on a stock GitHub Actions runner and in unit tests:

    show --component layer-python            # print key=value lines
    bump --component layer-python            # minor-bump the tracker in place
    from-labels --labels "release,layer-python"
    from-manifest --path python/src/manifest.yaml
    filter-notes --component layer-python --input raw.md --output notes.md
"""

import argparse
import re
import sys
from pathlib import Path

DEFAULT_TRACKER = Path(__file__).resolve().parent.parent / "release-tracker.yaml"

REQUIRED_KEYS = (
    "version",
    "label",
    "folder",
    "notes_title",
    "build_language",
    "workflow",
)

_VERSION_RE = re.compile(r"^v?(\d+)\.(\d+)\.(\d+)$")
_COMPONENT_RE = re.compile(r"^([A-Za-z0-9_-]+):\s*$")
_KEY_RE = re.compile(r"^\s+([A-Za-z0-9_-]+):\s*(.*?)\s*$")


class TrackerError(ValueError):
    """Raised for malformed trackers, versions, or unknown components."""


def parse_version(version):
    """Return ``(major, minor, patch)`` for a ``X.Y.Z`` version string."""
    match = _VERSION_RE.match(version.strip())
    if not match:
        raise TrackerError(
            f"invalid version {version!r}: expected MAJOR.MINOR.PATCH"
        )
    return tuple(int(part) for part in match.groups())


def bump_minor(version):
    """Return the next minor version, e.g. ``0.25.9`` -> ``0.26.0``."""
    major, minor, _patch = parse_version(version)
    return f"{major}.{minor + 1}.0"


def format_version(version):
    major, minor, patch = parse_version(version)
    return f"{major}.{minor}.{patch}"


def tag_for(component, version):
    """Git tag for a release: ``{{component}}/{{version}}``."""
    return f"{component}/{format_version(version)}"


def _unquote(value):
    if len(value) >= 2 and value[0] == value[-1] and value[0] in ("'", '"'):
        return value[1:-1]
    return value


def load_tracker(path):
    """Parse the release tracker.

    Only the small YAML subset used by ``release-tracker.yaml`` is supported:
    a top level ``components:`` mapping of component names to scalar keys.
    Returns ``{component: {key: value}}`` preserving component order.
    """
    components = {}
    current = None
    in_components = False
    for lineno, raw in enumerate(Path(path).read_text(encoding="utf-8").splitlines(), 1):
        stripped = raw.strip()
        if not stripped or stripped.startswith("#"):
            continue
        if raw == "components:":
            in_components = True
            continue
        if not in_components:
            continue
        if not raw[0].isspace():
            # A new top level key ends the components block.
            in_components = False
            current = None
            continue
        indent = len(raw) - len(raw.lstrip(" "))
        if indent == 2:
            match = _COMPONENT_RE.match(stripped)
            if not match:
                raise TrackerError(f"{path}:{lineno}: expected a component name")
            current = match.group(1)
            if current in components:
                raise TrackerError(f"{path}:{lineno}: duplicate component {current!r}")
            components[current] = {}
        elif current is not None and indent == 4:
            match = _KEY_RE.match(raw)
            if not match:
                raise TrackerError(f"{path}:{lineno}: expected 'key: value'")
            key, value = match.group(1), _unquote(match.group(2))
            if key in components[current]:
                raise TrackerError(
                    f"{path}:{lineno}: duplicate key {key!r} for {current!r}"
                )
            components[current][key] = value
        else:
            raise TrackerError(f"{path}:{lineno}: unsupported indentation")
    if not components:
        raise TrackerError(f"{path}: no components found")
    for name, entry in components.items():
        for key in REQUIRED_KEYS:
            if not entry.get(key):
                raise TrackerError(f"component {name!r} is missing {key!r}")
        format_version(entry["version"])  # validate early
    return components


def get_component(tracker, component):
    try:
        return tracker[component]
    except KeyError:
        known = ", ".join(sorted(tracker))
        raise TrackerError(
            f"unknown component {component!r}; expected one of: {known}"
        ) from None


def describe(tracker, component):
    """All values a release workflow needs for one component."""
    entry = get_component(tracker, component)
    current = format_version(entry["version"])
    nxt = bump_minor(current)
    return {
        "component": component,
        "current_version": current,
        "next_version": nxt,
        # Version the release will use once its PR is merged.
        "version": nxt,
        "tag": tag_for(component, nxt),
        "current_tag": tag_for(component, current),
        "branch": f"release/{component}-{nxt}",
        "label": entry["label"],
        "folder": entry["folder"],
        # Dedicated per-component Release Drafter config in the component
        # folder; workflows pass it as `/<folder>/release-drafter.yml`.
        "release_drafter_config": f"{entry['folder']}/release-drafter.yml",
        "language_label": entry.get("language_label", ""),
        "notes_title": entry["notes_title"],
        "build_language": entry["build_language"],
        "manifest": entry.get("manifest", ""),
        "workflow": entry["workflow"],
        "layers": entry.get("layers", ""),
    }


def bump_component(path, component):
    """Minor-bump one component's version in the tracker file in place.

    Only the ``version:`` line of that component is rewritten; every other
    line (comments included) is preserved verbatim. Returns the component
    description as it was before the bump, with ``version`` set to the new
    version via ``next_version``.
    """
    path = Path(path)
    tracker = load_tracker(path)
    before = describe(tracker, component)
    lines = path.read_text(encoding="utf-8").splitlines(keepends=True)
    in_component = False
    replaced = False
    for index, raw in enumerate(lines):
        stripped = raw.strip()
        if raw.startswith("  ") and not raw.startswith("    "):
            match = _COMPONENT_RE.match(stripped)
            in_component = bool(match and match.group(1) == component)
            continue
        if in_component and re.match(r"\s+version:", raw):
            newline = "\n" if raw.endswith("\n") else ""
            lines[index] = f"    version: {before['next_version']}{newline}"
            replaced = True
            in_component = False
    if not replaced:
        raise TrackerError(f"no version line found for component {component!r}")
    path.write_text("".join(lines), encoding="utf-8")
    return before


def component_from_labels(tracker, labels):
    """Return the single component whose label is present in ``labels``."""
    by_label = {entry["label"]: name for name, entry in tracker.items()}
    # The language label is accepted as a fallback for older PRs.
    for entry_name, entry in tracker.items():
        if entry.get("language_label"):
            by_label.setdefault(entry["language_label"], entry_name)
    # Prefer explicit component labels over the language fallback.
    component_labels = [
        label for label in labels if label in {e["label"] for e in tracker.values()}
    ]
    candidates = component_labels or [
        label for label in labels if label in by_label
    ]
    found = {by_label[label] for label in candidates if label in by_label}
    if len(found) != 1:
        raise TrackerError(
            "expected exactly one component label, found: "
            + (", ".join(sorted(found)) or "none")
        )
    return found.pop()


def component_from_manifest(tracker, manifest_path):
    """Return the component owning ``manifest_path``, or ``None``."""
    wanted = manifest_path.strip()
    for name, entry in tracker.items():
        if entry.get("manifest") and entry["manifest"] == wanted:
            return name
    return None


def filter_release_notes(notes, notes_title):
    """Keep only the ``notes_title`` section of generated release notes.

    Release Drafter's notes are grouped under ``## <title>`` headings (see
    the component's ``<folder>/release-drafter.yml``). Lines before the
    first heading and any ``**Full Changelog**`` line are always kept so
    the filtered notes retain their context.
    """
    kept = []
    title = notes_title.strip().lower()
    keep_section = True  # preamble before the first heading
    for line in notes.splitlines():
        if line.startswith("## "):
            heading = line[3:].strip().lower()
            keep_section = heading == title or heading.startswith(title)
        if keep_section or "**Full Changelog**" in line:
            kept.append(line)
    text = "\n".join(kept).strip("\n")
    return text + "\n" if text else ""


def _print_kv(mapping):
    for key, value in mapping.items():
        print(f"{key}={value}")


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--tracker", default=str(DEFAULT_TRACKER))
    sub = parser.add_subparsers(dest="command", required=True)

    show = sub.add_parser("show", help="print component values as key=value lines")
    show.add_argument("--component", required=True)

    bump = sub.add_parser("bump", help="minor-bump a component in the tracker")
    bump.add_argument("--component", required=True)

    labels = sub.add_parser("from-labels", help="resolve a component from PR labels")
    labels.add_argument("--labels", required=True, help="comma/space separated labels")

    manifest = sub.add_parser("from-manifest", help="resolve a component from a manifest path")
    manifest.add_argument("--path", required=True)

    filt = sub.add_parser("filter-notes", help="filter generated release notes")
    filt.add_argument("--component", required=True)
    filt.add_argument("--input", required=True, dest="input_path")
    filt.add_argument("--output", required=True, dest="output_path")

    args = parser.parse_args(argv)
    tracker_path = Path(args.tracker)
    tracker = load_tracker(tracker_path)

    if args.command == "show":
        _print_kv(describe(tracker, args.component))
    elif args.command == "bump":
        _print_kv(bump_component(tracker_path, args.component))
    elif args.command == "from-labels":
        names = [item for item in re.split(r"[,\s]+", args.labels.strip()) if item]
        print(f"component={component_from_labels(tracker, names)}")
    elif args.command == "from-manifest":
        component = component_from_manifest(tracker, args.path)
        print(f"component={component or ''}")
    elif args.command == "filter-notes":
        entry = get_component(tracker, args.component)
        raw = Path(args.input_path).read_text(encoding="utf-8")
        Path(args.output_path).write_text(
            filter_release_notes(raw, entry["notes_title"]), encoding="utf-8"
        )
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except TrackerError as exc:
        print(f"error: {exc}", file=sys.stderr)
        sys.exit(1)
