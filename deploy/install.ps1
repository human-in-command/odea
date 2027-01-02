# Odea one-line local server installer for Windows (PowerShell 5.1+ / 7+).
# Audited release asset: verifies Windows OS/arch floors before any download or
# disk write, enforces HTTPS (loopback HTTP allowed for local mirrors/tests),
# verifies Ed25519 release manifest signatures (pure .NET BigInteger + SHA-512)
# and SHA-256 checksums fail-closed before executing any binary, installs odea
# in user space with zero privilege elevation, runs `odea server install`, and
# opens the local web interface.
param(
    [int]$Port = 0,
    [string]$Version = '',
    [string]$ReleaseUrl = '',
    [switch]$NoOpen,
    [switch]$NoService
)

& {
    param(
        [int]$ParamPort,
        [string]$ParamVersion,
        [string]$ParamReleaseUrl,
        [bool]$ParamNoOpen,
        [bool]$ParamNoService
    )

    Set-StrictMode -Version Latest
    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue'

    $ReleasePublicKey = 'M+drvXte439vtWOA5+cJI9G4jmqjSM9ofR5rA72roe8='
    $ReleaseKeyId = '7529e1c251589eaa'
    $ReleaseDomain = "odea-release-manifest-v1`n"
    $DefaultReleaseUrl = 'https://github.com/human-in-command/odea/releases'
    $MaxManifestBytes = 1048576
    $MaxSigBytes = 4096
    $MaxBinaryBytes = 536870912
    $MaxRedirects = 5

    Add-Type -AssemblyName System.Numerics

    function Fail([string]$Message) {
        throw "odea install: $Message"
    }

    function Test-OdeaReleaseUrl([string]$RawUrl, [bool]$AllowQuery = $false) {
        if ([string]::IsNullOrWhiteSpace($RawUrl)) {
            return @{ Url = $DefaultReleaseUrl; IsHttps = $true }
        }
        if ($RawUrl -match '[\x00-\x20\x7f]') {
            Fail 'invalid release URL (contains whitespace or control characters). Nothing was installed.'
        }
        $trimmed = if ($AllowQuery) { $RawUrl } else { $RawUrl.TrimEnd('/') }
        $uri = $null
        if (-not [System.Uri]::TryCreate($trimmed, [System.UriKind]::Absolute, [ref]$uri)) {
            Fail "invalid release URL '$RawUrl'. Nothing was installed."
        }
        $scheme = $uri.Scheme.ToLowerInvariant()
        if ($scheme -ne 'https' -and $scheme -ne 'http') {
            Fail "release URL '$RawUrl' uses unsupported scheme '$scheme' (expected https). Nothing was installed."
        }
        if (-not [string]::IsNullOrEmpty($uri.UserInfo)) {
            Fail 'release URL must not embed credentials. Nothing was installed.'
        }
        if (-not $AllowQuery -and (-not [string]::IsNullOrEmpty($uri.Query) -or -not [string]::IsNullOrEmpty($uri.Fragment))) {
            Fail 'release URL must not contain query or fragment components. Nothing was installed.'
        }
        if ([string]::IsNullOrEmpty($uri.Host)) {
            Fail "invalid release URL '$RawUrl' (missing host). Nothing was installed."
        }

        if ($scheme -eq 'https') {
            return @{ Url = $trimmed; IsHttps = $true }
        }
        $authority = ($trimmed -replace '^[Hh][Tt][Tt][Pp]://', '').Split([char[]]@('/', '?', '#'))[0]
        $rawHost = $authority
        if ($authority.StartsWith('[')) {
            $endBracket = $authority.IndexOf(']')
            if ($endBracket -lt 0) {
                Fail "invalid release URL '$RawUrl'. Nothing was installed."
            }
            $rawHost = $authority.Substring(0, $endBracket + 1)
        } elseif ($authority.Contains(':')) {
            $rawHost = $authority.Split(':')[0]
        }
        $hostLower = $rawHost.ToLowerInvariant()
        if ($hostLower -eq '127.0.0.1' -or $hostLower -eq 'localhost' -or $hostLower -eq '[::1]') {
            return @{ Url = $trimmed; IsHttps = $false }
        }
        Fail "release URL '$RawUrl' must use https:// (plain http:// is allowed only on loopback). Nothing was installed."
    }

    function Get-WindowsHostFacts {
        $is64 = [Environment]::Is64BitOperatingSystem
        $rawArch = ''
        if (-not [string]::IsNullOrWhiteSpace($env:PROCESSOR_ARCHITEW6432)) {
            $rawArch = $env:PROCESSOR_ARCHITEW6432
        } else {
            try {
                $rtType = [Type]::GetType('System.Runtime.InteropServices.RuntimeInformation, System.Runtime.InteropServices.RuntimeInformation', $false)
                if ($null -eq $rtType) {
                    $rtType = [Type]::GetType('System.Runtime.InteropServices.RuntimeInformation', $false)
                }
                if ($null -ne $rtType) {
                    $prop = $rtType.GetProperty('OSArchitecture')
                    if ($null -ne $prop) {
                        $rawArch = [string]$prop.GetValue($null, $null)
                    }
                }
            } catch {
                $rawArch = ''
            }
            if ([string]::IsNullOrWhiteSpace($rawArch)) {
                $rawArch = [string]$env:PROCESSOR_ARCHITECTURE
            }
        }

        $major = [int][Environment]::OSVersion.Version.Major
        $minor = [int][Environment]::OSVersion.Version.Minor
        $build = [int][Environment]::OSVersion.Version.Build
        try {
            $cv = Get-ItemProperty -Path 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion' -ErrorAction Stop
            if ($null -ne $cv.PSObject.Properties['CurrentMajorVersionNumber'] -and $null -ne $cv.CurrentMajorVersionNumber) {
                $major = [int]$cv.CurrentMajorVersionNumber
            }
            if ($null -ne $cv.PSObject.Properties['CurrentMinorVersionNumber'] -and $null -ne $cv.CurrentMinorVersionNumber) {
                $minor = [int]$cv.CurrentMinorVersionNumber
            }
            if ($null -ne $cv.PSObject.Properties['CurrentBuildNumber'] -and -not [string]::IsNullOrWhiteSpace([string]$cv.CurrentBuildNumber)) {
                $parsedBuild = 0
                if ([int]::TryParse([string]$cv.CurrentBuildNumber, [ref]$parsedBuild)) {
                    $build = $parsedBuild
                }
            }
        } catch {
        }

        return @{
            Is64Bit = $is64
            RawArch = $rawArch
            Major   = $major
            Minor   = $minor
            Build   = $build
        }
    }

    function Test-WindowsFloor($Facts) {
        $archLower = ([string]$Facts.RawArch).Trim().ToLowerInvariant()
        $arch = switch ($archLower) {
            'amd64'   { 'amd64' }
            'x64'     { 'amd64' }
            'x86_64'  { 'amd64' }
            'arm64'   { 'arm64' }
            'aarch64' { 'arm64' }
            default   { $archLower }
        }
        if (-not $Facts.Is64Bit -or ($arch -ne 'amd64' -and $arch -ne 'arm64')) {
            $shown = if ([string]::IsNullOrEmpty($arch)) { 'unknown' } else { $arch }
            Fail "This computer runs Windows on $shown, whereas Odea requires 64-bit Windows 10 (1809+) on x64 or Windows 11 on ARM64. Nothing was installed. Upgrade Windows or host Odea on another machine."
        }
        $minBuild = if ($arch -eq 'arm64') { 22000 } else { 17763 }
        $supported = ($Facts.Major -gt 10) -or ($Facts.Major -eq 10 -and $Facts.Build -ge $minBuild)
        if (-not $supported) {
            $label = if ($Facts.Major -eq 10 -and $Facts.Minor -eq 0 -and $Facts.Build -ge 22000) {
                "Windows 11 build $($Facts.Build)"
            } elseif ($Facts.Major -eq 10 -and $Facts.Minor -eq 0) {
                "Windows 10 build $($Facts.Build)"
            } else {
                "Windows $($Facts.Major).$($Facts.Minor) build $($Facts.Build)"
            }
            Fail "This computer runs $label ($arch), whereas Odea requires 64-bit Windows 10 (build 17763 / 1809+) on x64 or Windows 11 (build 22000+) on ARM64. Nothing was installed. Upgrade Windows or host Odea on another machine."
        }
        return "windows-$arch"
    }

    function ConvertFrom-Base64Strict([string]$Text, [int]$ExpectedLength) {
        $clean = ($Text -replace '[\r\n]', '')
        if ([string]::IsNullOrEmpty($clean) -or ($clean.Length % 4 -ne 0) -or ($clean -notmatch '^[A-Za-z0-9+/]+={0,2}\z')) {
            return $null
        }
        try {
            $bytes = [System.Convert]::FromBase64String($clean)
        } catch {
            return $null
        }
        if ($bytes.Length -ne $ExpectedLength) {
            return $null
        }
        return ,$bytes
    }

    function Convert-BytesToUnsignedBigInt([byte[]]$Bytes) {
        $buf = New-Object byte[] ($Bytes.Length + 1)
        [System.Array]::Copy($Bytes, 0, $buf, 0, $Bytes.Length)
        $buf[$Bytes.Length] = 0
        return (New-Object System.Numerics.BigInteger (,$buf))
    }

    $EdP = [System.Numerics.BigInteger]::Parse('57896044618658097711785492504343953926634992332820282019728792003956564819949')
    $EdL = [System.Numerics.BigInteger]::Parse('7237005577332262213973186563042994240857116359379907606001950938285454250989')
    $EdD = [System.Numerics.BigInteger]::Parse('37095705934669439343138083508754565189542113879843219016388785533085940283555')
    $EdI = [System.Numerics.BigInteger]::Parse('19681161376707505956807079304988542015446066515923890162744021073123829784752')
    $EdP58 = [System.Numerics.BigInteger]::Parse('7237005577332262213973186563042994240829374041602535252466099000494570602493')
    $EdTwo = [System.Numerics.BigInteger]::new(2)
    $EdThree = [System.Numerics.BigInteger]::new(3)
    $EdSeven = [System.Numerics.BigInteger]::new(7)
    $EdZero = [System.Numerics.BigInteger]::Zero
    $EdOne = [System.Numerics.BigInteger]::One
    $EdBx = [System.Numerics.BigInteger]::Parse('15112221349535400772501151409588531511454012693041857206046113283949847762202')
    $EdBy = [System.Numerics.BigInteger]::Parse('46316835694926478169428394003475163141307993866256225615783033603165251855960')
    $EdBt = [System.Numerics.BigInteger]::Parse('46827403850823179245072216630277197565144205554125654976674165829533817101731')
    $EdBase = @($EdBx, $EdBy, $EdOne, $EdBt)

    function Mod-P([System.Numerics.BigInteger]$Val) {
        $r = $Val % $EdP
        if ($r.Sign -lt 0) { $r = $r + $EdP }
        return $r
    }

    function Decode-Ed25519Point([byte[]]$Raw) {
        if ($null -eq $Raw -or $Raw.Length -ne 32) { return $null }
        $sign = ($Raw[31] -band 0x80) -shr 7
        $copy = New-Object byte[] 32
        [System.Array]::Copy($Raw, 0, $copy, 0, 32)
        $copy[31] = [byte]($copy[31] -band 0x7F)
        $y = Convert-BytesToUnsignedBigInt $copy
        if ($y -ge $EdP) { return $null }

        $y2 = Mod-P ($y * $y)
        $u = Mod-P ($y2 - $EdOne)
        $v = Mod-P ($EdD * $y2 + $EdOne)
        if ($v -eq $EdZero) { return $null }

        $v3 = [System.Numerics.BigInteger]::ModPow($v, $EdThree, $EdP)
        $v7 = [System.Numerics.BigInteger]::ModPow($v, $EdSeven, $EdP)
        $uv7 = Mod-P ($u * $v7)
        $x = Mod-P ($u * $v3 * [System.Numerics.BigInteger]::ModPow($uv7, $EdP58, $EdP))

        $vx2 = Mod-P ($v * $x * $x)
        if ($vx2 -ne $u) {
            if ((Mod-P ($vx2 + $u)) -eq $EdZero) {
                $x = Mod-P ($x * $EdI)
            } else {
                return $null
            }
        }
        if ($x -eq $EdZero -and $sign -eq 1) { return $null }
        $isOdd = if ($x.IsEven) { 0 } else { 1 }
        if ($isOdd -ne $sign) {
            $x = $EdP - $x
        }
        return ,@($x, $y, $EdOne, (Mod-P ($x * $y)))
    }

    function Add-Ed25519Point($P1, $P2) {
        $a = Mod-P (($P1[1] - $P1[0]) * ($P2[1] - $P2[0]))
        $b = Mod-P (($P1[1] + $P1[0]) * ($P2[1] + $P2[0]))
        $c = Mod-P ($EdTwo * $EdD * $P1[3] * $P2[3])
        $dVal = Mod-P ($EdTwo * $P1[2] * $P2[2])
        $e = Mod-P ($b - $a)
        $f = Mod-P ($dVal - $c)
        $g = Mod-P ($dVal + $c)
        $h = Mod-P ($b + $a)
        return ,@((Mod-P ($e * $f)), (Mod-P ($g * $h)), (Mod-P ($f * $g)), (Mod-P ($e * $h)))
    }

    function Mul-Ed25519Point([System.Numerics.BigInteger]$Scalar, $Point) {
        $res = @($EdZero, $EdOne, $EdOne, $EdZero)
        $q = $Point
        $s = $Scalar
        while ($s -gt $EdZero) {
            if (-not $s.IsEven) {
                $res = Add-Ed25519Point $res $q
            }
            $q = Add-Ed25519Point $q $q
            $s = $s / $EdTwo
        }
        return ,$res
    }

    function Test-Ed25519Signature([byte[]]$PublicKey, [byte[]]$Payload, [byte[]]$Signature) {
        if ($null -eq $PublicKey -or $PublicKey.Length -ne 32) { return $false }
        if ($null -eq $Signature -or $Signature.Length -ne 64) { return $false }

        $rBytes = New-Object byte[] 32
        $sBytes = New-Object byte[] 32
        [System.Array]::Copy($Signature, 0, $rBytes, 0, 32)
        [System.Array]::Copy($Signature, 32, $sBytes, 0, 32)

        $sScalar = Convert-BytesToUnsignedBigInt $sBytes
        if ($sScalar -lt $EdZero -or $sScalar -ge $EdL) { return $false }

        $aPoint = Decode-Ed25519Point $PublicKey
        $rPoint = Decode-Ed25519Point $rBytes
        if ($null -eq $aPoint -or $null -eq $rPoint) { return $false }

        $hashInput = New-Object byte[] (64 + $Payload.Length)
        [System.Array]::Copy($rBytes, 0, $hashInput, 0, 32)
        [System.Array]::Copy($PublicKey, 0, $hashInput, 32, 32)
        [System.Array]::Copy($Payload, 0, $hashInput, 64, $Payload.Length)

        $sha512 = [System.Security.Cryptography.SHA512]::Create()
        try {
            $digest = $sha512.ComputeHash($hashInput)
        } finally {
            $sha512.Dispose()
        }
        $kScalar = (Convert-BytesToUnsignedBigInt $digest) % $EdL

        $lhs = Mul-Ed25519Point $sScalar $EdBase
        $rhs = Add-Ed25519Point $rPoint (Mul-Ed25519Point $kScalar $aPoint)

        $xOk = (Mod-P ($lhs[0] * $rhs[2] - $rhs[0] * $lhs[2])) -eq $EdZero
        $yOk = (Mod-P ($lhs[1] * $rhs[2] - $rhs[1] * $lhs[2])) -eq $EdZero
        return ($xOk -and $yOk)
    }

    function Get-Sha256Hex([byte[]]$Data) {
        $sha = [System.Security.Cryptography.SHA256]::Create()
        try {
            $hash = $sha.ComputeHash($Data)
        } finally {
            $sha.Dispose()
        }
        return ([System.BitConverter]::ToString($hash) -replace '-', '').ToLowerInvariant()
    }

    function Invoke-OdeaDownload([string]$Url, [int64]$MaxBytes, [string]$OutFile = '') {
        $current = $Url
        $prevWasHttps = $current.StartsWith('https://', [System.StringComparison]::OrdinalIgnoreCase)

        for ($hop = 0; $hop -le $MaxRedirects; $hop++) {
            $checked = Test-OdeaReleaseUrl $current $true
            if ($prevWasHttps -and -not $checked.IsHttps) {
                Fail "redirect refused: downgrade from https to http ($current). Nothing was installed."
            }
            $prevWasHttps = $checked.IsHttps

            $req = [System.Net.HttpWebRequest]::Create($current)
            $req.Method = 'GET'
            $req.AllowAutoRedirect = $false
            $req.Timeout = 600000
            $req.ReadWriteTimeout = 600000
            $req.UserAgent = 'odea-installer/1'

            $resp = $null
            try {
                try {
                    $resp = [System.Net.HttpWebResponse]$req.GetResponse()
                } catch [System.Net.WebException] {
                    $errResp = $_.Exception.Response
                    if ($null -ne $errResp -and $errResp -is [System.Net.HttpWebResponse]) {
                        $resp = [System.Net.HttpWebResponse]$errResp
                    } else {
                        throw
                    }
                }

                $code = [int]$resp.StatusCode
                if ($code -in @(301, 302, 303, 307, 308)) {
                    $loc = $resp.Headers['Location']
                    $resp.Close()
                    if ([string]::IsNullOrWhiteSpace($loc)) {
                        Fail "redirect from $current missing Location header. Nothing was installed."
                    }
                    $baseUri = New-Object System.Uri $current
                    $nextUri = New-Object System.Uri ($baseUri, $loc)
                    $current = $nextUri.AbsoluteUri
                    continue
                }
                if ($code -ne 200) {
                    Fail "download $current failed with HTTP $code. Nothing was installed."
                }

                $stream = $resp.GetResponseStream()
                $buf = New-Object byte[] 65536
                [int64]$total = 0

                if (-not [string]::IsNullOrEmpty($OutFile)) {
                    $fs = [System.IO.File]::Create($OutFile)
                    try {
                        while (($read = $stream.Read($buf, 0, $buf.Length)) -gt 0) {
                            $total += $read
                            if ($total -gt $MaxBytes) {
                                Fail "response from $current exceeds maximum allowed size ($MaxBytes bytes). Nothing was installed."
                            }
                            $fs.Write($buf, 0, $read)
                        }
                    } finally {
                        $fs.Dispose()
                    }
                    if ($total -le 0) {
                        Fail "empty response from $current. Nothing was installed."
                    }
                    return $total
                } else {
                    $ms = New-Object System.IO.MemoryStream
                    try {
                        while (($read = $stream.Read($buf, 0, $buf.Length)) -gt 0) {
                            $total += $read
                            if ($total -gt $MaxBytes) {
                                Fail "response from $current exceeds maximum allowed size ($MaxBytes bytes). Nothing was installed."
                            }
                            $ms.Write($buf, 0, $read)
                        }
                        if ($total -le 0) {
                            Fail "empty response from $current. Nothing was installed."
                        }
                        return ,($ms.ToArray())
                    } finally {
                        $ms.Dispose()
                    }
                }
            } finally {
                if ($null -ne $resp) { $resp.Close() }
            }
        }
        Fail "stopped after $MaxRedirects redirects. Nothing was installed."
    }

    function Add-UserPathEntry([string]$BinDir) {
        $normBin = $BinDir.TrimEnd('\')
        $currentUserPath = [Environment]::GetEnvironmentVariable('Path', 'User')
        $entries = @()
        if (-not [string]::IsNullOrEmpty($currentUserPath)) {
            $entries = $currentUserPath.Split(';') | Where-Object { -not [string]::IsNullOrWhiteSpace($_) }
        }
        $already = $false
        foreach ($entry in $entries) {
            if ($entry.Trim().TrimEnd('\').Equals($normBin, [System.StringComparison]::OrdinalIgnoreCase)) {
                $already = $true
                break
            }
        }
        if (-not $already) {
            $updated = if ([string]::IsNullOrWhiteSpace($currentUserPath)) {
                $normBin
            } else {
                "$($currentUserPath.TrimEnd(';'));$normBin"
            }
            [Environment]::SetEnvironmentVariable('Path', $updated, 'User')
        }
        $procEntries = ($env:Path -split ';') | Where-Object { -not [string]::IsNullOrWhiteSpace($_) }
        $inProc = $false
        foreach ($entry in $procEntries) {
            if ($entry.Trim().TrimEnd('\').Equals($normBin, [System.StringComparison]::OrdinalIgnoreCase)) {
                $inProc = $true
                break
            }
        }
        if (-not $inProc) {
            $env:Path = "$normBin;$env:Path"
        }
    }

    function Test-ShouldOpenBrowser([bool]$NoOpenFlag) {
        if ($NoOpenFlag) { return $false }
        if ($env:ODEA_NO_OPEN -eq '1' -or $env:ODEA_BROWSER -eq 'none') { return $false }
        if (-not [string]::IsNullOrEmpty($env:CI)) { return $false }
        if (-not [string]::IsNullOrEmpty($env:SSH_CONNECTION) -or -not [string]::IsNullOrEmpty($env:SSH_TTY)) { return $false }
        if (-not [Environment]::UserInteractive) { return $false }
        return $true
    }

    function Set-OdeaTlsProtocol {
        $tlsProto = [Net.SecurityProtocolType]::Tls12
        if ([Enum]::IsDefined([Net.SecurityProtocolType], 'Tls13')) {
            $tlsProto = $tlsProto -bor [Net.SecurityProtocolType]::Tls13
        }
        [Net.ServicePointManager]::SecurityProtocol = $tlsProto
    }

    # Resolve options (CLI params override env vars).
    $portVal = if ($ParamPort -ne 0) {
        $ParamPort
    } elseif (-not [string]::IsNullOrWhiteSpace($env:ODEA_PORT)) {
        $parsedPort = 0
        if (-not [int]::TryParse($env:ODEA_PORT.Trim(), [ref]$parsedPort)) {
            Fail "invalid port '$($env:ODEA_PORT)' (expected 1..65535). Nothing was installed."
        }
        $parsedPort
    } else {
        7820
    }
    if ($portVal -lt 1 -or $portVal -gt 65535) {
        Fail "invalid port '$portVal' (expected 1..65535). Nothing was installed."
    }

    $rawVersion = if (-not [string]::IsNullOrEmpty($ParamVersion)) { $ParamVersion } elseif (-not [string]::IsNullOrEmpty($env:ODEA_VERSION)) { $env:ODEA_VERSION } else { '' }
    $requestedTag = ''
    if (-not [string]::IsNullOrEmpty($rawVersion)) {
        $cleanVer = if ($rawVersion.StartsWith('v')) { $rawVersion.Substring(1) } else { $rawVersion }
        if ($cleanVer -notmatch '^[0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,4}(-[0-9A-Za-z][0-9A-Za-z.]{0,30})?\z') {
            Fail "invalid version '$rawVersion'. Nothing was installed."
        }
        $requestedTag = "v$cleanVer"
    }

    $rawReleaseUrl = if (-not [string]::IsNullOrWhiteSpace($ParamReleaseUrl)) { $ParamReleaseUrl } elseif (-not [string]::IsNullOrWhiteSpace($env:ODEA_RELEASE_URL)) { $env:ODEA_RELEASE_URL } else { '' }
    $urlInfo = Test-OdeaReleaseUrl $rawReleaseUrl
    $baseUrl = $urlInfo.Url

    $noOpenFlag = $ParamNoOpen -or ($env:ODEA_NO_OPEN -eq '1') -or ($env:ODEA_BROWSER -eq 'none')
    $noServiceFlag = $ParamNoService -or ($env:ODEA_NO_SERVICE -eq '1')

    # 1. Pre-download OS & architecture floor check (zero network, zero files).
    $hostFacts = Get-WindowsHostFacts
    $target = Test-WindowsFloor $hostFacts

    # 2. Enforce TLS 1.2+ (dropping legacy SSL 3.0 / TLS 1.0 / TLS 1.1).
    Set-OdeaTlsProtocol

    # 3. Validate embedded public key and key_id self-consistency.
    $pubBytes = ConvertFrom-Base64Strict $ReleasePublicKey 32
    if ($null -eq $pubBytes) {
        Fail 'invalid embedded release signing key. Nothing was installed.'
    }
    if ((Get-Sha256Hex $pubBytes).Substring(0, 16) -cne $ReleaseKeyId) {
        Fail 'embedded release key_id mismatch. Nothing was installed.'
    }

    # 4. Download manifest and detached signature (exact raw bytes).
    if (-not [string]::IsNullOrEmpty($requestedTag)) {
        $manifestUrl = "$baseUrl/download/$requestedTag/release-manifest.json"
        $sigUrl = "$baseUrl/download/$requestedTag/release-manifest.json.sig"
    } else {
        $manifestUrl = "$baseUrl/latest/download/release-manifest.json"
        $sigUrl = "$baseUrl/latest/download/release-manifest.json.sig"
    }

    $manifestBytes = Invoke-OdeaDownload $manifestUrl $MaxManifestBytes
    $sigRawBytes = Invoke-OdeaDownload $sigUrl $MaxSigBytes
    $sigText = [System.Text.Encoding]::ASCII.GetString($sigRawBytes)
    $sigBytes = ConvertFrom-Base64Strict $sigText 64
    if ($null -eq $sigBytes) {
        Fail 'invalid detached Ed25519 signature encoding. Nothing was installed.'
    }

    # 5. Verify Ed25519 signature fail-closed on exact domain-separated bytes.
    $domainBytes = [System.Text.Encoding]::UTF8.GetBytes($ReleaseDomain)
    $payload = New-Object byte[] ($domainBytes.Length + $manifestBytes.Length)
    [System.Array]::Copy($domainBytes, 0, $payload, 0, $domainBytes.Length)
    [System.Array]::Copy($manifestBytes, 0, $payload, $domainBytes.Length, $manifestBytes.Length)

    if (-not (Test-Ed25519Signature $pubBytes $payload $sigBytes)) {
        Fail "Ed25519 release manifest signature verification failed (key_id $ReleaseKeyId). Nothing was installed."
    }

    # 6. Parse verified manifest strictly.
    $manifestJson = [System.Text.Encoding]::UTF8.GetString($manifestBytes)
    $manifest = ConvertFrom-Json -InputObject $manifestJson
    if ($null -eq $manifest) {
        Fail 'release manifest JSON is empty. Nothing was installed.'
    }
    $fmt = $manifest.format
    if (($fmt -is [bool]) -or -not (($fmt -is [int]) -or ($fmt -is [long])) -or ($fmt -ne 1)) {
        Fail "unsupported release manifest format '$fmt'. Nothing was installed."
    }
    if ([string]$manifest.kind -cne 'odea-release') {
        Fail "unexpected manifest kind '$($manifest.kind)'. Nothing was installed."
    }
    if ($null -eq $manifest.signing -or [string]$manifest.signing.algorithm -cne 'ed25519') {
        Fail 'unsupported manifest signing algorithm. Nothing was installed.'
    }
    if ([string]$manifest.signing.key_id -cne $ReleaseKeyId) {
        Fail "untrusted release signing key_id '$($manifest.signing.key_id)'. Nothing was installed."
    }
    if ([string]$manifest.signing.public_key -cne $ReleasePublicKey) {
        Fail 'manifest signing public_key does not match trusted key. Nothing was installed.'
    }
    $mVersion = [string]$manifest.version
    if ($mVersion -notmatch '^[0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,4}(-[0-9A-Za-z][0-9A-Za-z.]{0,30})?\z') {
        Fail "invalid release version '$mVersion'. Nothing was installed."
    }
    $mReleaseTag = [string]$manifest.release_tag
    if ($mReleaseTag -cne "v$mVersion") {
        Fail "inconsistent release tag '$mReleaseTag' and version '$mVersion'. Nothing was installed."
    }
    if (-not [string]::IsNullOrEmpty($requestedTag) -and ($mReleaseTag -cne $requestedTag)) {
        Fail "release tag mismatch: got '$mReleaseTag', want '$requestedTag'. Nothing was installed."
    }

    if ($null -eq $manifest.connectors) {
        Fail 'release manifest missing connectors section. Nothing was installed.'
    }
    $targetProp = $manifest.connectors.PSObject.Properties[$target]
    if ($null -eq $targetProp -or $null -eq $targetProp.Value) {
        Fail "release $mReleaseTag does not include connector for target $target. Nothing was installed."
    }
    $entry = $targetProp.Value
    $wantFilename = "odea-$target.exe"
    if ([string]$entry.filename -cne $wantFilename) {
        Fail "unexpected connector filename '$($entry.filename)'. Nothing was installed."
    }
    $expectedSha = [string]$entry.sha256
    if ($expectedSha -cnotmatch '^[0-9a-f]{64}\z') {
        Fail 'invalid connector sha256 in release manifest. Nothing was installed.'
    }
    $rawSize = $entry.size
    if (($rawSize -is [bool]) -or -not (($rawSize -is [int]) -or ($rawSize -is [long]))) {
        Fail 'invalid connector size in release manifest. Nothing was installed.'
    }
    [int64]$expectedSize = [int64]$rawSize
    if ($expectedSize -le 0 -or $expectedSize -gt $MaxBinaryBytes) {
        Fail "invalid connector size $expectedSize. Nothing was installed."
    }

    # 7. Download odea.exe to ephemeral temp dir and verify exact size + SHA-256 before moving.
    $tmpDir = Join-Path ([System.IO.Path]::GetTempPath()) ("odea-install-" + [System.Guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Force -Path $tmpDir | Out-Null
    $destExe = ''
    $stagedExe = ''
    try {
        $binTmp = Join-Path $tmpDir 'odea.download.exe'
        $binUrl = "$baseUrl/download/$mReleaseTag/$wantFilename"
        Write-Host "Downloading $wantFilename ($mReleaseTag)..."
        $gotSize = Invoke-OdeaDownload $binUrl $expectedSize $binTmp
        if ($gotSize -ne $expectedSize) {
            Fail "size mismatch for $wantFilename (got $gotSize, expected $expectedSize). Nothing was installed."
        }
        $gotSha = (Get-FileHash -Algorithm SHA256 -Path $binTmp).Hash.ToLowerInvariant()
        if ($gotSha -cne $expectedSha) {
            Fail "SHA-256 mismatch for $wantFilename (refusing unverified binary). Nothing was installed."
        }

        if ([string]::IsNullOrWhiteSpace($env:USERPROFILE)) {
            Fail 'USERPROFILE is not set. Nothing was installed.'
        }
        $odeaHome = Join-Path $env:USERPROFILE '.odea'
        $binDir = Join-Path $odeaHome 'bin'
        New-Item -ItemType Directory -Force -Path $binDir | Out-Null
        $destExe = Join-Path $binDir 'odea.exe'
        $stagedExe = Join-Path $binDir ("odea.install." + [System.Guid]::NewGuid().ToString('N') + '.exe')
        Copy-Item -Force -Path $binTmp -Destination $stagedExe
        if (Test-Path -LiteralPath $destExe) {
            Copy-Item -Force -Path $destExe -Destination (Join-Path $binDir 'odea.exe.previous')
        }
        Move-Item -Force -Path $stagedExe -Destination $destExe
        $stagedExe = ''
        Add-UserPathEntry $binDir
    } finally {
        if (-not [string]::IsNullOrEmpty($stagedExe) -and (Test-Path -LiteralPath $stagedExe)) {
            Remove-Item -Force -Path $stagedExe -ErrorAction SilentlyContinue
        }
        if (Test-Path -LiteralPath $tmpDir) {
            Remove-Item -Recurse -Force -Path $tmpDir -ErrorAction SilentlyContinue
        }
    }

    # 8. Invoke `odea server install` locked to the verified release tag.
    $installArgs = @('server', 'install', '--port', [string]$portVal, '--version', $mReleaseTag)
    if ($baseUrl -cne $DefaultReleaseUrl) {
        $installArgs += @('--release-url', $baseUrl)
    }
    if ($noServiceFlag) {
        $installArgs += '--no-service'
    }

    & $destExe @installArgs
    if ($LASTEXITCODE -ne 0) {
        Fail "odea server install failed with exit code $LASTEXITCODE."
    }

    $webUrl = "http://127.0.0.1:$portVal"
    Write-Host "Odea is ready at $webUrl"
    if (Test-ShouldOpenBrowser $noOpenFlag) {
        try {
            Start-Process $webUrl | Out-Null
        } catch {
        }
    }
} $Port $Version $ReleaseUrl ([bool]$NoOpen) ([bool]$NoService)
