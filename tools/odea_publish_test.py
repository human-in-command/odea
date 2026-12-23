#!/usr/bin/env python3
"""Unit tests for tools/odea-publish (machines allowlist, legacy manifest support, signed header)."""
from __future__ import annotations

import importlib.machinery
import importlib.util
import json
import subprocess
import tempfile
import unittest
from pathlib import Path

PUBLISH_PATH = Path(__file__).resolve().parent / "odea-publish"
LOADER = importlib.machinery.SourceFileLoader("odea_publish", str(PUBLISH_PATH))
SPEC = importlib.util.spec_from_loader("odea_publish", LOADER)
assert SPEC is not None
pub = importlib.util.module_from_spec(SPEC)
LOADER.exec_module(pub)


def sample_manifest(version: str = "0.4.0", prefix: str = "odea", machines=None) -> dict:
    m = {
        "format": 1,
        "version": version,
        "publie_le": "2026-12-14T22:00:00Z",
        "cle": "0123456789abcdef",
        "cibles": {
            "linux-amd64": {
                "fichier": f"{prefix}-linux-amd64",
                "sha256": "a" * 64,
                "taille": 12345,
                "signature": "c2ln",
            }
        },
    }
    if machines is not None:
        m["machines"] = machines
    return m


class OdeaPublishTest(unittest.TestCase):
    def test_signed_header_stays_agora_poste(self) -> None:
        self.assertEqual(pub.SIGNED_HEADER, "agora-poste")
        self.assertEqual(
            pub.signed_message("0.4.0", "linux-amd64", "a" * 64),
            b"agora-poste\n0.4.0\nlinux-amd64\n" + b"a" * 64 + b"\n",
        )

    def test_validate_manifest_accepts_odea_and_legacy_agora_filenames(self) -> None:
        pub.validate_manifest(sample_manifest("0.4.0", prefix="odea"))
        pub.validate_manifest(sample_manifest("0.1.447", prefix="agora"))
        with self.assertRaises(pub.InvalidManifest):
            pub.validate_manifest(sample_manifest("0.4.0", prefix="other"))

    def test_machines_subcommand_updates_only_served_manifest(self) -> None:
        with tempfile.TemporaryDirectory() as td:
            dest = Path(td)
            vdir = dest / "0.4.0"
            vdir.mkdir()
            archived = sample_manifest("0.4.0", machines=["host-a"])
            (vdir / "manifeste.json").write_text(json.dumps(archived), encoding="utf-8")
            (dest / "manifeste.json").write_text(json.dumps(archived), encoding="utf-8")

            before, after = pub.set_machines_version(dest, "0.4.0", ["host-a", "host-b", "host-a"])
            self.assertEqual(before, ["host-a"])
            self.assertEqual(after, ["host-a", "host-b"])

            served = json.loads((dest / "manifeste.json").read_text(encoding="utf-8"))
            self.assertEqual(served["machines"], ["host-a", "host-b"])
            self.assertEqual(served["cibles"], archived["cibles"])

            # Archived version manifest remains immutable
            still_archived = json.loads((vdir / "manifeste.json").read_text(encoding="utf-8"))
            self.assertEqual(still_archived["machines"], ["host-a"])

            # Opening removes machines cleanly
            self.assertEqual(pub.serve_version(dest, "0.4.0"), "opened")
            opened = json.loads((dest / "manifeste.json").read_text(encoding="utf-8"))
            self.assertNotIn("machines", opened)

    def test_machines_rejects_wrong_version_empty_or_invalid_name(self) -> None:
        with tempfile.TemporaryDirectory() as td:
            dest = Path(td)
            vdir = dest / "0.4.0"
            vdir.mkdir()
            (vdir / "manifeste.json").write_text(json.dumps(sample_manifest("0.4.0")), encoding="utf-8")
            (dest / "manifeste.json").write_text(json.dumps(sample_manifest("0.4.0")), encoding="utf-8")

            with self.assertRaises(pub.Refusal):
                pub.set_machines_version(dest, "0.4.0", ["", "  "])
            with self.assertRaises(pub.Refusal):
                pub.set_machines_version(dest, "0.4.0", ["Bad_Name"])
            with self.assertRaises(pub.Refusal):
                pub.set_machines_version(dest, "0.4.1", ["host-a"])


class BuildBinariesTest(unittest.TestCase):
    def test_two_targets_each_get_their_own_binary_in_the_output_folder(self) -> None:
        # Regression (#1743): the output folder and the binary shared a name, so the second
        # target was written under the first binary's name.
        from unittest import mock

        with tempfile.TemporaryDirectory() as td:
            root = Path(td)
            source = root / "src"
            (source / "connector").mkdir(parents=True)
            (source / "connector" / "go.mod").write_text("module odea/connector\n", encoding="utf-8")
            out = root / "out"
            built = []

            def fake_run(cmd, **kwargs):
                built.append((cmd[cmd.index("-o") + 1], kwargs["env"]["GOOS"], kwargs["env"]["GOARCH"]))
                Path(cmd[cmd.index("-o") + 1]).write_bytes(b"binary")
                return subprocess.CompletedProcess(cmd, 0, "", "")

            key = root / "k.pem"
            key.write_text("", encoding="utf-8")
            with mock.patch.object(pub, "check_private_key"), \
                 mock.patch.object(pub, "public_raw", return_value=b"\x00" * 32), \
                 mock.patch.object(pub.shutil, "which", return_value="/usr/bin/go"), \
                 mock.patch.object(pub.subprocess, "run", side_effect=fake_run), \
                 mock.patch.object(pub, "say"):
                pub.build_binaries("0.1.0", key, source, out, ["linux-amd64", "darwin-arm64"])

            self.assertEqual(
                built,
                [
                    (str(out / "odea-linux-amd64"), "linux", "amd64"),
                    (str(out / "odea-darwin-arm64"), "darwin", "arm64"),
                ],
            )
            self.assertTrue((out / "odea-linux-amd64").is_file())
            self.assertTrue((out / "odea-darwin-arm64").is_file())


if __name__ == "__main__":
    unittest.main()
