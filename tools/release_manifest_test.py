#!/usr/bin/env python3
"""Unit tests for tools/release_manifest.py."""

from __future__ import annotations

import base64
import json
import os
import struct
import subprocess
import sys
import tarfile
import tempfile
import unittest
import zipfile
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import postgresql_pin  # noqa: E402
import release_manifest  # noqa: E402

ROOT = Path(__file__).resolve().parent.parent
PIN_PATH = ROOT / "deploy" / "postgresql-pin.json"


def _generate_ed25519_key(path: Path) -> bytes:
    subprocess.run(
        ["openssl", "genpkey", "-algorithm", "ed25519", "-out", str(path)],
        check=True,
        capture_output=True,
    )
    os.chmod(path, 0o600)
    return release_manifest.public_raw_from_private_pem(path)


def _sample_published_pin() -> dict:
    pin = json.loads(PIN_PATH.read_text(encoding="utf-8"))
    for idx, target in enumerate(postgresql_pin.TARGETS):
        pin["targets"][target]["sha256"] = f"{idx:x}" * 64
    return pin


class ReleaseManifestTest(unittest.TestCase):
    def test_postgresql_manifest_sign_verify_and_tamper_refusal(self) -> None:
        with tempfile.TemporaryDirectory() as tmpdir:
            tmp = Path(tmpdir)
            key_path = tmp / "release.pem"
            other_key_path = tmp / "other.pem"
            pub_raw = _generate_ed25519_key(key_path)
            other_pub_raw = _generate_ed25519_key(other_key_path)

            dist = tmp / "dist"
            dist.mkdir()
            for idx, target in enumerate(release_manifest.TARGETS):
                fname = postgresql_pin.archive_name_for("17.12", target)
                (dist / fname).write_bytes(f"pg-archive-{target}-{idx}".encode("utf-8"))

            manifest_out = tmp / "postgresql-manifest.json"
            sig_out = tmp / "postgresql-manifest.json.sig"
            sums_out = tmp / "SHA256SUMS"
            code = release_manifest.main(
                [
                    "build-postgresql",
                    "--pin",
                    str(PIN_PATH),
                    "--dist",
                    str(dist),
                    "--key",
                    str(key_path),
                    "--tag",
                    "postgresql-17.12-1",
                    "--output-manifest",
                    str(manifest_out),
                    "--output-sig",
                    str(sig_out),
                    "--output-sha256sums",
                    str(sums_out),
                ]
            )
            self.assertEqual(code, 0)
            self.assertEqual(len(sums_out.read_text(encoding="ascii").splitlines()), 6)

            verified = release_manifest.verify_manifest_files(
                manifest_out,
                sig_out,
                dist,
                expected_public_key_raw=pub_raw,
                expected_tag="postgresql-17.12-1",
                expected_kind="postgresql",
            )
            self.assertEqual(verified["signing"]["key_id"], release_manifest.key_id_of(pub_raw))

            with self.assertRaises(release_manifest.ManifestError):
                release_manifest.verify_manifest_files(
                    manifest_out,
                    sig_out,
                    dist,
                    expected_public_key_raw=other_pub_raw,
                )

            with self.assertRaises(release_manifest.ManifestError):
                release_manifest.verify_manifest_files(
                    manifest_out,
                    sig_out,
                    dist,
                    expected_public_key_raw=pub_raw,
                    expected_tag="postgresql-17.12-2",
                )

            tampered_manifest = tmp / "tampered.json"
            tampered_manifest.write_bytes(manifest_out.read_bytes().replace(b"17.12", b"17.13", 1))
            with self.assertRaises(release_manifest.ManifestError):
                release_manifest.verify_manifest_files(
                    tampered_manifest,
                    sig_out,
                    dist,
                    expected_public_key_raw=pub_raw,
                )

            (dist / "odea-pg-17.12-linux-amd64.tar.gz").write_bytes(b"corrupted-content")
            with self.assertRaises(release_manifest.ManifestError):
                release_manifest.verify_manifest_files(
                    manifest_out,
                    sig_out,
                    dist,
                    expected_public_key_raw=pub_raw,
                )

    def test_odea_release_manifest_requires_published_pg_pin_and_verifies(self) -> None:
        with tempfile.TemporaryDirectory() as tmpdir:
            tmp = Path(tmpdir)
            key_path = tmp / "release.pem"
            pub_raw = _generate_ed25519_key(key_path)
            dist = tmp / "dist"
            dist.mkdir()
            version = "1.6.0-rc.1"
            for idx, target in enumerate(release_manifest.TARGETS):
                (dist / release_manifest.connector_filename(target)).write_bytes(f"conn-{idx}".encode("utf-8"))
                (dist / release_manifest.server_bundle_filename(version, target)).write_bytes(
                    f"bundle-{idx}".encode("utf-8")
                )

            unpinned_pin = json.loads(PIN_PATH.read_text(encoding="utf-8"))
            for target in postgresql_pin.TARGETS:
                unpinned_pin["targets"][target]["sha256"] = ""
            unpinned_pin_path = tmp / "postgresql-pin-unpinned.json"
            unpinned_pin_path.write_text(json.dumps(unpinned_pin), encoding="utf-8")

            unpinned_code = release_manifest.main(
                [
                    "build-release",
                    "--pin",
                    str(unpinned_pin_path),
                    "--dist",
                    str(dist),
                    "--key",
                    str(key_path),
                    "--tag",
                    f"v{version}",
                    "--output-manifest",
                    str(tmp / "m.json"),
                    "--output-sig",
                    str(tmp / "m.json.sig"),
                ]
            )
            self.assertEqual(unpinned_code, 1)

            published_pin_path = tmp / "postgresql-pin.json"
            published_pin_path.write_text(json.dumps(_sample_published_pin()), encoding="utf-8")

            manifest_out = tmp / "release-manifest.json"
            sig_out = tmp / "release-manifest.json.sig"
            sums_out = tmp / "SHA256SUMS"
            ok_code = release_manifest.main(
                [
                    "build-release",
                    "--pin",
                    str(published_pin_path),
                    "--dist",
                    str(dist),
                    "--key",
                    str(key_path),
                    "--tag",
                    f"v{version}",
                    "--output-manifest",
                    str(manifest_out),
                    "--output-sig",
                    str(sig_out),
                    "--output-sha256sums",
                    str(sums_out),
                ]
            )
            self.assertEqual(ok_code, 0)
            self.assertEqual(len(sums_out.read_text(encoding="ascii").splitlines()), 12)

            verify_code = release_manifest.main(
                [
                    "verify",
                    "--manifest",
                    str(manifest_out),
                    "--sig",
                    str(sig_out),
                    "--dist",
                    str(dist),
                    "--public-key",
                    base64.b64encode(pub_raw).decode("ascii"),
                    "--expect-tag",
                    f"v{version}",
                    "--expect-kind",
                    "odea-release",
                ]
            )
            self.assertEqual(verify_code, 0)

    def test_rejects_permissive_private_key_mode(self) -> None:
        with tempfile.TemporaryDirectory() as tmpdir:
            key_path = Path(tmpdir) / "loose.pem"
            _generate_ed25519_key(key_path)
            os.chmod(key_path, 0o644)
            with self.assertRaises(release_manifest.ManifestError):
                release_manifest.public_raw_from_private_pem(key_path)

    def test_rejects_symlink_private_key(self) -> None:
        with tempfile.TemporaryDirectory() as tmpdir:
            tmp = Path(tmpdir)
            key_path = tmp / "real.pem"
            _generate_ed25519_key(key_path)
            symlink_path = tmp / "link.pem"
            symlink_path.symlink_to(key_path)
            with self.assertRaises(release_manifest.ManifestError) as sym_ctx:
                release_manifest.public_raw_from_private_pem(symlink_path)
            self.assertIn("symlink", str(sym_ctx.exception))

    def test_rejects_boolean_manifest_format(self) -> None:
        with self.assertRaises(release_manifest.ManifestError):
            release_manifest.validate_manifest({"format": True})

    def test_pack_server_bundle_posix_and_windows_deterministic(self) -> None:
        with tempfile.TemporaryDirectory() as tmpdir:
            tmp = Path(tmpdir)
            web_dir = tmp / "web"
            (web_dir / "js").mkdir(parents=True)
            (web_dir / "index.html").write_text("<html></html>\n", encoding="utf-8")
            (web_dir / "js" / "app.ts").write_text("export const ok = true;\n", encoding="utf-8")
            (web_dir / ".DS_Store").write_bytes(b"junk")

            server_bin = tmp / "odea-server"
            server_bin.write_bytes(b"ELF-server")
            connector_bin = tmp / "odea"
            connector_bin.write_bytes(b"ELF-connector")
            license_file = tmp / "LICENSE"
            license_file.write_text("AGPL-3.0\n", encoding="utf-8")

            tar_out_1 = tmp / "a" / "odea-server-1.6.0-linux-amd64.tar.gz"
            tar_out_2 = tmp / "b" / "odea-server-1.6.0-linux-amd64.tar.gz"
            for out in (tar_out_1, tar_out_2):
                release_manifest.pack_server_bundle(
                    target="linux-amd64",
                    version="1.6.0",
                    server_bin=server_bin,
                    connector_bin=connector_bin,
                    web_dir=web_dir,
                    license_file=license_file,
                    pin_file=PIN_PATH,
                    output_path=out,
                )
            tar_bytes_1 = tar_out_1.read_bytes()
            self.assertEqual(tar_bytes_1, tar_out_2.read_bytes())
            self.assertEqual(struct.unpack_from("<I", tar_bytes_1, 4)[0], release_manifest.FIXED_MTIME)
            with tarfile.open(tar_out_1, "r:gz") as tf:
                names = tf.getnames()
                self.assertEqual(
                    names,
                    ["LICENSE", "odea", "odea-server", "postgresql-pin.json", "web/index.html", "web/js/app.ts"],
                )
                self.assertEqual(tf.getmember("odea-server").mode, 0o755)
                self.assertEqual(tf.getmember("odea").mode, 0o755)

            zip_out_1 = tmp / "a" / "odea-server-1.6.0-windows-arm64.zip"
            zip_out_2 = tmp / "b" / "odea-server-1.6.0-windows-arm64.zip"
            for out in (zip_out_1, zip_out_2):
                release_manifest.pack_server_bundle(
                    target="windows-arm64",
                    version="1.6.0",
                    server_bin=server_bin,
                    connector_bin=connector_bin,
                    web_dir=web_dir,
                    license_file=license_file,
                    pin_file=PIN_PATH,
                    output_path=out,
                )
            self.assertEqual(zip_out_1.read_bytes(), zip_out_2.read_bytes())
            with zipfile.ZipFile(zip_out_1, "r") as zf:
                self.assertEqual(
                    zf.namelist(),
                    [
                        "LICENSE",
                        "odea-server.exe",
                        "odea.exe",
                        "postgresql-pin.json",
                        "web/index.html",
                        "web/js/app.ts",
                    ],
                )


if __name__ == "__main__":
    unittest.main()
