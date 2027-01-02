# Targeted PowerShell 5.1+ tests for deploy/install.ps1.
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$RepoRoot = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$InstallPs1 = Join-Path $RepoRoot 'deploy\install.ps1'
$PinPath = Join-Path $RepoRoot 'deploy\postgresql-pin.json'
$ManifestTool = Join-Path $RepoRoot 'tools\release_manifest.py'

function Assert-True([bool]$Cond, [string]$Msg) {
    if (-not $Cond) { throw "ASSERTION FAILED: $Msg" }
}

function Assert-Throws([scriptblock]$Block, [string]$ExpectSubstr, [string]$Label) {
    $caught = $null
    try {
        & $Block | Out-Null
    } catch {
        $caught = $_.Exception.Message
    }
    if ($null -eq $caught) {
        throw "ASSERTION FAILED ($Label): expected exception containing '$ExpectSubstr', but succeeded"
    }
    if (-not $caught.Contains($ExpectSubstr)) {
        throw "ASSERTION FAILED ($Label): got '$caught', expected substring '$ExpectSubstr'"
    }
}

Write-Host '== 1. PowerShell AST syntax check =='
$tokens = $null
$parseErrors = $null
[void][System.Management.Automation.Language.Parser]::ParseFile($InstallPs1, [ref]$tokens, [ref]$parseErrors)
Assert-True ($parseErrors.Count -eq 0) "Syntax errors in install.ps1: $($parseErrors | Out-String)"

Write-Host '== 2. Unit tests for URL, Windows floor, Ed25519 RFC 8032 + canonical rejections, browser guards =='
$scriptText = Get-Content -Raw -Path $InstallPs1
$anchor = '# Resolve options (CLI params override env vars).'
$idx = $scriptText.IndexOf($anchor)
Assert-True ($idx -gt 0) 'Could not locate function block anchor in install.ps1'
$openBrace = $scriptText.IndexOf('& {')
Assert-True ($openBrace -gt 0) 'Could not locate wrapper block in install.ps1'
$libBody = $scriptText.Substring($openBrace + 3, $idx - ($openBrace + 3))
$libBody = $libBody -replace '(?s)^\s*param\s*\(.*?\)', ''

