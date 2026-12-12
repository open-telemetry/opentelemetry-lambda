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

"""Unit tests for release_tracker.py. Run with:

    python3 -m unittest discover -s .github/scripts -p 'test_*.py' -v
"""

import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))

import release_tracker as rt  # noqa: E402

REPO_TRACKER = Path(__file__).resolve().parent.parent / "release-tracker.yaml"

FIXTURE = """\
# a comment that must survive a bump
components:
  layer-python:
    version: 0.23.4
    label: layer-python
    folder: python
    language_label: python
    notes_title: Python
    build_language: python
    manifest: python/src/manifest.yaml
    workflow: release-layer-python.yml
    layers: opentelemetry-python
  layer-ruby:
    version: 1.2.3
    label: layer-ruby
    folder: ruby
    language_label: ruby
    notes_title: Ruby
    build_language: ruby
    manifest: ruby/src/manifest.yaml
    workflow: release-layer-ruby.yml
    layers: opentelemetry-ruby
"""


class VersionTest(unittest.TestCase):
    def test_bump_minor(self):
        self.assertEqual(rt.bump_minor("0.25.0"), "0.26.0")
        self.assertEqual(rt.bump_minor("0.25.9"), "0.26.0")
        self.assertEqual(rt.bump_minor("1.2.3"), "1.3.0")
        self.assertEqual(rt.bump_minor("v1.2.3"), "1.3.0")

    def test_invalid_versions(self):
        for bad in ("", "1.2", "1.2.3.4", "1.x.0", "latest", "1.2.x"):
            with self.assertRaises(rt.TrackerError, msg=bad):
                rt.parse_version(bad)

    def test_tag_format(self):
        self.assertEqual(rt.tag_for("layer-python", "0.24.0"), "layer-python/0.24.0")
        self.assertEqual(rt.tag_for("layer-python", "v0.24.0"), "layer-python/0.24.0")


class TrackerTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.tracker_path = Path(self.tmp.name) / "release-tracker.yaml"
        self.tracker_path.write_text(FIXTURE, encoding="utf-8")

    def tearDown(self):
        self.tmp.cleanup()

    def test_load_and_describe(self):
        tracker = rt.load_tracker(self.tracker_path)
        info = rt.describe(tracker, "layer-python")
        self.assertEqual(info["current_version"], "0.23.4")
        self.assertEqual(info["next_version"], "0.24.0")
        self.assertEqual(info["version"], "0.24.0")
        self.assertEqual(info["tag"], "layer-python/0.24.0")
        self.assertEqual(info["current_tag"], "layer-python/0.23.4")
        self.assertEqual(info["branch"], "release/layer-python-0.24.0")
        self.assertEqual(info["workflow"], "release-layer-python.yml")
        self.assertEqual(info["folder"], "python")
        self.assertEqual(info["release_drafter_config"], "python/release-drafter.yml")

    def test_unknown_component(self):
        tracker = rt.load_tracker(self.tracker_path)
        with self.assertRaises(rt.TrackerError):
            rt.describe(tracker, "layer-go")

    def test_bump_only_touches_one_component(self):
        before = rt.bump_component(self.tracker_path, "layer-python")
        self.assertEqual(before["next_version"], "0.24.0")
        text = self.tracker_path.read_text(encoding="utf-8")
        self.assertIn("# a comment that must survive a bump", text)
        self.assertIn("    version: 0.24.0\n", text)
        self.assertIn("    version: 1.2.3\n", text)  # ruby untouched
        tracker = rt.load_tracker(self.tracker_path)
        self.assertEqual(tracker["layer-python"]["version"], "0.24.0")
        self.assertEqual(tracker["layer-ruby"]["version"], "1.2.3")

    def test_from_labels_prefers_component_label(self):
        tracker = rt.load_tracker(self.tracker_path)
        self.assertEqual(
            rt.component_from_labels(tracker, ["release", "python", "layer-ruby"]),
            "layer-ruby",
        )
        self.assertEqual(
            rt.component_from_labels(tracker, ["release", "python"]), "layer-python"
        )

    def test_from_labels_ambiguous_or_missing(self):
        tracker = rt.load_tracker(self.tracker_path)
        with self.assertRaises(rt.TrackerError):
            rt.component_from_labels(tracker, ["release"])
        with self.assertRaises(rt.TrackerError):
            rt.component_from_labels(tracker, ["layer-python", "layer-ruby"])

    def test_from_manifest(self):
        tracker = rt.load_tracker(self.tracker_path)
        self.assertEqual(
            rt.component_from_manifest(tracker, "ruby/src/manifest.yaml"), "layer-ruby"
        )
        self.assertIsNone(rt.component_from_manifest(tracker, "collector/go.mod"))

    def test_cli_show_and_bump(self):
        script = Path(rt.__file__)
        out = subprocess.run(
            [sys.executable, str(script), "--tracker", str(self.tracker_path),
             "show", "--component", "layer-ruby"],
            capture_output=True, text=True, check=True,
        ).stdout
        self.assertIn("current_version=1.2.3", out)
        self.assertIn("next_version=1.3.0", out)
        self.assertIn("tag=layer-ruby/1.3.0", out)

        subprocess.run(
            [sys.executable, str(script), "--tracker", str(self.tracker_path),
             "bump", "--component", "layer-ruby"],
            capture_output=True, text=True, check=True,
        )
        tracker = rt.load_tracker(self.tracker_path)
        self.assertEqual(tracker["layer-ruby"]["version"], "1.3.0")


