#!/usr/bin/env python3
"""Targeted tests for deploy/install.sh and cross-script key parity."""

from __future__ import annotations

import base64
import functools
import hashlib
import http.server
import json
import os
import platform
import re
import shutil
import socketserver
import stat
import subprocess
import sys
import tempfile
import threading
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent.parent
INSTALL_SH = ROOT / "deploy" / "install.sh"
INSTALL_PS1 = ROOT / "deploy" / "install.ps1"
RELEASE_KEY_GO = ROOT / "connector" / "internal" / "localserver" / "release_key.go"
PIN_PATH = ROOT / "deploy" / "postgresql-pin.json"

sys.path.insert(0, str(ROOT / "tools"))
import postgresql_pin  # noqa: E402
import release_manifest  # noqa: E402


def _host_target() -> str:
    sys_name = platform.system().lower()
    if sys_name not in ("linux", "darwin"):
        raise unittest.SkipTest(f"unsupported host OS {sys_name} for install.sh tests")
    mach = platform.machine().lower()
    arch = "amd64" if mach in ("x86_64", "amd64") else "arm64" if mach in ("aarch64", "arm64") else mach
    return f"{sys_name}-{arch}"


def _generate_ephemeral_key(path: Path) -> tuple[bytes, str, str]:
    subprocess.run(
        ["openssl", "genpkey", "-algorithm", "ed25519", "-out", str(path)],
        check=True,
        capture_output=True,
    )
    os.chmod(path, 0o600)
    pub_raw = release_manifest.public_raw_from_private_pem(path)
    pub_b64 = base64.b64encode(pub_raw).decode("ascii")
    kid = release_manifest.key_id_of(pub_raw)
    return pub_raw, pub_b64, kid


def _patch_install_sh_key(dest: Path, pub_b64: str, kid: str) -> Path:
    src = INSTALL_SH.read_text(encoding="utf-8")
    patched = re.sub(
        r"^ODEA_RELEASE_PUBLIC_KEY='[^']+'$",
        f"ODEA_RELEASE_PUBLIC_KEY='{pub_b64}'",
        src,
        count=1,
        flags=re.MULTILINE,
    )
    patched = re.sub(
        r"^ODEA_RELEASE_KEY_ID='[^']+'$",
        f"ODEA_RELEASE_KEY_ID='{kid}'",
        patched,
        count=1,
        flags=re.MULTILINE,
    )
    assert patched != src
    dest.write_text(patched, encoding="utf-8")
    os.chmod(dest, 0o755)
    return dest


class _CountingHandler(http.server.SimpleHTTPRequestHandler):
    def do_GET(self) -> None:
        self.server.request_paths.append(self.path)  # type: ignore[attr-defined]
        super().do_GET()

    def log_message(self, format: str, *args: object) -> None:
        return


class _LocalFeedServer:
    def __init__(self, directory: Path) -> None:
        self.directory = directory
        handler = functools.partial(_CountingHandler, directory=str(directory))
        self.httpd = socketserver.TCPServer(("127.0.0.1", 0), handler)
        self.httpd.request_paths = []  # type: ignore[attr-defined]
        self.port = self.httpd.server_address[1]
        self.thread = threading.Thread(target=self.httpd.serve_forever, daemon=True)

    @property
    def base_url(self) -> str:
        return f"http://127.0.0.1:{self.port}"

    @property
    def requests(self) -> list[str]:
        return list(self.httpd.request_paths)  # type: ignore[attr-defined]

    def __enter__(self) -> _LocalFeedServer:
        self.thread.start()
        return self

    def __exit__(self, *args: object) -> None:
        self.httpd.shutdown()
        self.httpd.server_close()
        self.thread.join(timeout=5)


def _write_executable(path: Path, body: str) -> None:
    path.write_text(body, encoding="utf-8")
    os.chmod(path, 0o755)


def _build_signed_feed(
    tmp: Path,
    target: str,
    connector_payload: bytes,
    version: str = "1.6.0-test.1",
) -> tuple[Path, str, str]:
    key_path = tmp / "ephemeral.pem"
    _, pub_b64, kid = _generate_ephemeral_key(key_path)

    tag = f"v{version}"
    feed = tmp / "feed"
    rel_dir = feed / "download" / tag
    latest_dir = feed / "latest" / "download"
    rel_dir.mkdir(parents=True)
    latest_dir.mkdir(parents=True)

    for idx, tgt in enumerate(release_manifest.TARGETS):
        cname = release_manifest.connector_filename(tgt)
        bname = release_manifest.server_bundle_filename(version, tgt)
        if tgt == target:
            (rel_dir / cname).write_bytes(connector_payload)
        else:
            (rel_dir / cname).write_bytes(f"placeholder-conn-{idx}".encode("utf-8"))
        (rel_dir / bname).write_bytes(f"placeholder-bundle-{idx}".encode("utf-8"))

    pin_data = json.loads(PIN_PATH.read_text(encoding="utf-8"))
    for idx, tgt in enumerate(postgresql_pin.TARGETS):
        if not pin_data["targets"][tgt]["sha256"]:
            pin_data["targets"][tgt]["sha256"] = f"{idx:x}" * 64
    pin_copy = tmp / "pin.json"
    pin_copy.write_text(json.dumps(pin_data), encoding="utf-8")

    manifest_path = rel_dir / "release-manifest.json"
    sig_path = rel_dir / "release-manifest.json.sig"
    rc = release_manifest.main(
        [
            "build-release",
            "--pin",
            str(pin_copy),
            "--dist",
            str(rel_dir),
            "--key",
            str(key_path),
            "--tag",
            tag,
            "--output-manifest",
            str(manifest_path),
            "--output-sig",
            str(sig_path),
        ]
    )
    assert rc == 0
    shutil.copy2(manifest_path, latest_dir / "release-manifest.json")
    shutil.copy2(sig_path, latest_dir / "release-manifest.json.sig")
    return feed, pub_b64, kid


