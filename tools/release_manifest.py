#!/usr/bin/env python3
"""Generate, sign, verify, and pack Odea release artifacts and Ed25519 manifests.

Signed payload format (exact UTF-8 bytes, directly verifiable via Go's
crypto/ed25519.Verify):

    b"odea-release-manifest-v1\\n" + canonical_manifest_json_bytes

Detached signature file (`*.sig`) holds the standard base64 encoding of the raw
64-byte Ed25519 signature followed by a single newline. Uses Python stdlib and
OpenSSL 3.x (`openssl pkeyutl -rawin`) with zero external dependencies.
"""

from __future__ import annotations

import argparse
import base64
import gzip
import hashlib
import io
import json
import os
import re
import shutil
import stat
import subprocess
import sys
import tarfile
import tempfile
import time
import zipfile
from pathlib import Path
from typing import Any

sys.path.insert(0, str(Path(__file__).resolve().parent))
import postgresql_pin  # noqa: E402

MANIFEST_FORMAT = 1
SIGNATURE_DOMAIN = b"odea-release-manifest-v1\n"
DER_PUBLIC_PREFIX = bytes.fromhex("302a300506032b6570032100")
TARGETS = postgresql_pin.TARGETS

RE_SHA256 = re.compile(r"^[0-9a-f]{64}\Z")
RE_KEY_ID = re.compile(r"^[0-9a-f]{16}\Z")
RE_SEMVER = re.compile(r"^[0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,4}(?:-[0-9A-Za-z][0-9A-Za-z.]{0,30})?\Z")
RE_ISO_UTC = re.compile(r"^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z\Z")
FIXED_MTIME = 1700000000


class ManifestError(ValueError):
    """Raised when manifest creation, signing, or verification fails."""


def connector_filename(target: str) -> str:
    """Return the canonical connector binary filename for a target."""
    if target not in TARGETS:
        raise ManifestError(f"unknown target: {target!r}")
    return f"odea-{target}" + (".exe" if target.startswith("windows-") else "")


def server_bundle_filename(version: str, target: str) -> str:
    """Return the canonical server bundle archive filename for version and target."""
    if target not in TARGETS:
        raise ManifestError(f"unknown target: {target!r}")
    ext = "zip" if target.startswith("windows-") else "tar.gz"
    return f"odea-server-{version}-{target}.{ext}"


def key_id_of(public_key_raw: bytes) -> str:
    """Return the 16-hex key identifier matching connector/internal/update.KeyID."""
    if len(public_key_raw) != 32:
        raise ManifestError("Ed25519 public key must be 32 raw bytes")
    return hashlib.sha256(public_key_raw).hexdigest()[:16]


def decode_public_key_b64(public_key_b64: str) -> bytes:
    """Decode and validate a base64-encoded 32-byte raw Ed25519 public key."""
    try:
        raw = base64.b64decode(public_key_b64.strip(), validate=True)
    except Exception as exc:
        raise ManifestError(f"invalid base64 public key: {exc}") from exc
    if len(raw) != 32:
        raise ManifestError(f"expected 32-byte Ed25519 public key, got {len(raw)} bytes")
    return raw


def canonical_json_bytes(manifest: dict[str, Any]) -> bytes:
    """Return deterministic UTF-8 JSON bytes with sorted keys and trailing newline."""
    return (json.dumps(manifest, sort_keys=True, indent=2, ensure_ascii=False) + "\n").encode("utf-8")


def signed_payload(manifest_bytes: bytes) -> bytes:
    """Return the exact domain-separated bytes signed with Ed25519."""
    return SIGNATURE_DOMAIN + manifest_bytes


def format_sha256sums(entries: list[tuple[str, str]]) -> str:
    """Format sorted '<sha256>  <filename>' lines using C-locale filename order."""
    ordered = sorted(entries, key=lambda item: item[1].encode("utf-8"))
    return "".join(f"{digest}  {name}\n" for digest, name in ordered)


def sha256_of_file(path: Path) -> str:
    """Compute lowercase hex SHA-256 of a file."""
    hasher = hashlib.sha256()
    with path.open("rb") as fh:
        for chunk in iter(lambda: fh.read(1 << 20), b""):
            hasher.update(chunk)
    return hasher.hexdigest()