class FilterNotesTest(unittest.TestCase):
    NOTES = """\
## What's Changed
* preamble change by @someone in https://example.invalid/1

## Python
* python change by @someone in https://example.invalid/2

## Ruby
* ruby change by @someone in https://example.invalid/3

**Full Changelog**: https://example.invalid/compare/a...b
"""

    def test_filter_keeps_only_component_section(self):
        filtered = rt.filter_release_notes(self.NOTES, "Python")
        self.assertIn("## Python", filtered)
        self.assertIn("python change", filtered)
        self.assertNotIn("ruby change", filtered)
        # The uncategorized "What's Changed" section is not component specific.
        self.assertNotIn("preamble change", filtered)
        self.assertIn("**Full Changelog**", filtered)

    def test_filter_without_matching_section(self):
        filtered = rt.filter_release_notes(self.NOTES, "Go")
        self.assertNotIn("python change", filtered)
        self.assertNotIn("ruby change", filtered)
        self.assertIn("**Full Changelog**", filtered)


class RepoTrackerTest(unittest.TestCase):
    def test_repo_tracker_is_valid_and_seeded_from_latest_tags(self):
        tracker = rt.load_tracker(REPO_TRACKER)
        self.assertEqual(
            set(tracker),
            {"layer-collector", "layer-python", "layer-nodejs",
             "layer-javaagent", "layer-ruby"},
        )
        # Latest tags at the time the tracker was introduced.
        expected = {
            "layer-collector": "0.25.0",
            "layer-python": "0.23.0",
            "layer-nodejs": "0.26.0",
            "layer-javaagent": "0.23.0",
            "layer-ruby": "0.17.0",
        }
        for component, version in expected.items():
            self.assertEqual(tracker[component]["version"], version, component)

    def test_repo_has_per_component_release_drafter_configs(self):
        # Dedicated config per component lives in the component folder
        # (maintainer request); there is no single shared config any more.
        repo_root = Path(__file__).resolve().parents[2]
        self.assertFalse((repo_root / ".github/release-drafter.yml").exists())
        tracker = rt.load_tracker(REPO_TRACKER)
        for component, entry in tracker.items():
            info = rt.describe(tracker, component)
            config = repo_root / info["release_drafter_config"]
            self.assertTrue(config.is_file(), config)
            text = config.read_text(encoding="utf-8")
            self.assertIn(f"title: {entry['notes_title']}", text, component)
            self.assertIn(f"- {entry['label']}", text, component)


if __name__ == "__main__":
    unittest.main()