def _sourceable_install_sh(tmp: Path) -> Path:
    src = INSTALL_SH.read_text(encoding="utf-8")
    assert src.rstrip().endswith('main "$@"')
    body = src.rstrip()[: -len('main "$@"')]
    lib = tmp / "install_lib.sh"
    lib.write_text(body + "\n", encoding="utf-8")
    return lib


class InstallScriptsTest(unittest.TestCase):
    def test_release_key_parity_across_go_sh_and_ps1(self) -> None:
        go_text = RELEASE_KEY_GO.read_text(encoding="utf-8")
        sh_text = INSTALL_SH.read_text(encoding="utf-8")
        ps1_text = INSTALL_PS1.read_text(encoding="utf-8")

        go_pub = re.search(r'ReleaseSigningPublicKey\s*=\s*"([^"]+)"', go_text)
        go_dom = re.search(r'ReleaseSignatureDomain\s*=\s*"([^"]+)"', go_text)
        sh_pub = re.search(r"^ODEA_RELEASE_PUBLIC_KEY='([^']+)'$", sh_text, re.MULTILINE)
        sh_kid = re.search(r"^ODEA_RELEASE_KEY_ID='([^']+)'$", sh_text, re.MULTILINE)
        sh_dom = re.search(r"^ODEA_RELEASE_DOMAIN='([^']+)'$", sh_text, re.MULTILINE)
        ps1_pub = re.search(r"\$ReleasePublicKey\s*=\s*'([^']+)'", ps1_text)
        ps1_kid = re.search(r"\$ReleaseKeyId\s*=\s*'([^']+)'", ps1_text)
        ps1_dom = re.search(r'\$ReleaseDomain\s*=\s*"([^"]+)"', ps1_text)

        self.assertIsNotNone(go_pub)
        self.assertIsNotNone(go_dom)
        self.assertIsNotNone(sh_pub)
        self.assertIsNotNone(sh_kid)
        self.assertIsNotNone(sh_dom)
        self.assertIsNotNone(ps1_pub)
        self.assertIsNotNone(ps1_kid)
        self.assertIsNotNone(ps1_dom)

        pub_b64 = go_pub.group(1)  # type: ignore[union-attr]
        expected_kid = hashlib.sha256(base64.b64decode(pub_b64)).hexdigest()[:16]

        self.assertEqual(sh_pub.group(1), pub_b64)  # type: ignore[union-attr]
        self.assertEqual(ps1_pub.group(1), pub_b64)  # type: ignore[union-attr]
        self.assertEqual(sh_kid.group(1), expected_kid)  # type: ignore[union-attr]
        self.assertEqual(ps1_kid.group(1), expected_kid)  # type: ignore[union-attr]
        self.assertEqual(go_dom.group(1), r"odea-release-manifest-v1\n")  # type: ignore[union-attr]
        self.assertEqual(sh_dom.group(1), "odea-release-manifest-v1")  # type: ignore[union-attr]
        self.assertEqual(ps1_dom.group(1), "odea-release-manifest-v1`n")  # type: ignore[union-attr]

    def test_shell_scripts_pass_syntax_checks(self) -> None:
        for shell in ("sh", "dash", "bash"):
            if shutil.which(shell) is None:
                continue
            proc = subprocess.run([shell, "-n", str(INSTALL_SH)], capture_output=True, text=True, check=False)
            self.assertEqual(proc.returncode, 0, f"{shell} -n install.sh failed: {proc.stderr}")
        if shutil.which("bash") is not None:
            vibe = ROOT / "tests" / "contract" / "fake-tool" / "vibe"
            proc = subprocess.run(["bash", "-n", str(vibe)], capture_output=True, text=True, check=False)
            self.assertEqual(proc.returncode, 0, f"bash -n fake-tool/vibe failed: {proc.stderr}")

    def test_url_and_option_refusals_make_zero_requests_and_zero_writes(self) -> None:
        cases = [
            (["--release-url", "http://example.com/releases"], "must use https://"),
            (["--release-url", "http://127.0.0.1.evil.com/releases"], "must use https://"),
            (["--release-url", "http://localhost.evil.com/releases"], "must use https://"),
            (["--release-url", "http://127.0.0.2/releases"], "must use https://"),
            (["--release-url", "http://[::1]:evil]:80"], "invalid port"),
            (["--release-url", "http://[::1]:"], "invalid port"),
            (["--release-url", "http://[::1]evil/releases"], "invalid host"),
            (["--release-url", "http://[[::1]]:80/releases"], "invalid host"),
            (["--release-url", "https://user:pass@github.com/human-in-command/odea/releases"], "credentials"),
            (["--release-url", "file:///etc/passwd"], "unsupported scheme"),
            (["--release-url", "https://github.com/human-in-command/odea/releases?foo=bar"], "query or fragment"),
            (["--release-url", "https://github.com/human-in-command/odea/releases\nnewline"], "whitespace or control"),
            (["--release-url", "https://github.com/human-in-command/odea/releases\rnewline"], "whitespace or control"),
            (["--port", "0"], "invalid port"),
            (["--port", "70000"], "invalid port"),
            (["--port", "abc"], "invalid port"),
            (["--version", "../1.6.0"], "invalid version"),
            (["--version", "1.6.0\n/../../evil"], "invalid version"),
            (["--version", "1.6.0\r"], "invalid version"),
            (["--unknown-flag"], "unknown option"),
        ]
        with tempfile.TemporaryDirectory() as tmpdir:
            tmp = Path(tmpdir)
            home = tmp / "home"
            home.mkdir()
            subtmp = tmp / "subtmp"
            subtmp.mkdir()
            mock_bin = tmp / "mockbin"
            mock_bin.mkdir()
            curl_marker = tmp / "curl.called"
            _write_executable(
                mock_bin / "curl",
                f'#!/bin/sh\necho CALLED > "{curl_marker}"\nexit 99\n',
            )
            for args, expect_err in cases:
                with self.subTest(args=args):
                    env = os.environ.copy()
                    env["HOME"] = str(home)
                    env["TMPDIR"] = str(subtmp)
                    env["PATH"] = f"{mock_bin}:{env['PATH']}"
                    proc = subprocess.run(
                        ["sh", str(INSTALL_SH), *args],
                        env=env,
                        capture_output=True,
                        text=True,
                        check=False,
                    )
                    self.assertNotEqual(proc.returncode, 0, f"expected refusal for {args}")
                    self.assertIn(expect_err, proc.stderr, f"unexpected stderr for {args}: {proc.stderr}")
                    self.assertFalse(curl_marker.exists(), f"curl was invoked for refused args {args}")
                    self.assertEqual(list(home.iterdir()), [], f"files written in HOME for {args}")
                    self.assertEqual(list(subtmp.iterdir()), [], f"temp files left for {args}")

    def test_floor_refusals_happen_before_network_and_write_zero_files(self) -> None:
        scenarios = [
            (
                "unknown-os",
                {"uname": '#!/bin/sh\n[ "$1" = "-s" ] && echo FreeBSD || echo amd64\n'},
                "not supported",
            ),
            (
                "linux-32bit",
                {"uname": '#!/bin/sh\ncase "$1" in -s) echo Linux;; -m) echo i686;; -r) echo 6.1.0;; esac\n'},
                "64-bit Linux",
            ),
            *(
                [
                    (
                        "linux-wsl1",
                        {
                            "uname": '#!/bin/sh\ncase "$1" in -s) echo Linux;; -m) echo x86_64;; -r) echo 4.4.0-19041-Microsoft;; esac\n',
                            "cat": '#!/bin/sh\nif [ "$1" = "/proc/version" ]; then echo "Linux version 4.4.0-19041-Microsoft (Microsoft@Microsoft.com)"; else exec /bin/cat "$@"; fi\n',
                        },
                        "WSL 1",
                    )
                ]
                if os.path.exists("/proc/version")
                else []
            ),
            (
                "linux-old-kernel",
                {
                    "uname": '#!/bin/sh\ncase "$1" in -s) echo Linux;; -m) echo x86_64;; -r) echo 3.1.10;; esac\n',
                    "cat": '#!/bin/sh\nif [ "$1" = "/proc/version" ]; then echo "Linux version 3.1.10"; else exec /bin/cat "$@"; fi\n',
                },
                "kernel 3.2",
            ),
            (
                "linux-musl",
                {
                    "uname": '#!/bin/sh\ncase "$1" in -s) echo Linux;; -m) echo x86_64;; -r) echo 6.6.0;; esac\n',
                    "cat": '#!/bin/sh\nif [ "$1" = "/proc/version" ]; then echo "Linux version 6.6.0"; else exec /bin/cat "$@"; fi\n',
                    "getconf": "#!/bin/sh\nexit 1\n",
                    "ldd": "#!/bin/sh\necho 'musl libc (x86_64)' >&2\nexit 1\n",
                },
                "musl",
            ),
            (
                "linux-glibc-2.17",
                {
                    "uname": '#!/bin/sh\ncase "$1" in -s) echo Linux;; -m) echo x86_64;; -r) echo 5.15.0;; esac\n',
                    "cat": '#!/bin/sh\nif [ "$1" = "/proc/version" ]; then echo "Linux version 5.15.0"; else exec /bin/cat "$@"; fi\n',
                    "getconf": "#!/bin/sh\necho 'glibc 2.17'\n",
                },
                "glibc 2.17",
            ),
            (
                "linux-glibc-2.27",
                {
                    "uname": '#!/bin/sh\ncase "$1" in -s) echo Linux;; -m) echo aarch64;; -r) echo 5.4.0;; esac\n',
                    "cat": '#!/bin/sh\nif [ "$1" = "/proc/version" ]; then echo "Linux version 5.4.0"; else exec /bin/cat "$@"; fi\n',
                    "getconf": "#!/bin/sh\necho 'glibc 2.27'\n",
                },
                "glibc 2.27",
            ),
            (
                "linux-missing-glibc",
                {
                    "uname": '#!/bin/sh\ncase "$1" in -s) echo Linux;; -m) echo x86_64;; -r) echo 6.6.0;; esac\n',
                    "cat": '#!/bin/sh\nif [ "$1" = "/proc/version" ]; then echo "Linux version 6.6.0"; else exec /bin/cat "$@"; fi\n',
                    "getconf": "#!/bin/sh\nexit 1\n",
                    "ldd": "#!/bin/sh\nexit 1\n",
                },
                "Could not detect a compatible glibc",
            ),
            (
                "macos-12",
                {
                    "uname": '#!/bin/sh\ncase "$1" in -s) echo Darwin;; -m) echo arm64;; esac\n',
                    "sw_vers": "#!/bin/sh\necho 12.7.5\n",
                },
                "macOS 12.7.5",
            ),
            (
                "macos-bad-arch",
                {
                    "uname": '#!/bin/sh\ncase "$1" in -s) echo Darwin;; -m) echo ppc64;; esac\n',
                    "sw_vers": "#!/bin/sh\necho 14.5\n",
                },
                "unsupported architecture",
            ),
        ]

        with tempfile.TemporaryDirectory() as tmpdir:
            tmp = Path(tmpdir)
            empty_feed = tmp / "feed"
            empty_feed.mkdir()
            with _LocalFeedServer(empty_feed) as srv:
                for name, mocks, expect_substr in scenarios:
                    with self.subTest(case=name):
                        case_dir = tmp / name
                        mock_bin = case_dir / "mockbin"
                        home = case_dir / "home"
                        subtmp = case_dir / "subtmp"
                        mock_bin.mkdir(parents=True)
                        home.mkdir()
                        subtmp.mkdir()
                        for cmd_name, script in mocks.items():
                            _write_executable(mock_bin / cmd_name, script)

                        env = os.environ.copy()
                        env["HOME"] = str(home)
                        env["TMPDIR"] = str(subtmp)
                        env["PATH"] = f"{mock_bin}:{env['PATH']}"
                        proc = subprocess.run(
                            ["sh", str(INSTALL_SH), "--release-url", srv.base_url],
                            env=env,
                            capture_output=True,
                            text=True,
                            check=False,
                        )
                        self.assertNotEqual(proc.returncode, 0, f"{name} unexpectedly succeeded")
                        self.assertIn(expect_substr, proc.stderr, f"{name} stderr: {proc.stderr}")
                        self.assertIn("Nothing was installed.", proc.stderr)
                        self.assertEqual(srv.requests, [], f"{name} contacted network before floor check!")
                        self.assertEqual(list(home.iterdir()), [], f"{name} wrote to HOME")
                        self.assertEqual(list(subtmp.iterdir()), [], f"{name} wrote to TMPDIR")

    def test_awk_json_parser_handles_compact_indented_permuted_and_section_isolation(self) -> None:
        with tempfile.TemporaryDirectory() as tmpdir:
            tmp = Path(tmpdir)
            lib = _sourceable_install_sh(tmp)

            conn_sha = "1" * 64
            bundle_sha = "2" * 64
            pg_sha = "3" * 64
            base_doc = {
                "server_bundles": {
                    "linux-amd64": {
                        "filename": "odea-server-1.6.0-linux-amd64.tar.gz",
                        "sha256": bundle_sha,
                        "size": 999999,
                    }
                },
                "postgresql": {
                    "version": "17.12",
                    "release_tag": "postgresql-17.12-1",
                    "targets": {
                        "linux-amd64": {
                            "filename": "odea-pg-17.12-linux-amd64.tar.gz",
                            "sha256": pg_sha,
                        }
                    },
                },
                "signing": {
                    "public_key": "M+drvXte439vtWOA5+cJI9G4jmqjSM9ofR5rA72roe8=",
                    "key_id": "7529e1c251589eaa",
                    "algorithm": "ed25519",
                },
                "connectors": {
                    "darwin-arm64": {"filename": "odea-darwin-arm64", "sha256": "4" * 64, "size": 500},
                    "linux-amd64": {"filename": "odea-linux-amd64", "sha256": conn_sha, "size": 12345},
                },
                "release_tag": "v1.6.0",
                "version": "1.6.0",
                "kind": "odea-release",
                "format": 1,
            }

            variants = {
                "indented_permuted": json.dumps(base_doc, indent=2),
                "compact_single_line": json.dumps(base_doc, separators=(",", ":")),
                "sorted_canonical": json.dumps(base_doc, sort_keys=True, indent=2) + "\n",
            }
            for label, payload in variants.items():
                with self.subTest(variant=label):
                    mf = tmp / f"{label}.json"
                    mf.write_text(payload, encoding="utf-8")
                    proc = subprocess.run(
                        ["sh", "-c", f'. "{lib}"; parse_release_manifest "{mf}" linux-amd64'],
                        capture_output=True,
                        text=True,
                        check=False,
                    )
                    self.assertEqual(proc.returncode, 0, f"{label} stderr: {proc.stderr}")
                    parsed = dict(line.split("=", 1) for line in proc.stdout.strip().splitlines())
                    self.assertEqual(parsed["MANIFEST_FORMAT"], "1")
                    self.assertEqual(parsed["MANIFEST_KIND"], "odea-release")
                    self.assertEqual(parsed["MANIFEST_VERSION"], "1.6.0")
                    self.assertEqual(parsed["MANIFEST_RELEASE_TAG"], "v1.6.0")
                    self.assertEqual(parsed["MANIFEST_BIN_FILENAME"], "odea-linux-amd64")
                    self.assertEqual(parsed["MANIFEST_BIN_SHA256"], conn_sha)
                    self.assertEqual(parsed["MANIFEST_BIN_SIZE"], "12345")

            bad_docs = {
                "bool_format": json.dumps({**base_doc, "format": True}),
                "string_size": json.dumps(
                    {
                        **base_doc,
                        "connectors": {
                            "linux-amd64": {"filename": "odea-linux-amd64", "sha256": conn_sha, "size": "12345"}
                        },
                    }
                ),
                "trailing_garbage": json.dumps(base_doc) + " trailing",
                "duplicate_key": '{"format":1,"format":2}',
            }
            for label, payload in bad_docs.items():
                with self.subTest(bad=label):
                    mf = tmp / f"bad_{label}.json"
                    mf.write_text(payload, encoding="utf-8")
                    proc = subprocess.run(
                        ["sh", "-c", f'. "{lib}"; parse_release_manifest "{mf}" linux-amd64'],
                        capture_output=True,
                        text=True,
                        check=False,
                    )
                    self.assertNotEqual(proc.returncode, 0, f"{label} unexpectedly accepted")

    def test_ed25519_verifiers_rfc8032_and_canonical_rejections(self) -> None:
        pub1 = bytes.fromhex("d75a980182b10ab7d54bfed3c964073a0ee172f3daa62325af021a68f707511a")
        sig1 = bytes.fromhex(
            "e5564300c360ac729086e2cc806e828a84877f1eb8e5d974d873e06522490155"
            "5fb8821590a33bacc61e39701cf9b46bd25bf5f0595bbe24655141438e7a100b"
        )
        pub2 = bytes.fromhex("3d4017c3e843895a92b70aa74d1b7ebc9c982ccf2ec4968cc0cd55f12af4660c")
        sig2 = bytes.fromhex(
            "92a009a9f0d4cab8720e820b5f642540a2b27b5416503f8fb3762223ebdb69da"
            "085ac1e43e15996e458f3613d0f11d8c387b2eaeb4302aeeb00d291612bb0c00"
        )
        pub3 = bytes.fromhex("fc51cd8e6218a1a38da47ed00230f0580816ed13ba3303ac5deb911548908025")
        sig3 = bytes.fromhex(
            "6291d657deec24024827e69c3abe01a30ce548a284743a445e3680d7db5ac3ac"
            "18ff9b538d16f290ae67f760984dc6594a7c15e9716ed28dc027beceea1ec40a"
        )
        order_l = (1 << 252) + 27742317777372353535851937790883648493
        prime_p = (1 << 255) - 19
        s2_int = int.from_bytes(sig2[32:], "little")
        sig2_noncanon_s = sig2[:32] + (s2_int + order_l).to_bytes(32, "little")
        sig2_bad = sig2[:-1] + bytes([sig2[-1] ^ 1])
        pub_noncanon_y = prime_p.to_bytes(32, "little")
        pub_zero_neg = (1 | (1 << 255)).to_bytes(32, "little")

        vectors = [
            ("rfc8032_vec2", pub2, b"\x72", sig2, True),
            ("rfc8032_vec3", pub3, b"\xaf\x82", sig3, True),
            ("wrong_msg", pub2, b"\x73", sig2, False),
            ("tampered_sig", pub2, b"\x72", sig2_bad, False),
            ("noncanon_s", pub2, b"\x72", sig2_noncanon_s, False),
            ("noncanon_y", pub_noncanon_y, b"\x72", sig2, False),
            ("zero_neg_sign", pub_zero_neg, b"\x72", sig2, False),
        ]

        with tempfile.TemporaryDirectory() as tmpdir:
            tmp = Path(tmpdir)
            lib = _sourceable_install_sh(tmp)
            work = tmp / "work"
            work.mkdir()

            verifiers: list[str] = []
            if shutil.which("openssl") is not None:
                pprobe = tmp / "probe.pub"
                mprobe = tmp / "probe.msg"
                sprobe = tmp / "probe.sig"
                pprobe.write_bytes(pub2)
                mprobe.write_bytes(b"\x72")
                sprobe.write_bytes(sig2)
                probe_cmd = (
                    f'. "{lib}"; ODEA_TMP_DIR="{work}"; detect_b64_decoder; '
                    f'verify_ed25519_openssl "{pprobe}" "{mprobe}" "{sprobe}"'
                )
                probe = subprocess.run(["sh", "-c", probe_cmd], capture_output=True, text=True, check=False)
                if probe.returncode == 0:
                    verifiers.append("openssl")
            if shutil.which("bc") is not None:
                verifiers.append("bc")
            if shutil.which("python3") is not None:
                verifiers.append("python")
            self.assertTrue(len(verifiers) >= 1, "no Ed25519 verifier available in test environment")

            for verifier in verifiers:
                case_list = list(vectors)
                if verifier != "openssl":
                    case_list.insert(0, ("rfc8032_vec1_empty", pub1, b"", sig1, True))
                for label, pub, msg, sig, want in case_list:
                    with self.subTest(verifier=verifier, case=label):
                        pfile = tmp / "pub.bin"
                        mfile = tmp / "msg.bin"
                        sfile = tmp / "sig.bin"
                        pfile.write_bytes(pub)
                        mfile.write_bytes(msg)
                        sfile.write_bytes(sig)
                        cmd = (
                            f'. "{lib}"; ODEA_TMP_DIR="{work}"; detect_b64_decoder; '
                            f'verify_ed25519_{verifier} "{pfile}" "{mfile}" "{sfile}"'
                        )
                        proc = subprocess.run(["sh", "-c", cmd], capture_output=True, text=True, check=False)
                        if want:
                            self.assertEqual(proc.returncode, 0, f"{verifier}/{label} failed: {proc.stderr}")
                        else:
                            self.assertNotEqual(proc.returncode, 0, f"{verifier}/{label} accepted invalid input!")

    def test_crypto_refusals_fail_closed_with_zero_home_writes(self) -> None:
        target = _host_target()
        with tempfile.TemporaryDirectory() as tmpdir:
            tmp = Path(tmpdir)
            mock_odea = b"#!/bin/sh\necho SHOULD_NEVER_RUN >&2\nexit 99\n"
            feed, pub_b64, kid = _build_signed_feed(tmp, target, mock_odea)
            patched_sh = _patch_install_sh_key(tmp / "install-ephemeral.sh", pub_b64, kid)

            with _LocalFeedServer(feed) as srv:
                home = tmp / "home-shipped"
                home.mkdir()
                env = os.environ.copy()
                env["HOME"] = str(home)
                env["ODEA_NO_OPEN"] = "1"
                proc = subprocess.run(
                    ["sh", str(INSTALL_SH), "--release-url", srv.base_url],
                    env=env,
                    capture_output=True,
                    text=True,
                    check=False,
                )
                self.assertNotEqual(proc.returncode, 0)
                self.assertIn("signature verification failed", proc.stderr)
                self.assertEqual(list(home.iterdir()), [])

                rel_dir = feed / "download" / "v1.6.0-test.1"
                latest_dir = feed / "latest" / "download"
                orig_manifest = (latest_dir / "release-manifest.json").read_bytes()
                orig_sig = (latest_dir / "release-manifest.json.sig").read_bytes()
                bin_path = rel_dir / f"odea-{target}"
                orig_bin = bin_path.read_bytes()

                def run_expect_fail(label: str, extra_args: list[str] | None = None) -> str:
                    h = tmp / f"home-{label}"
                    h.mkdir()
                    e = os.environ.copy()
                    e["HOME"] = str(h)
                    e["ODEA_NO_OPEN"] = "1"
                    p = subprocess.run(
                        ["sh", str(patched_sh), "--release-url", srv.base_url, *(extra_args or [])],
                        env=e,
                        capture_output=True,
                        text=True,
                        check=False,
                    )
                    self.assertNotEqual(p.returncode, 0, f"{label} unexpectedly succeeded")
                    self.assertNotIn("SHOULD_NEVER_RUN", p.stderr)
                    self.assertEqual(list(h.iterdir()), [], f"{label} wrote files to HOME")
                    return p.stderr

                try:
                    (latest_dir / "release-manifest.json").write_bytes(
                        orig_manifest.replace(b"1.6.0-test.1", b"1.6.0-test.2", 1)
                    )
                    self.assertIn("signature verification failed", run_expect_fail("tampered-manifest"))
                finally:
                    (latest_dir / "release-manifest.json").write_bytes(orig_manifest)

                try:
                    raw_sig = bytearray(base64.b64decode(orig_sig.strip()))
                    raw_sig[-1] ^= 0x01
                    (latest_dir / "release-manifest.json.sig").write_text(
                        base64.b64encode(bytes(raw_sig)).decode("ascii") + "\n", encoding="ascii"
                    )
                    self.assertIn("signature verification failed", run_expect_fail("forged-sig"))
                finally:
                    (latest_dir / "release-manifest.json.sig").write_bytes(orig_sig)

                try:
                    (latest_dir / "release-manifest.json.sig").write_text("not-valid-base64!!!\n", encoding="ascii")
                    self.assertIn("invalid detached Ed25519 signature", run_expect_fail("bad-b64-sig"))
                finally:
                    (latest_dir / "release-manifest.json.sig").write_bytes(orig_sig)

                try:
                    corrupted = bytearray(orig_bin)
                    corrupted[0] ^= 0xFF
                    bin_path.write_bytes(bytes(corrupted))
                    self.assertIn("SHA-256 mismatch", run_expect_fail("bad-sha256"))
                finally:
                    bin_path.write_bytes(orig_bin)

                try:
                    bin_path.write_bytes(orig_bin[:-3])
                    self.assertIn("size mismatch", run_expect_fail("truncated-bin"))
                finally:
                    bin_path.write_bytes(orig_bin)

                try:
                    bin_path.write_bytes(orig_bin + b"extra-bytes")
                    self.assertIn("failed to download", run_expect_fail("oversized-bin"))
                finally:
                    bin_path.write_bytes(orig_bin)

    def test_end_to_end_install_across_verifiers_and_browser_guards(self) -> None:
        target = _host_target()
        with tempfile.TemporaryDirectory() as tmpdir:
            tmp = Path(tmpdir)
            mock_odea = (
                "#!/bin/sh\n"
                'printf "%s\\n" "$*" > "$HOME/odea-invoked.args"\n'
                'exit "${MOCK_ODEA_EXIT:-0}"\n'
            ).encode("utf-8")
            feed, pub_b64, kid = _build_signed_feed(tmp, target, mock_odea)
            patched_sh = _patch_install_sh_key(tmp / "install-ephemeral.sh", pub_b64, kid)
            script_bytes = patched_sh.read_bytes()

            real_openssl = shutil.which("openssl")
            self.assertIsNotNone(real_openssl)

            modes: list[tuple[str, dict[str, str]]] = [("openssl", {})]
            if shutil.which("bc") is not None:
                libressl_shim = (
                    "#!/bin/sh\n"
                    'if [ "${1:-}" = "pkeyutl" ]; then exit 1; fi\n'
                    f'exec "{real_openssl}" "$@"\n'
                )
                modes.append(("bc", {"openssl": libressl_shim}))
            if shutil.which("python3") is not None:
                libressl_shim = (
                    "#!/bin/sh\n"
                    'if [ "${1:-}" = "pkeyutl" ]; then exit 1; fi\n'
                    f'exec "{real_openssl}" "$@"\n'
                )
                modes.append(("python3", {"openssl": libressl_shim, "bc": "#!/bin/sh\nexit 127\n"}))

            with _LocalFeedServer(feed) as srv:
                for mode_name, shims in modes:
                    with self.subTest(verifier_mode=mode_name):
                        case_dir = tmp / f"ok-{mode_name}"
                        home = case_dir / "home"
                        shim_dir = case_dir / "shims"
                        home.mkdir(parents=True)
                        shim_dir.mkdir(parents=True)

                        (home / ".odea").mkdir(mode=0o700)
                        (home / ".odea" / "config.json").write_text('{"url":"https://keep.example"}\n', encoding="utf-8")
                        (home / ".odea" / "token").write_text("keep-existing-token\n", encoding="utf-8")

                        browser_marker = case_dir / "browser.opened"
                        for opener in ("xdg-open", "open"):
                            _write_executable(
                                shim_dir / opener,
                                f'#!/bin/sh\nprintf "%s\\n" "$1" > "{browser_marker}"\n',
                            )
                        for name, body in shims.items():
                            _write_executable(shim_dir / name, body)

                        env = os.environ.copy()
                        env["HOME"] = str(home)
                        env["PATH"] = f"{shim_dir}:{env['PATH']}"
                        env["ODEA_RELEASE_URL"] = srv.base_url
                        env["ODEA_PORT"] = "17820"
                        env["ODEA_NO_OPEN"] = "1"
                        env["ODEA_NO_SERVICE"] = "1"
                        env.pop("CI", None)
                        env.pop("SSH_CONNECTION", None)
                        env.pop("SSH_TTY", None)

                        proc = subprocess.run(
                            ["sh"],
                            input=script_bytes,
                            env=env,
                            capture_output=True,
                            check=False,
                        )
                        self.assertEqual(proc.returncode, 0, f"{mode_name} stderr: {proc.stderr.decode()}")

                        installed = home / ".odea" / "bin" / "odea"
                        self.assertTrue(installed.is_file())
                        self.assertEqual(stat.S_IMODE((home / ".odea").stat().st_mode), 0o700)
                        self.assertEqual(stat.S_IMODE(installed.stat().st_mode), 0o755)
                        symlink = home / ".local" / "bin" / "odea"
                        self.assertTrue(symlink.is_symlink())
                        self.assertEqual(os.readlink(symlink), str(installed))

                        self.assertEqual(
                            (home / ".odea" / "config.json").read_text(encoding="utf-8"),
                            '{"url":"https://keep.example"}\n',
                        )
                        self.assertEqual(
                            (home / ".odea" / "token").read_text(encoding="utf-8"),
                            "keep-existing-token\n",
                        )

                        got_args = (home / "odea-invoked.args").read_text(encoding="utf-8").strip()
                        self.assertEqual(
                            got_args,
                            f"server install --port 17820 --version v1.6.0-test.1 --release-url {srv.base_url} --no-service",
                        )
                        self.assertFalse(browser_marker.exists(), "browser opened despite ODEA_NO_OPEN=1")

                interactive_dir = tmp / "interactive-open"
                home = interactive_dir / "home"
                shim_dir = interactive_dir / "shims"
                home.mkdir(parents=True)
                shim_dir.mkdir(parents=True)
                browser_marker = interactive_dir / "browser.opened"
                for opener in ("xdg-open", "open"):
                    _write_executable(
                        shim_dir / opener,
                        f'#!/bin/sh\nprintf "%s\\n" "$1" > "{browser_marker}"\n',
                    )
                env = os.environ.copy()
                env["HOME"] = str(home)
                env["PATH"] = f"{shim_dir}:{env['PATH']}"
                env["ODEA_RELEASE_URL"] = srv.base_url
                env["ODEA_PORT"] = "17821"
                env["DISPLAY"] = ":0"
                for key in ("ODEA_NO_OPEN", "ODEA_BROWSER", "CI", "SSH_CONNECTION", "SSH_TTY"):
                    env.pop(key, None)

                proc = subprocess.run(["sh", str(patched_sh)], env=env, capture_output=True, text=True, check=False)
                self.assertEqual(proc.returncode, 0, proc.stderr)
                for _ in range(40):
                    if browser_marker.exists():
                        break
                    import time

                    time.sleep(0.05)
                self.assertTrue(browser_marker.exists(), "browser did not open in interactive desktop mode")
                self.assertEqual(browser_marker.read_text(encoding="utf-8").strip(), "http://127.0.0.1:17821")

                browser_marker.unlink()
                env["MOCK_ODEA_EXIT"] = "2"
                proc_fail = subprocess.run(["sh", str(patched_sh)], env=env, capture_output=True, text=True, check=False)
                self.assertEqual(proc_fail.returncode, 2)
                self.assertFalse(browser_marker.exists(), "browser opened even though odea server install failed")

                path_hint_dir = tmp / "path-hint"
                home_hint = path_hint_dir / "home"
                home_hint.mkdir(parents=True)
                env_hint = os.environ.copy()
                env_hint["HOME"] = str(home_hint)
                env_hint["ODEA_RELEASE_URL"] = srv.base_url
                env_hint["ODEA_PORT"] = "17822"
                env_hint["ODEA_NO_OPEN"] = "1"
                env_hint["ODEA_NO_SERVICE"] = "1"
                proc_hint = subprocess.run(["sh", str(patched_sh)], env=env_hint, capture_output=True, text=True, check=False)
                self.assertEqual(proc_hint.returncode, 0, proc_hint.stderr)
                self.assertIn(f"Add {home_hint / '.odea' / 'bin'} to your PATH", proc_hint.stdout)

                env_hint["PATH"] = f"{home_hint / '.local' / 'bin'}:{env_hint['PATH']}"
                proc_no_hint = subprocess.run(["sh", str(patched_sh)], env=env_hint, capture_output=True, text=True, check=False)
                self.assertEqual(proc_no_hint.returncode, 0, proc_no_hint.stderr)
                self.assertNotIn("to your PATH", proc_no_hint.stdout)

                mv_fail_dir = tmp / "mv-fail"
                home_mv = mv_fail_dir / "home"
                shim_mv = mv_fail_dir / "shims"
                home_mv.mkdir(parents=True)
                shim_mv.mkdir(parents=True)
                mv_marker = mv_fail_dir / "staged.seen"
                _write_executable(
                    shim_mv / "mv",
                    f'#!/bin/sh\n[ -f "$2" ] && printf "%s\\n" "$2" > "{mv_marker}"\nexit 1\n',
                )
                env_mv = os.environ.copy()
                env_mv["HOME"] = str(home_mv)
                env_mv["PATH"] = f"{shim_mv}:{env_mv['PATH']}"
                env_mv["ODEA_RELEASE_URL"] = srv.base_url
                env_mv["ODEA_NO_OPEN"] = "1"
                proc_mv = subprocess.run(["sh", str(patched_sh)], env=env_mv, capture_output=True, text=True, check=False)
                self.assertNotEqual(proc_mv.returncode, 0)
                self.assertTrue(mv_marker.exists(), "mv shim was not reached with staged binary")
                staged_path = Path(mv_marker.read_text(encoding="utf-8").strip())
                self.assertFalse(staged_path.exists(), f"staged binary left behind: {staged_path}")
                staged_leftovers = list((home_mv / ".odea" / "bin").glob(".odea.install.*"))
                self.assertEqual(staged_leftovers, [], f"staged binary left behind: {staged_leftovers}")

    def test_sigterm_stops_script_and_cleans_tmpdir(self) -> None:
        shell = "dash" if shutil.which("dash") is not None else "sh"
        with tempfile.TemporaryDirectory() as tmpdir:
            tmp = Path(tmpdir)
            home = tmp / "home"
            subtmp = tmp / "subtmp"
            shim_dir = tmp / "shims"
            home.mkdir()
            subtmp.mkdir()
            shim_dir.mkdir()
            curl_calls = tmp / "curl.calls"
            _write_executable(
                shim_dir / "curl",
                f'#!/bin/sh\necho call >> "{curl_calls}"\nkill -TERM "$PPID"\nexit 0\n',
            )
            env = os.environ.copy()
            env["HOME"] = str(home)
            env["TMPDIR"] = str(subtmp)
            env["PATH"] = f"{shim_dir}:{env['PATH']}"
            env["ODEA_NO_OPEN"] = "1"
            proc = subprocess.run(
                [shell, str(INSTALL_SH), "--release-url", "http://127.0.0.1:1"],
                env=env,
                capture_output=True,
                text=True,
                check=False,
            )
            self.assertEqual(proc.returncode, 143, f"{shell} did not exit 143 on SIGTERM: rc={proc.returncode} err={proc.stderr}")
            self.assertEqual(len(curl_calls.read_text(encoding="utf-8").splitlines()), 1, "script kept running after SIGTERM")
            self.assertEqual(list(subtmp.iterdir()), [], "TMPDIR was not cleaned on SIGTERM")
            self.assertEqual(list(home.iterdir()), [], "HOME was modified on SIGTERM")


if __name__ == "__main__":
    unittest.main()