def _run_openssl(*args: str) -> bytes:
    if shutil.which("openssl") is None:
        raise ManifestError("openssl not found in PATH")
    proc = subprocess.run(["openssl", *args], capture_output=True, check=False)
    if proc.returncode != 0:
        detail = proc.stderr.decode("utf-8", errors="replace").strip()[:300]
        raise ManifestError(f"openssl {args[0]} failed: {detail}")
    return proc.stdout


def check_private_key_file(key_path: Path) -> None:
    """Ensure the Ed25519 private key file exists, is not a symlink, and is not group/world readable on POSIX."""
    if key_path.is_symlink():
        raise ManifestError(f"signing key must not be a symlink: {key_path}")
    if not key_path.is_file():
        raise ManifestError(f"signing key not found: {key_path}")
    if os.name == "posix":
        mode = stat.S_IMODE(key_path.stat().st_mode)
        if mode & 0o077:
            raise ManifestError(f"signing key {key_path} has permissive mode {mode:o}; expected 0600")


def public_raw_from_private_pem(key_path: Path) -> bytes:
    """Extract the 32-byte raw Ed25519 public key from a PKCS#8 PEM private key."""
    check_private_key_file(key_path)
    der = _run_openssl("pkey", "-in", str(key_path), "-pubout", "-outform", "DER")
    if len(der) != 44 or not der.startswith(DER_PUBLIC_PREFIX):
        raise ManifestError(f"{key_path} is not a valid Ed25519 private key")
    return der[-32:]


def pem_from_public_raw(public_key_raw: bytes) -> str:
    """Encode a 32-byte raw Ed25519 public key as SubjectPublicKeyInfo PEM."""
    if len(public_key_raw) != 32:
        raise ManifestError("expected 32-byte raw Ed25519 public key")
    b64 = base64.b64encode(DER_PUBLIC_PREFIX + public_key_raw).decode("ascii")
    return f"-----BEGIN PUBLIC KEY-----\n{b64}\n-----END PUBLIC KEY-----\n"


def sign_bytes(key_path: Path, payload: bytes) -> str:
    """Sign raw bytes with Ed25519 and return standard base64 of the 64-byte signature."""
    check_private_key_file(key_path)
    with tempfile.TemporaryDirectory(prefix="odea-sign-") as tmpdir:
        msg_path = Path(tmpdir) / "payload"
        msg_path.write_bytes(payload)
        sig = _run_openssl("pkeyutl", "-sign", "-inkey", str(key_path), "-rawin", "-in", str(msg_path))
    if len(sig) != 64:
        raise ManifestError(f"unexpected Ed25519 signature length: {len(sig)}")
    return base64.b64encode(sig).decode("ascii")


def verify_bytes(public_key_raw: bytes, payload: bytes, signature_b64: str) -> bool:
    """Verify a base64 Ed25519 signature over raw payload bytes."""
    if len(public_key_raw) != 32:
        return False
    try:
        sig = base64.b64decode(signature_b64.strip(), validate=True)
    except Exception:
        return False
    if len(sig) != 64:
        return False
    with tempfile.TemporaryDirectory(prefix="odea-verify-") as tmpdir:
        tmp = Path(tmpdir)
        (tmp / "pub.pem").write_text(pem_from_public_raw(public_key_raw), encoding="ascii")
        (tmp / "payload").write_bytes(payload)
        (tmp / "sig").write_bytes(sig)
        proc = subprocess.run(
            [
                "openssl",
                "pkeyutl",
                "-verify",
                "-pubin",
                "-inkey",
                str(tmp / "pub.pem"),
                "-rawin",
                "-in",
                str(tmp / "payload"),
                "-sigfile",
                str(tmp / "sig"),
            ],
            capture_output=True,
            check=False,
        )
        return proc.returncode == 0