& {
    Invoke-Expression $libBody

    Assert-True ((Test-OdeaReleaseUrl '').IsHttps) 'Default URL must be HTTPS'
    Assert-True (-not (Test-OdeaReleaseUrl 'http://127.0.0.1:8080').IsHttps) 'Loopback 127.0.0.1 allowed'
    Assert-True (-not (Test-OdeaReleaseUrl 'http://localhost:8080/rel').IsHttps) 'Loopback localhost allowed'
    Assert-True (-not (Test-OdeaReleaseUrl 'http://[::1]:8080').IsHttps) 'Loopback [::1] allowed'
    Assert-True (-not (Test-OdeaReleaseUrl 'http://localhost?x=1' $true).IsHttps) 'Loopback redirect with query without slash allowed'
    Assert-True ((Test-OdeaReleaseUrl 'https://objects.githubusercontent.com/asset?X-Amz-Sig=abc' $true).IsHttps) 'Redirect HTTPS with query allowed'

    Assert-Throws { Test-OdeaReleaseUrl 'http://example.com/releases' } 'must use https://' 'non-loopback http'
    Assert-Throws { Test-OdeaReleaseUrl 'http://127.0.0.1.evil.com/releases' } 'must use https://' 'loopback prefix spoof'
    Assert-Throws { Test-OdeaReleaseUrl 'http://localhost.evil.com/releases' } 'must use https://' 'localhost prefix spoof'
    Assert-Throws { Test-OdeaReleaseUrl 'http://localhost.evil.com?x=1' $true } 'must use https://' 'localhost redirect spoof with query'
    Assert-Throws { Test-OdeaReleaseUrl 'https://user:pass@github.com/org/repo/releases' } 'credentials' 'embedded credentials'
    Assert-Throws { Test-OdeaReleaseUrl 'file:///C:/Windows/win.ini' } 'unsupported scheme' 'file scheme'
    Assert-Throws { Test-OdeaReleaseUrl 'https://github.com/human-in-command/odea/releases?x=1' } 'query or fragment' 'base URL query'
    Assert-Throws { Test-OdeaReleaseUrl "https://github.com/human-in-command/odea/releases`nnewline" } 'whitespace or control' 'newline in release URL'
    Assert-Throws { Test-OdeaReleaseUrl 'http://[::1]:evil]:80' } 'invalid release URL' 'malformed IPv6 port'

    $origTls = [Net.ServicePointManager]::SecurityProtocol
    try {
        try {
            [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Ssl3 -bor [Net.SecurityProtocolType]::Tls -bor [Net.SecurityProtocolType]::Tls11
        } catch {
        }
        Set-OdeaTlsProtocol
        [int]$curTls = [int][Net.ServicePointManager]::SecurityProtocol
        Assert-True (($curTls -band [int][Net.SecurityProtocolType]::Tls12) -ne 0) 'TLS 1.2 must be enabled'
        Assert-True (($curTls -band [int][Net.SecurityProtocolType]::Ssl3) -eq 0) 'SSL 3.0 must be disabled'
        Assert-True (($curTls -band [int][Net.SecurityProtocolType]::Tls) -eq 0) 'TLS 1.0 must be disabled'
        Assert-True (($curTls -band [int][Net.SecurityProtocolType]::Tls11) -eq 0) 'TLS 1.1 must be disabled'
    } finally {
        [Net.ServicePointManager]::SecurityProtocol = $origTls
    }

    Assert-True ((Test-WindowsFloor @{ Is64Bit = $true; RawArch = 'AMD64'; Major = 10; Minor = 0; Build = 17763 }) -eq 'windows-amd64') 'Win10 1809 x64 accepted'
    Assert-True ((Test-WindowsFloor @{ Is64Bit = $true; RawArch = 'ARM64'; Major = 10; Minor = 0; Build = 22000 }) -eq 'windows-arm64') 'Win11 ARM64 accepted'
    Assert-Throws { Test-WindowsFloor @{ Is64Bit = $false; RawArch = 'x86'; Major = 10; Minor = 0; Build = 19045 } } 'Nothing was installed.' '32-bit refused'
    Assert-Throws { Test-WindowsFloor @{ Is64Bit = $true; RawArch = 'AMD64'; Major = 6; Minor = 1; Build = 7601 } } 'Nothing was installed.' 'Win7 refused'
    Assert-Throws { Test-WindowsFloor @{ Is64Bit = $true; RawArch = 'AMD64'; Major = 10; Minor = 0; Build = 17134 } } 'Nothing was installed.' 'Win10 1803 x64 refused'
    Assert-Throws { Test-WindowsFloor @{ Is64Bit = $true; RawArch = 'ARM64'; Major = 10; Minor = 0; Build = 19045 } } 'Nothing was installed.' 'Win10 ARM64 refused'

    function HexToBytes([string]$Hex) {
        $n = $Hex.Length / 2
        $out = New-Object byte[] $n
        for ($k = 0; $k -lt $n; $k++) {
            $out[$k] = [Convert]::ToByte($Hex.Substring($k * 2, 2), 16)
        }
        return ,$out
    }

    $pub1 = HexToBytes 'd75a980182b10ab7d54bfed3c964073a0ee172f3daa62325af021a68f707511a'
    $sig1 = HexToBytes 'e5564300c360ac729086e2cc806e828a84877f1eb8e5d974d873e065224901555fb8821590a33bacc61e39701cf9b46bd25bf5f0595bbe24655141438e7a100b'
    $pub2 = HexToBytes '3d4017c3e843895a92b70aa74d1b7ebc9c982ccf2ec4968cc0cd55f12af4660c'
    $sig2 = HexToBytes '92a009a9f0d4cab8720e820b5f642540a2b27b5416503f8fb3762223ebdb69da085ac1e43e15996e458f3613d0f11d8c387b2eaeb4302aeeb00d291612bb0c00'

    Assert-True (Test-Ed25519Signature $pub1 ([byte[]]@()) $sig1) 'RFC 8032 Vector 1 must verify'
    Assert-True (Test-Ed25519Signature $pub2 ([byte[]]@(0x72)) $sig2) 'RFC 8032 Vector 2 must verify'
    Assert-True (-not (Test-Ed25519Signature $pub1 ([byte[]]@(0x78)) $sig1)) 'Wrong message must fail'

    $badSig = [byte[]]$sig1.Clone()
    $badSig[63] = [byte]($badSig[63] -bxor 1)
    Assert-True (-not (Test-Ed25519Signature $pub1 ([byte[]]@()) $badSig)) 'Tampered signature must fail'

    $sSlice = New-Object byte[] 32
    [System.Array]::Copy($sig1, 32, $sSlice, 0, 32)
    $sPlusL = (Convert-BytesToUnsignedBigInt $sSlice) + $EdL
    $sPlusLBytes = $sPlusL.ToByteArray()
    $nonCanonSig = [byte[]]$sig1.Clone()
    [System.Array]::Clear($nonCanonSig, 32, 32)
    [System.Array]::Copy($sPlusLBytes, 0, $nonCanonSig, 32, [Math]::Min(32, $sPlusLBytes.Length))
    Assert-True (-not (Test-Ed25519Signature $pub1 ([byte[]]@()) $nonCanonSig)) 'Non-canonical S >= L must fail'

    $pBytes = $EdP.ToByteArray()
    $nonCanonY = New-Object byte[] 32
    [System.Array]::Copy($pBytes, 0, $nonCanonY, 0, 32)
    Assert-True (-not (Test-Ed25519Signature $nonCanonY ([byte[]]@()) $sig1)) 'Non-canonical y >= p must fail'

    $zeroNeg = New-Object byte[] 32
    $zeroNeg[0] = 1
    $zeroNeg[31] = 0x80
    Assert-True (-not (Test-Ed25519Signature $zeroNeg ([byte[]]@()) $sig1)) 'Forbidden x=0 sign=1 must fail'

    Assert-True (-not (Test-ShouldOpenBrowser $true)) 'NoOpen switch disables browser'
}

Write-Host '== 3. Live local feed refusal and end-to-end piped install tests =='
$tmpDir = Join-Path ([System.IO.Path]::GetTempPath()) ("odea-ps1-test-" + [System.Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Force -Path $tmpDir | Out-Null
$srvProc = $null
$origUserProfile = $env:USERPROFILE
$origUserPath = [Environment]::GetEnvironmentVariable('Path', 'User')
try {
    $pyBin = if (Get-Command python -ErrorAction SilentlyContinue) { 'python' } else { 'python3' }
    $mockGo = Join-Path $tmpDir 'mock_odea.go'
    @'
package main
import (
    "os"
    "path/filepath"
    "strconv"
    "strings"
)
func main() {
    home := os.Getenv("USERPROFILE")
    _ = os.WriteFile(filepath.Join(home, "odea-invoked.args"), []byte(strings.Join(os.Args[1:], " ")+"\n"), 0o600)
    if raw := os.Getenv("MOCK_ODEA_EXIT"); raw != "" {
        if code, err := strconv.Atoi(raw); err == nil {
            os.Exit(code)
        }
    }
}
'@ | Set-Content -Path $mockGo -Encoding ASCII

    $mockExe = Join-Path $tmpDir 'mock-odea.exe'
    & go build -o $mockExe $mockGo
    Assert-True ($LASTEXITCODE -eq 0 -and (Test-Path $mockExe)) 'Failed to build mock-odea.exe'

    $keyPem = Join-Path $tmpDir 'ephemeral.pem'
    $feedDir = Join-Path $tmpDir 'feed'
    $relDir = Join-Path $feedDir 'download\v1.6.0-ps.1'
    $latestDir = Join-Path $feedDir 'latest\download'
    New-Item -ItemType Directory -Force -Path $relDir, $latestDir | Out-Null

    $arch = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { 'windows-arm64' } else { 'windows-amd64' }
    $setupPy = Join-Path $tmpDir 'setup_feed.py'
    $metaFile = Join-Path $tmpDir 'meta.json'
    @'
import base64, json, os, shutil, subprocess, sys
from pathlib import Path
tmp, rel_dir, latest_dir, mock_exe, pin_path, tool_dir, target, meta_out = sys.argv[1:9]
sys.path.insert(0, tool_dir)
import postgresql_pin, release_manifest
key = Path(tmp) / "ephemeral.pem"
subprocess.run(["openssl", "genpkey", "-algorithm", "ed25519", "-out", str(key)], check=True, capture_output=True)
pub_raw = release_manifest.public_raw_from_private_pem(key)
for idx, tgt in enumerate(release_manifest.TARGETS):
    cname = release_manifest.connector_filename(tgt)
    bname = release_manifest.server_bundle_filename("1.6.0-ps.1", tgt)
    if tgt == target:
        shutil.copy2(mock_exe, Path(rel_dir) / cname)
    else:
        (Path(rel_dir) / cname).write_bytes(f"conn-{idx}".encode())
    (Path(rel_dir) / bname).write_bytes(f"bundle-{idx}".encode())
pin = json.loads(Path(pin_path).read_text(encoding="utf-8"))
for idx, tgt in enumerate(postgresql_pin.TARGETS):
    if not pin["targets"][tgt]["sha256"]:
        pin["targets"][tgt]["sha256"] = f"{idx:x}" * 64
pin_copy = Path(tmp) / "pin.json"
pin_copy.write_text(json.dumps(pin), encoding="utf-8")
m_out = Path(rel_dir) / "release-manifest.json"
s_out = Path(rel_dir) / "release-manifest.json.sig"
rc = release_manifest.main([
    "build-release", "--pin", str(pin_copy), "--dist", rel_dir, "--key", str(key),
    "--tag", "v1.6.0-ps.1", "--output-manifest", str(m_out), "--output-sig", str(s_out),
])
assert rc == 0
shutil.copy2(m_out, Path(latest_dir) / "release-manifest.json")
shutil.copy2(s_out, Path(latest_dir) / "release-manifest.json.sig")
Path(meta_out).write_text(
    json.dumps({"pub_b64": base64.b64encode(pub_raw).decode("ascii"), "kid": release_manifest.key_id_of(pub_raw)}),
    encoding="utf-8",
)
'@ | Set-Content -Path $setupPy -Encoding ASCII
    $setupOut = & $pyBin $setupPy $tmpDir $relDir $latestDir $mockExe $PinPath (Join-Path $RepoRoot 'tools') $arch $metaFile
    Assert-True ($LASTEXITCODE -eq 0 -and (Test-Path $metaFile)) "Feed setup failed: $setupOut"
    $meta = ConvertFrom-Json (Get-Content -Raw -Path $metaFile)

    $port = (& $pyBin -c "import socket; s=socket.socket(); s.bind(('127.0.0.1',0)); print(s.getsockname()[1]); s.close()").Trim()
    $srvProc = Start-Process -FilePath $pyBin -ArgumentList @('-u', '-m', 'http.server', $port, '--bind', '127.0.0.1', '--directory', $feedDir) -PassThru -WindowStyle Hidden
    $baseUrl = "http://127.0.0.1:$port"
    for ($i = 0; $i -lt 30; $i++) {
        try {
            $r = Invoke-WebRequest -UseBasicParsing -Uri "$baseUrl/latest/download/release-manifest.json" -TimeoutSec 2
            if ($r.StatusCode -eq 200) { break }
        } catch {
            Start-Sleep -Milliseconds 200
        }
    }

    $patchedPs1 = Join-Path $tmpDir 'install-ephemeral.ps1'
    $patchedText = $scriptText `
        -replace '\$ReleasePublicKey = ''[^'']+''', "`$`$ReleasePublicKey = '$($meta.pub_b64)'" `
        -replace '\$ReleaseKeyId = ''[^'']+''', "`$`$ReleaseKeyId = '$($meta.kid)'"
    Assert-True ($patchedText -cne $scriptText) 'Failed to patch release key in install-ephemeral.ps1'
    Assert-True ($patchedText.Contains("`$ReleasePublicKey = '$($meta.pub_b64)'")) 'Patched public key missing'
    Assert-True ($patchedText.Contains("`$ReleaseKeyId = '$($meta.kid)'")) 'Patched key_id missing'
    Set-Content -Path $patchedPs1 -Value $patchedText -Encoding ASCII

    # 3a. Unmodified shipped install.ps1 refuses ephemeral-key feed and writes 0 files.
    $homeShipped = Join-Path $tmpDir 'home-shipped'
    New-Item -ItemType Directory -Force -Path $homeShipped | Out-Null
    $env:USERPROFILE = $homeShipped
    $env:ODEA_NO_OPEN = '1'
    Assert-Throws { & $InstallPs1 -ReleaseUrl $baseUrl } 'signature verification failed' 'shipped key refusal'
    Assert-True (@(Get-ChildItem -Force $homeShipped).Count -eq 0) 'shipped refusal wrote files'
    Assert-Throws { & $InstallPs1 -Version "1.6.0`n" -ReleaseUrl $baseUrl } 'invalid version' 'trailing newline version refused'
    Assert-True (@(Get-ChildItem -Force $homeShipped).Count -eq 0) 'newline version refusal wrote files'

    # 3b. Tampered manifest refuses with 0 writes.
    $latestManifest = Join-Path $latestDir 'release-manifest.json'
    $origManifestBytes = [System.IO.File]::ReadAllBytes($latestManifest)
    $homeTamper = Join-Path $tmpDir 'home-tamper'
    New-Item -ItemType Directory -Force -Path $homeTamper | Out-Null
    $env:USERPROFILE = $homeTamper
    try {
        $tampered = ([System.Text.Encoding]::UTF8.GetString($origManifestBytes)).Replace('1.6.0-ps.1', '1.6.0-ps.2')
        [System.IO.File]::WriteAllBytes($latestManifest, [System.Text.Encoding]::UTF8.GetBytes($tampered))
        Assert-Throws { & $patchedPs1 -ReleaseUrl $baseUrl } 'signature verification failed' 'tampered manifest'
        Assert-True (@(Get-ChildItem -Force $homeTamper).Count -eq 0) 'tampered manifest wrote files'
    } finally {
        [System.IO.File]::WriteAllBytes($latestManifest, $origManifestBytes)
    }

    # 3c. Corrupted binary SHA-256 refuses with 0 writes.
    $binPath = Join-Path $relDir "odea-$arch.exe"
    $origBinBytes = [System.IO.File]::ReadAllBytes($binPath)
    $homeSha = Join-Path $tmpDir 'home-sha'
    New-Item -ItemType Directory -Force -Path $homeSha | Out-Null
    $env:USERPROFILE = $homeSha
    try {
        $badBin = [byte[]]$origBinBytes.Clone()
        $badBin[0] = [byte]($badBin[0] -bxor 0xFF)
        [System.IO.File]::WriteAllBytes($binPath, $badBin)
        Assert-Throws { & $patchedPs1 -ReleaseUrl $baseUrl } 'SHA-256 mismatch' 'bad sha256'
        Assert-True (@(Get-ChildItem -Force $homeSha).Count -eq 0) 'bad sha256 wrote files'
    } finally {
        [System.IO.File]::WriteAllBytes($binPath, $origBinBytes)
    }

    # 3d. Piped iex success test (preserves existing config/token, passes pinned --version).
    $homeOk = Join-Path $tmpDir 'home-ok'
    New-Item -ItemType Directory -Force -Path (Join-Path $homeOk '.odea') | Out-Null
    Set-Content -Path (Join-Path $homeOk '.odea\config.json') -Value '{"url":"https://keep.example"}' -Encoding ASCII
    Set-Content -Path (Join-Path $homeOk '.odea\token') -Value 'keep-token' -Encoding ASCII
    $env:USERPROFILE = $homeOk
    $env:ODEA_RELEASE_URL = $baseUrl
    $env:ODEA_PORT = '17822'
    $env:ODEA_NO_OPEN = '1'
    $env:ODEA_NO_SERVICE = '1'
    Invoke-Expression (Get-Content -Raw -Path $patchedPs1)

    Assert-True (Test-Path (Join-Path $homeOk '.odea\bin\odea.exe')) 'odea.exe not installed'
    Assert-True ((Get-Content -Raw (Join-Path $homeOk '.odea\token')).Trim() -eq 'keep-token') 'existing token clobbered'
    $invoked = (Get-Content -Raw (Join-Path $homeOk 'odea-invoked.args')).Trim()
    Assert-True ($invoked -eq "server install --port 17822 --version v1.6.0-ps.1 --release-url $baseUrl --no-service") "unexpected args: $invoked"

    # 3e. Non-zero exit from odea server install fails via throw without closing an interactive iex shell.
    $homeFail = Join-Path $tmpDir 'home-fail'
    New-Item -ItemType Directory -Force -Path $homeFail | Out-Null
    $env:USERPROFILE = $homeFail
    $env:ODEA_RELEASE_URL = $baseUrl
    $env:ODEA_PORT = '17823'
    $env:ODEA_NO_OPEN = '1'
    $env:ODEA_NO_SERVICE = '1'
    $env:MOCK_ODEA_EXIT = '2'
    try {
        Assert-Throws { Invoke-Expression (Get-Content -Raw -Path $patchedPs1) } 'odea server install failed with exit code 2.' 'non-zero odea exit'
    } finally {
        Remove-Item Env:MOCK_ODEA_EXIT -ErrorAction SilentlyContinue
    }
    Write-Host 'ALL POWERSHELL 5.1+ INSTALLER TESTS PASSED'
} finally {
    $env:USERPROFILE = $origUserProfile
    [Environment]::SetEnvironmentVariable('Path', $origUserPath, 'User')
    if ($null -ne $srvProc -and -not $srvProc.HasExited) {
        Stop-Process -Id $srvProc.Id -Force -ErrorAction SilentlyContinue
    }
    if (Test-Path $tmpDir) {
        Remove-Item -Recurse -Force -Path $tmpDir -ErrorAction SilentlyContinue
    }
}