def _validate_signing_block(signing: Any) -> tuple[str, bytes]:
    if not isinstance(signing, dict):
        raise ManifestError("signing: object required")
    if signing.get("algorithm") != "ed25519":
        raise ManifestError(f"signing.algorithm: expected 'ed25519', got {signing.get('algorithm')!r}")
    pub_b64 = signing.get("public_key")
    if not isinstance(pub_b64, str):
        raise ManifestError("signing.public_key: string required")
    pub_raw = decode_public_key_b64(pub_b64)
    kid = signing.get("key_id")
    if not isinstance(kid, str) or not RE_KEY_ID.match(kid):
        raise ManifestError("signing.key_id: expected 16 lowercase hex chars")
    if kid != key_id_of(pub_raw):
        raise ManifestError(f"signing.key_id {kid!r} does not match public_key ({key_id_of(pub_raw)!r})")
    return kid, pub_raw


def _validate_artifact_map(
    section: Any,
    section_name: str,
    expected_name_fn,
) -> dict[str, dict[str, Any]]:
    if not isinstance(section, dict) or set(section.keys()) != set(TARGETS):
        raise ManifestError(f"{section_name}: must contain all 6 targets")
    for target in TARGETS:
        entry = section[target]
        if not isinstance(entry, dict):
            raise ManifestError(f"{section_name}.{target}: object required")
        exp_name = expected_name_fn(target)
        if entry.get("filename") != exp_name:
            raise ManifestError(f"{section_name}.{target}.filename: expected {exp_name!r}, got {entry.get('filename')!r}")
        sha = entry.get("sha256")
        if not isinstance(sha, str) or not RE_SHA256.match(sha):
            raise ManifestError(f"{section_name}.{target}.sha256: expected 64 lowercase hex chars")
        size = entry.get("size")
        if isinstance(size, bool) or not isinstance(size, int) or size <= 0:
            raise ManifestError(f"{section_name}.{target}.size: positive integer required")
    return section


def validate_manifest(data: Any) -> dict[str, Any]:
    """Validate either a 'postgresql' or 'odea-release' manifest object."""
    if not isinstance(data, dict):
        raise ManifestError("manifest must be a JSON object")
    if isinstance(data.get("format"), bool) or data.get("format") != MANIFEST_FORMAT:
        raise ManifestError(f"format: expected {MANIFEST_FORMAT}")
    published_at = data.get("published_at")
    if not isinstance(published_at, str) or not RE_ISO_UTC.match(published_at):
        raise ManifestError(f"published_at: ISO-8601 UTC timestamp required, got {published_at!r}")
    _validate_signing_block(data.get("signing"))

    kind = data.get("kind")
    if kind == "postgresql":
        tag = data.get("release_tag")
        if not isinstance(tag, str) or not postgresql_pin.RE_RELEASE_TAG.match(tag):
            raise ManifestError(f"release_tag: invalid postgresql tag {tag!r}")
        pg = data.get("postgresql")
        if not isinstance(pg, dict):
            raise ManifestError("postgresql: object required")
        version = pg.get("version")
        if not isinstance(version, str) or not postgresql_pin.RE_PG17_VERSION.match(version):
            raise ManifestError(f"postgresql.version: invalid {version!r}")
        if not tag.startswith(f"postgresql-{version}-"):
            raise ManifestError(f"release_tag {tag!r} does not match postgresql.version {version!r}")
        exp_url, _ = postgresql_pin.expected_source_urls(version)
        if pg.get("source_url") != exp_url:
            raise ManifestError(f"postgresql.source_url: expected {exp_url!r}")
        if not isinstance(pg.get("source_sha256"), str) or not RE_SHA256.match(pg["source_sha256"]):
            raise ManifestError("postgresql.source_sha256: expected 64 lowercase hex chars")
        _validate_artifact_map(
            data.get("artifacts"),
            "artifacts",
            lambda t: postgresql_pin.archive_name_for(version, t),
        )
        return data

    if kind == "odea-release":
        version = data.get("version")
        if not isinstance(version, str) or not RE_SEMVER.match(version):
            raise ManifestError(f"version: invalid semver {version!r}")
        if data.get("release_tag") != f"v{version}":
            raise ManifestError(f"release_tag: expected v{version!r}, got {data.get('release_tag')!r}")
        _validate_artifact_map(data.get("connectors"), "connectors", connector_filename)
        _validate_artifact_map(
            data.get("server_bundles"),
            "server_bundles",
            lambda t: server_bundle_filename(version, t),
        )
        pg = data.get("postgresql")
        if not isinstance(pg, dict):
            raise ManifestError("postgresql: object required")
        pg_ver = pg.get("version")
        pg_tag = pg.get("release_tag")
        if not isinstance(pg_ver, str) or not postgresql_pin.RE_PG17_VERSION.match(pg_ver):
            raise ManifestError(f"postgresql.version: invalid {pg_ver!r}")
        if not isinstance(pg_tag, str) or not postgresql_pin.RE_RELEASE_TAG.match(pg_tag):
            raise ManifestError(f"postgresql.release_tag: invalid {pg_tag!r}")
        if not pg_tag.startswith(f"postgresql-{pg_ver}-"):
            raise ManifestError(f"postgresql.release_tag {pg_tag!r} does not match {pg_ver!r}")
        pg_targets = pg.get("targets")
        if not isinstance(pg_targets, dict) or set(pg_targets.keys()) != set(TARGETS):
            raise ManifestError("postgresql.targets: must contain all 6 targets")
        for target in TARGETS:
            entry = pg_targets[target]
            if not isinstance(entry, dict):
                raise ManifestError(f"postgresql.targets.{target}: object required")
            exp_name = postgresql_pin.archive_name_for(pg_ver, target)
            if entry.get("filename") != exp_name:
                raise ManifestError(f"postgresql.targets.{target}.filename: expected {exp_name!r}")
            if not isinstance(entry.get("sha256"), str) or not RE_SHA256.match(entry["sha256"]):
                raise ManifestError(f"postgresql.targets.{target}.sha256: expected 64 lowercase hex chars")
        return data

    raise ManifestError(f"unknown manifest kind: {kind!r}")


def _collect_artifact_entry(dist_dir: Path, filename: str) -> dict[str, Any]:
    file_path = dist_dir / filename
    if not file_path.is_file():
        raise ManifestError(f"missing artifact in {dist_dir}: {filename}")
    size = file_path.stat().st_size
    if size <= 0:
        raise ManifestError(f"empty artifact in {dist_dir}: {filename}")
    return {"filename": filename, "sha256": sha256_of_file(file_path), "size": size}


def build_postgresql_manifest(
    pin_data: dict[str, Any],
    dist_dir: Path,
    public_key_raw: bytes,
    release_tag: str,
    *,
    published_at: str | None = None,
) -> tuple[dict[str, Any], list[tuple[str, str]]]:
    """Build a canonical postgresql manifest from built target archives in dist_dir."""
    pin = postgresql_pin.validate_pin(pin_data, require_published=False)
    if release_tag != pin["release_tag"]:
        raise ManifestError(f"release tag {release_tag!r} does not match pin {pin['release_tag']!r}")
    version = pin["version"]
    artifacts: dict[str, dict[str, Any]] = {}
    checksums: list[tuple[str, str]] = []
    for target in TARGETS:
        fname = postgresql_pin.archive_name_for(version, target)
        entry = _collect_artifact_entry(dist_dir, fname)
        artifacts[target] = entry
        checksums.append((entry["sha256"], fname))

    manifest: dict[str, Any] = {
        "artifacts": artifacts,
        "format": MANIFEST_FORMAT,
        "kind": "postgresql",
        "postgresql": {
            "source_sha256": pin["source"]["sha256"],
            "source_url": pin["source"]["url"],
            "version": version,
        },
        "published_at": published_at or time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
        "release_tag": release_tag,
        "signing": {
            "algorithm": "ed25519",
            "key_id": key_id_of(public_key_raw),
            "public_key": base64.b64encode(public_key_raw).decode("ascii"),
        },
    }
    return validate_manifest(manifest), checksums


def build_odea_release_manifest(
    pin_data: dict[str, Any],
    dist_dir: Path,
    public_key_raw: bytes,
    release_tag: str,
    *,
    published_at: str | None = None,
) -> tuple[dict[str, Any], list[tuple[str, str]]]:
    """Build a canonical odea-release manifest covering connectors, server bundles, and PG pins."""
    if not release_tag.startswith("v"):
        raise ManifestError(f"release_tag must start with 'v', got {release_tag!r}")
    version = release_tag[1:]
    if not RE_SEMVER.match(version):
        raise ManifestError(f"invalid release version {version!r}")
    pin = postgresql_pin.validate_pin(pin_data, require_published=True)

    connectors: dict[str, dict[str, Any]] = {}
    server_bundles: dict[str, dict[str, Any]] = {}
    checksums: list[tuple[str, str]] = []
    for target in TARGETS:
        conn_name = connector_filename(target)
        conn_entry = _collect_artifact_entry(dist_dir, conn_name)
        connectors[target] = conn_entry
        checksums.append((conn_entry["sha256"], conn_name))

        bundle_name = server_bundle_filename(version, target)
        bundle_entry = _collect_artifact_entry(dist_dir, bundle_name)
        server_bundles[target] = bundle_entry
        checksums.append((bundle_entry["sha256"], bundle_name))

    pg_targets = {
        target: {
            "filename": pin["targets"][target]["archive"],
            "sha256": pin["targets"][target]["sha256"],
        }
        for target in TARGETS
    }
    manifest: dict[str, Any] = {
        "connectors": connectors,
        "format": MANIFEST_FORMAT,
        "kind": "odea-release",
        "postgresql": {
            "release_tag": pin["release_tag"],
            "targets": pg_targets,
            "version": pin["version"],
        },
        "published_at": published_at or time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
        "release_tag": release_tag,
        "server_bundles": server_bundles,
        "signing": {
            "algorithm": "ed25519",
            "key_id": key_id_of(public_key_raw),
            "public_key": base64.b64encode(public_key_raw).decode("ascii"),
        },
        "version": version,
    }
    return validate_manifest(manifest), checksums


def verify_manifest_files(
    manifest_path: Path,
    sig_path: Path,
    dist_dir: Path,
    *,
    expected_public_key_raw: bytes,
    expected_tag: str = "",
    expected_kind: str = "",
) -> dict[str, Any]:
    """Verify detached Ed25519 signature, schema, key identity, and every artifact digest."""
    manifest_bytes = manifest_path.read_bytes()
    sig_b64 = sig_path.read_text(encoding="ascii").strip()
    if not verify_bytes(expected_public_key_raw, signed_payload(manifest_bytes), sig_b64):
        raise ManifestError("Ed25519 signature verification failed")

    try:
        parsed = json.loads(manifest_bytes.decode("utf-8"))
    except (UnicodeDecodeError, json.JSONDecodeError) as exc:
        raise ManifestError(f"manifest is not valid UTF-8 JSON: {exc}") from exc
    manifest = validate_manifest(parsed)

    if manifest_bytes != canonical_json_bytes(manifest):
        raise ManifestError("manifest JSON is not in canonical form")
    if manifest["signing"]["key_id"] != key_id_of(expected_public_key_raw):
        raise ManifestError("manifest signing key_id does not match expected public key")
    if decode_public_key_b64(manifest["signing"]["public_key"]) != expected_public_key_raw:
        raise ManifestError("manifest signing public_key does not match expected public key")
    if expected_kind and manifest["kind"] != expected_kind:
        raise ManifestError(f"expected manifest kind {expected_kind!r}, got {manifest['kind']!r}")
    if expected_tag and manifest["release_tag"] != expected_tag:
        raise ManifestError(f"expected release_tag {expected_tag!r}, got {manifest['release_tag']!r}")

    sections = (
        [manifest["artifacts"]]
        if manifest["kind"] == "postgresql"
        else [manifest["connectors"], manifest["server_bundles"]]
    )
    for section in sections:
        for target, entry in section.items():
            file_path = dist_dir / entry["filename"]
            if not file_path.is_file():
                raise ManifestError(f"{target}: missing file {file_path}")
            actual_size = file_path.stat().st_size
            if actual_size != entry["size"]:
                raise ManifestError(f"{target}: size mismatch ({actual_size} != {entry['size']})")
            actual_sha = sha256_of_file(file_path)
            if actual_sha != entry["sha256"]:
                raise ManifestError(f"{target}: sha256 mismatch ({actual_sha} != {entry['sha256']})")
    return manifest


def _collect_web_files(web_dir: Path) -> list[tuple[Path, str]]:
    if not web_dir.is_dir():
        raise ManifestError(f"web directory not found: {web_dir}")
    collected: list[tuple[Path, str]] = []
    for path in sorted(web_dir.rglob("*")):
        if not path.is_file():
            continue
        rel = path.relative_to(web_dir).as_posix()
        if path.name == ".DS_Store":
            continue
        collected.append((path, f"web/{rel}"))
    if not any(rel == "web/index.html" for _, rel in collected):
        raise ManifestError(f"web/index.html missing under {web_dir}")
    return collected


def pack_server_bundle(
    *,
    target: str,
    version: str,
    server_bin: Path,
    connector_bin: Path,
    web_dir: Path,
    license_file: Path,
    pin_file: Path,
    output_path: Path,
) -> Path:
    """Create a deterministic per-target server bundle archive (.tar.gz or .zip)."""
    if target not in TARGETS:
        raise ManifestError(f"unknown target: {target!r}")
    if not RE_SEMVER.match(version):
        raise ManifestError(f"invalid version: {version!r}")
    for label, path in (
        ("server binary", server_bin),
        ("connector binary", connector_bin),
        ("license", license_file),
        ("pin file", pin_file),
    ):
        if not path.is_file():
            raise ManifestError(f"missing {label}: {path}")
    postgresql_pin.validate_pin(json.loads(pin_file.read_text(encoding="utf-8")), require_published=False)

    is_windows = target.startswith("windows-")
    ext = ".exe" if is_windows else ""
    entries: list[tuple[Path, str, int]] = [
        (server_bin, f"odea-server{ext}", 0o755),
        (connector_bin, f"odea{ext}", 0o755),
        (license_file, "LICENSE", 0o644),
        (pin_file, "postgresql-pin.json", 0o644),
    ]
    for src_path, arcname in _collect_web_files(web_dir):
        entries.append((src_path, arcname, 0o644))
    entries.sort(key=lambda item: item[1])

    output_path.parent.mkdir(parents=True, exist_ok=True)
    if is_windows:
        with zipfile.ZipFile(output_path, "w", compression=zipfile.ZIP_DEFLATED) as zf:
            for src_path, arcname, mode in entries:
                info = zipfile.ZipInfo(arcname, date_time=(2023, 11, 14, 22, 13, 20))
                info.compress_type = zipfile.ZIP_DEFLATED
                info.external_attr = (mode & 0xFFFF) << 16
                zf.writestr(info, src_path.read_bytes())
    else:
        with output_path.open("wb") as raw_fh:
            with gzip.GzipFile(filename="", mode="wb", fileobj=raw_fh, mtime=FIXED_MTIME) as gz_fh:
                with tarfile.open(fileobj=gz_fh, mode="w", format=tarfile.PAX_FORMAT) as tf:
                    for src_path, arcname, mode in entries:
                        info = tarfile.TarInfo(name=arcname)
                        data = src_path.read_bytes()
                        info.size = len(data)
                        info.mode = mode
                        info.mtime = FIXED_MTIME
                        info.uid = 0
                        info.gid = 0
                        info.uname = ""
                        info.gname = ""
                        tf.addfile(info, io.BytesIO(data))
    return output_path


def _write_signed_outputs(
    manifest: dict[str, Any],
    checksums: list[tuple[str, str]],
    key_path: Path,
    public_raw: bytes,
    manifest_out: Path,
    sig_out: Path,
    sha256sums_out: Path | None,
) -> None:
    raw_bytes = canonical_json_bytes(manifest)
    sig_b64 = sign_bytes(key_path, signed_payload(raw_bytes))
    if not verify_bytes(public_raw, signed_payload(raw_bytes), sig_b64):
        raise ManifestError("self-check failed: freshly generated Ed25519 signature did not verify")
    manifest_out.parent.mkdir(parents=True, exist_ok=True)
    manifest_out.write_bytes(raw_bytes)
    sig_out.parent.mkdir(parents=True, exist_ok=True)
    sig_out.write_text(sig_b64 + "\n", encoding="ascii")
    if sha256sums_out is not None:
        sha256sums_out.parent.mkdir(parents=True, exist_ok=True)
        sha256sums_out.write_text(format_sha256sums(checksums), encoding="ascii")


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Build, sign, and verify Odea release manifests.")
    sub = parser.add_subparsers(dest="cmd", required=True)

    for cmd_name in ("build-postgresql", "build-release"):
        sp = sub.add_parser(cmd_name, help=f"generate and sign {cmd_name} manifest")
        sp.add_argument("--pin", type=Path, required=True)
        sp.add_argument("--dist", type=Path, required=True)
        sp.add_argument("--key", type=Path, required=True)
        sp.add_argument("--tag", required=True)
        sp.add_argument("--output-manifest", type=Path, required=True)
        sp.add_argument("--output-sig", type=Path, required=True)
        sp.add_argument("--output-sha256sums", type=Path, default=None)

    pv = sub.add_parser("verify", help="verify signed manifest and all artifacts")
    pv.add_argument("--manifest", type=Path, required=True)
    pv.add_argument("--sig", type=Path, required=True)
    pv.add_argument("--dist", type=Path, required=True)
    pv.add_argument("--public-key", default="")
    pv.add_argument("--key", type=Path, default=None)
    pv.add_argument("--expect-tag", default="")
    pv.add_argument("--expect-kind", default="")

    pp = sub.add_parser("pack-server-bundle", help="pack one target server bundle archive")
    pp.add_argument("--target", required=True)
    pp.add_argument("--version", required=True)
    pp.add_argument("--server-bin", type=Path, required=True)
    pp.add_argument("--connector-bin", type=Path, required=True)
    pp.add_argument("--web-dir", type=Path, required=True)
    pp.add_argument("--license", type=Path, required=True)
    pp.add_argument("--pin", type=Path, required=True)
    pp.add_argument("--output", type=Path, required=True)

    pk = sub.add_parser("public-key", help="print Ed25519 key_id and base64 public key")
    pk.add_argument("--key", type=Path, required=True)

    args = parser.parse_args(argv)
    try:
        if args.cmd == "public-key":
            pub_raw = public_raw_from_private_pem(args.key)
            print(f"key_id={key_id_of(pub_raw)}")
            print(f"public_key={base64.b64encode(pub_raw).decode('ascii')}")
            return 0

        if args.cmd in ("build-postgresql", "build-release"):
            pin_data = json.loads(args.pin.read_text(encoding="utf-8"))
            pub_raw = public_raw_from_private_pem(args.key)
            builder = build_postgresql_manifest if args.cmd == "build-postgresql" else build_odea_release_manifest
            manifest, checksums = builder(pin_data, args.dist, pub_raw, args.tag)
            _write_signed_outputs(
                manifest,
                checksums,
                args.key,
                pub_raw,
                args.output_manifest,
                args.output_sig,
                args.output_sha256sums,
            )
            print(f"Signed {manifest['kind']} manifest for {args.tag} (key {manifest['signing']['key_id']})")
            return 0

        if args.cmd == "verify":
            if args.public_key:
                pub_raw = decode_public_key_b64(args.public_key)
            elif args.key is not None:
                pub_raw = public_raw_from_private_pem(args.key)
            else:
                raise ManifestError("specify --public-key or --key")
            manifest = verify_manifest_files(
                args.manifest,
                args.sig,
                args.dist,
                expected_public_key_raw=pub_raw,
                expected_tag=args.expect_tag,
                expected_kind=args.expect_kind,
            )
            print(f"VERIFIED {manifest['kind']} manifest {manifest['release_tag']} (key {manifest['signing']['key_id']})")
            return 0

        if args.cmd == "pack-server-bundle":
            out = pack_server_bundle(
                target=args.target,
                version=args.version,
                server_bin=args.server_bin,
                connector_bin=args.connector_bin,
                web_dir=args.web_dir,
                license_file=args.license,
                pin_file=args.pin,
                output_path=args.output,
            )
            print(f"Packed {out} ({out.stat().st_size} bytes)")
            return 0
    except (ManifestError, postgresql_pin.PinError, OSError, json.JSONDecodeError) as exc:
        print(f"ERROR: {exc}", file=sys.stderr)
        return 1
    return 1


if __name__ == "__main__":
    raise SystemExit(main())
