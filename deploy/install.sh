#!/bin/sh
# Odea one-line local server installer for Linux and macOS (POSIX sh).
# Audited release asset: verifies OS floors before any download or disk write,
# enforces HTTPS (loopback HTTP allowed for local mirrors/tests), verifies
# Ed25519 release manifest signatures and SHA-256 checksums fail-closed before
# executing any binary, installs odea in user space with zero privilege
# elevation, runs `odea server install`, and opens the local web interface.
set -eu

ODEA_RELEASE_PUBLIC_KEY='M+drvXte439vtWOA5+cJI9G4jmqjSM9ofR5rA72roe8='
ODEA_RELEASE_KEY_ID='7529e1c251589eaa'
ODEA_RELEASE_DOMAIN='odea-release-manifest-v1'
ODEA_DEFAULT_RELEASE_URL='https://github.com/human-in-command/odea/releases'
ODEA_MAX_MANIFEST_BYTES=1048576
ODEA_MAX_SIG_BYTES=4096
ODEA_MAX_BINARY_BYTES=536870912
ODEA_NL='
'
ODEA_CR="$(printf '\r')"

ODEA_TMP_DIR=''
ODEA_STAGED_BIN=''
ODEA_B64_MODE=''
ODEA_VERIFIER=''
ODEA_IS_HTTPS=1
ODEA_OS=''
ODEA_ARCH=''
ODEA_TARGET=''
ODEA_CLEAN_URL=''
ODEA_REQ_TAG=''
ODEA_PORT_VAL=7820
ODEA_NO_OPEN_VAL=0
ODEA_NO_SERVICE_VAL=0

die() {
    printf 'odea install: %s\n' "$*" >&2
    exit 1
}

has_line_break() {
    case "$1" in
        *"$ODEA_NL"*|*"$ODEA_CR"*) return 0 ;;
        *) return 1 ;;
    esac
}

match_single_line() {
    ! has_line_break "$1" || return 1
    printf '%s\n' "$1" | LC_ALL=C grep -Eq "$2"
}

cleanup() {
    if [ -n "${ODEA_STAGED_BIN:-}" ] && [ -e "$ODEA_STAGED_BIN" ]; then
        rm -f "$ODEA_STAGED_BIN"
    fi
    if [ -n "${ODEA_TMP_DIR:-}" ] && [ -d "$ODEA_TMP_DIR" ]; then
        rm -rf "$ODEA_TMP_DIR"
    fi
}

usage() {
    cat <<'EOF'
Usage: install.sh [options]

Installs Odea locally without Docker or administrator privileges.

Options:
  --port N            Local web port (default: 7820; env: ODEA_PORT)
  --version TAG       Install a specific release tag (env: ODEA_VERSION)
  --release-url URL   Override release base URL (HTTPS or loopback HTTP; env: ODEA_RELEASE_URL)
  --no-open           Do not open the web browser after install (env: ODEA_NO_OPEN=1 or ODEA_BROWSER=none)
  --no-service        Do not register a user service (env: ODEA_NO_SERVICE=1)
  -h, --help          Show this help
EOF
}

parse_args() {
    ODEA_PORT_VAL="${ODEA_PORT:-7820}"
    _raw_ver="${ODEA_VERSION:-}"
    _raw_url="${ODEA_RELEASE_URL:-}"
    ODEA_NO_OPEN_VAL=0
    if [ "${ODEA_NO_OPEN:-}" = "1" ] || [ "${ODEA_BROWSER:-}" = "none" ]; then
        ODEA_NO_OPEN_VAL=1
    fi
    ODEA_NO_SERVICE_VAL=0
    if [ "${ODEA_NO_SERVICE:-}" = "1" ]; then
        ODEA_NO_SERVICE_VAL=1
    fi

    while [ "$#" -gt 0 ]; do
        case "$1" in
            -h|--help)
                usage
                exit 0
                ;;
            --port)
                [ "$#" -ge 2 ] || die "missing value for --port"
                ODEA_PORT_VAL="$2"
                shift 2
                ;;
            --port=*)
                ODEA_PORT_VAL="${1#--port=}"
                shift
                ;;
            --version)
                [ "$#" -ge 2 ] || die "missing value for --version"
                _raw_ver="$2"
                shift 2
                ;;
            --version=*)
                _raw_ver="${1#--version=}"
                shift
                ;;
            --release-url)
                [ "$#" -ge 2 ] || die "missing value for --release-url"
                _raw_url="$2"
                shift 2
                ;;
            --release-url=*)
                _raw_url="${1#--release-url=}"
                shift
                ;;
            --no-open)
                ODEA_NO_OPEN_VAL=1
                shift
                ;;
            --no-service)
                ODEA_NO_SERVICE_VAL=1
                shift
                ;;
            *)
                die "unknown option: $1 (use --help)"
                ;;
        esac
    done

    case "$ODEA_PORT_VAL" in
        ''|*[!0-9]*)
            die "invalid port '$ODEA_PORT_VAL' (expected 1..65535). Nothing was installed."
            ;;
    esac
    if [ "$ODEA_PORT_VAL" -lt 1 ] || [ "$ODEA_PORT_VAL" -gt 65535 ]; then
        die "invalid port '$ODEA_PORT_VAL' (expected 1..65535). Nothing was installed."
    fi

    ODEA_REQ_TAG=''
    if [ -n "$_raw_ver" ]; then
        _v="${_raw_ver#v}"
        if ! match_single_line "$_v" '^[0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,4}(-[0-9A-Za-z][0-9A-Za-z.]{0,30})?$'; then
            die "invalid version '$_raw_ver'. Nothing was installed."
        fi
        ODEA_REQ_TAG="v$_v"
    fi

    validate_release_url "$_raw_url"
}

validate_release_url() {
    _u="$1"
    if [ -z "$_u" ]; then
        ODEA_CLEAN_URL="$ODEA_DEFAULT_RELEASE_URL"
        ODEA_IS_HTTPS=1
        return 0
    fi
    if has_line_break "$_u" || printf '%s\n' "$_u" | LC_ALL=C grep -q '[[:cntrl:][:space:]]'; then
        die "invalid release URL (contains whitespace or control characters). Nothing was installed."
    fi
    while [ "${_u%/}" != "$_u" ]; do
        _u="${_u%/}"
    done
    case "$_u" in
        *\?*|*\#*)
            die "release URL must not contain query or fragment components. Nothing was installed."
            ;;
    esac

    _scheme_raw="${_u%%://*}"
    if [ "$_scheme_raw" = "$_u" ]; then
        die "invalid release URL '$_u' (missing scheme). Nothing was installed."
    fi
    _scheme="$(printf '%s' "$_scheme_raw" | tr 'A-Z' 'a-z')"
    case "$_scheme" in
        https|http) ;;
        *)
            die "release URL '$_u' uses unsupported scheme '$_scheme' (expected https). Nothing was installed."
            ;;
    esac
    _rest="${_u#*://}"
    _auth="${_rest%%/*}"
    if [ -z "$_auth" ]; then
        die "invalid release URL '$_u' (missing host). Nothing was installed."
    fi
    case "$_auth" in
        *@*)
            die "release URL must not embed credentials. Nothing was installed."
            ;;
    esac

    _host=''
    _port=''
    _has_port=0
    case "$_auth" in
        \[*\]:*)
            _host="${_auth%%]:*}]"
            _port="${_auth#*]:}"
            _has_port=1
            ;;
        \[*\])
            _host="$_auth"
            ;;
        *\[*|*\]*)
            die "invalid host in release URL '$_u'. Nothing was installed."
            ;;
        *:*)
            _host="${_auth%%:*}"
            _port="${_auth#*:}"
            _has_port=1
            ;;
        *)
            _host="$_auth"
            ;;
    esac

    [ -n "$_host" ] || die "invalid release URL '$_u' (missing host). Nothing was installed."
    case "$_host" in
        \[*\])
            _inner="${_host#\[}"
            _inner="${_inner%\]}"
            case "$_inner" in
                ''|*\[*|*\]*)
                    die "invalid host in release URL '$_u'. Nothing was installed."
                    ;;
            esac
            ;;
    esac

    if [ "$_has_port" -eq 1 ]; then
        if [ "${_host}:${_port}" != "$_auth" ]; then
            die "invalid authority in release URL '$_u'. Nothing was installed."
        fi
        case "$_port" in
            ''|*[!0-9]*)
                die "invalid port in release URL '$_u'. Nothing was installed."
                ;;
        esac
        if [ "$_port" -lt 1 ] || [ "$_port" -gt 65535 ]; then
            die "invalid port in release URL '$_u'. Nothing was installed."
        fi
    fi

    _host_lc="$(printf '%s' "$_host" | tr 'A-Z' 'a-z')"
    case "$_scheme" in
        https)
            if ! match_single_line "$_host_lc" '^(\[[0-9a-f:]+\]|[a-z0-9]([a-z0-9.-]*[a-z0-9])?)$'; then
                die "invalid host in release URL '$_u'. Nothing was installed."
            fi
            ODEA_IS_HTTPS=1
            ODEA_CLEAN_URL="$_u"
            ;;
        http)
            case "$_host_lc" in
                127.0.0.1|localhost|'[::1]')
                    ODEA_IS_HTTPS=0
                    ODEA_CLEAN_URL="$_u"
                    ;;
                *)
                    die "release URL '$_u' must use https:// (plain http:// is allowed only on loopback). Nothing was installed."
                    ;;
            esac
            ;;
        *)
            die "release URL '$_u' uses unsupported scheme '$_scheme' (expected https). Nothing was installed."
            ;;
    esac
}

parse_major_minor() {
    _raw="$1"
    printf '%s' "$_raw" | awk '
    {
        if (match($0, /[0-9]+(\.[0-9]+)?/)) {
            s = substr($0, RSTART, RLENGTH)
            n = split(s, a, ".")
            maj = a[1] + 0
            min = (n >= 2 ? a[2] + 0 : 0)
            printf "%d %d\n", maj, min
            exit 0
        }
        exit 1
    }'
}

version_at_least() {
    _maj="$1"
    _min="$2"
    _req_maj="$3"
    _req_min="$4"
    if [ "$_maj" -ne "$_req_maj" ]; then
        [ "$_maj" -gt "$_req_maj" ]
        return $?
    fi
    [ "$_min" -ge "$_req_min" ]
}

parse_glibc_version() {
    printf '%s\n' "$1" | awk '
    {
        line = $0
        gsub(/^[[:space:]]+|[[:space:]]+$/, "", line)
        if (line == "") next
        low = tolower(line)
        n = split(line, f, /[[:space:]]+/)
        if (index(low, "glibc ") == 1 && n >= 2) {
            print f[2]
            exit 0
        }
        if ((index(low, "glibc") > 0 || index(low, "gnu libc") > 0) && n >= 1) {
            last = f[n]
            if (last ~ /^[0-9]+(\.[0-9]+)?/) {
                print last
                exit 0
            }
        }
    }'
}

check_linux_floor() {
    _raw_arch="$1"
    case "$_raw_arch" in
        x86_64|amd64)
            ODEA_ARCH='amd64'
            ;;
        aarch64|arm64)
            ODEA_ARCH='arm64'
            ;;
        *)
            die "This computer uses Linux on ${_raw_arch}, whereas local Odea requires 64-bit Linux (amd64 or arm64). Nothing was installed. Host Odea on a 64-bit machine or use Docker Compose."
            ;;
    esac

    if [ -r /proc/version ]; then
        _pv="$(cat /proc/version 2>/dev/null | tr 'A-Z' 'a-z' || true)"
        case "$_pv" in
            *microsoft*)
                case "$_pv" in
                    *wsl2*|*microsoft-standard*)
                        ;;
                    *)
                        die "Odea does not run under WSL 1 (unsupported by Go 1.27 and local PostgreSQL 17). Nothing was installed. Upgrade your distribution to WSL 2 (wsl --set-version <distro> 2) or install Odea natively on Windows."
                        ;;
                esac
                ;;
        esac
    fi

    _kernel="$(uname -r 2>/dev/null || true)"
    if _kmm="$(parse_major_minor "$_kernel" 2>/dev/null)"; then
        _kmaj="${_kmm%% *}"
        _kmin="${_kmm#* }"
        if ! version_at_least "$_kmaj" "$_kmin" 3 2; then
            die "This computer runs Linux kernel ${_kernel}, whereas local Odea requires Linux kernel 3.2 or newer. Nothing was installed. Upgrade Linux or host Odea on another machine."
        fi
    fi

    _glibc=''
    if command -v getconf >/dev/null 2>&1; then
        _gc_out="$(getconf GNU_LIBC_VERSION 2>/dev/null || true)"
        _glibc="$(parse_glibc_version "$_gc_out")"
    fi

    if [ -z "$_glibc" ]; then
        _ldd_out=''
        if command -v ldd >/dev/null 2>&1; then
            _ldd_out="$(ldd --version 2>&1 || true)"
        fi
        _ldd_lc="$(printf '%s' "$_ldd_out" | tr 'A-Z' 'a-z')"
        case "$_ldd_lc" in
            *musl*)
                die "This computer uses the musl C library instead of glibc. Bundled Odea PostgreSQL 17 archives require glibc >= 2.28. Nothing was installed. Use the Docker installation (docker compose up -d) or install Odea on a glibc Linux host."
                ;;
        esac
        _glibc="$(parse_glibc_version "$_ldd_out")"
        if [ -z "$_glibc" ]; then
            for _m in /lib/ld-musl-*.so.1 /usr/lib/ld-musl-*.so.1; do
                if [ -e "$_m" ]; then
                    die "This computer uses the musl C library instead of glibc. Bundled Odea PostgreSQL 17 archives require glibc >= 2.28. Nothing was installed. Use the Docker installation (docker compose up -d) or install Odea on a glibc Linux host."
                fi
            done
        fi
    fi

    if [ -z "$_glibc" ] || ! _gmm="$(parse_major_minor "$_glibc" 2>/dev/null)"; then
        die "Could not detect a compatible glibc >= 2.28 on this Linux host. Nothing was installed. Upgrade to Ubuntu 20.04+, Debian 11+, or RHEL/Rocky/AlmaLinux 8+, or use Docker Compose."
    fi
    _gmaj="${_gmm%% *}"
    _gmin="${_gmm#* }"
    if ! version_at_least "$_gmaj" "$_gmin" 2 28; then
        die "This computer runs Linux with glibc ${_glibc}, whereas local Odea without Docker requires at least glibc 2.28 (Ubuntu 20.04+, Debian 11+, RHEL/Rocky/AlmaLinux 8+). Nothing was installed. Upgrade your OS, use Docker Compose (docker compose up -d), or host Odea on another machine and connect this host with odea."
    fi
}

check_darwin_floor() {
    _raw_arch="$1"
    case "$_raw_arch" in
        arm64|aarch64)
            ODEA_ARCH='arm64'
            ;;
        x86_64|amd64)
            ODEA_ARCH='amd64'
            if command -v sysctl >/dev/null 2>&1; then
                if [ "$(sysctl -n sysctl.proc_translated 2>/dev/null || true)" = "1" ]; then
                    ODEA_ARCH='arm64'
                fi
            fi
            ;;
        *)
            die "This Mac uses unsupported architecture ${_raw_arch}; Odea requires 64-bit Apple Silicon (arm64) or Intel (amd64). Nothing was installed."
            ;;
    esac

    _mac_ver=''
    if command -v sw_vers >/dev/null 2>&1; then
        _mac_ver="$(sw_vers -productVersion 2>/dev/null | tr -d '\r\n' || true)"
    fi
    if [ -z "$_mac_ver" ] || ! _mmm="$(parse_major_minor "$_mac_ver" 2>/dev/null)"; then
        _shown="${_mac_ver:-unknown}"
        die "This computer runs macOS ${_shown}, whereas Odea requires macOS 13 (Ventura) or newer. Nothing was installed. Upgrade macOS, or host Odea on another machine (or with Docker) and connect this Mac as a client."
    fi
    _mmaj="${_mmm%% *}"
    if [ "$_mmaj" -lt 13 ]; then
        die "This computer runs macOS ${_mac_ver}, whereas Odea requires macOS 13 (Ventura) or newer. Nothing was installed. Upgrade macOS, or host Odea on another machine (or with Docker) and connect this Mac as a client."
    fi
}

check_host_floor() {
    _uname_s="$(uname -s 2>/dev/null || echo unknown)"
    _uname_m="$(uname -m 2>/dev/null || echo unknown)"
    case "$_uname_s" in
        Linux)
            ODEA_OS='linux'
            check_linux_floor "$_uname_m"
            ;;
        Darwin)
            ODEA_OS='darwin'
            check_darwin_floor "$_uname_m"
            ;;
        *)
            die "This computer runs ${_uname_s} (${_uname_m}), which is not supported for a local non-Docker Odea server. Nothing was installed. Run Odea with Docker Compose or on a supported 64-bit Linux, macOS, or Windows host."
            ;;
    esac
    ODEA_TARGET="${ODEA_OS}-${ODEA_ARCH}"
}

bytes_to_hex() {
    od -An -tx1 -v "$1" | tr -d ' \t\r\n'
}

rev_hex_upper() {
    printf '%s' "$1" | tr 'a-f' 'A-F' | awk '
    {
        n = length($0)
        out = ""
        for (k = n - 1; k >= 1; k -= 2) {
            out = out substr($0, k, 2)
        }
        print out
    }'
}

sha256_file() {
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum "$1" | awk '{print tolower($1)}'
    elif command -v shasum >/dev/null 2>&1; then
        shasum -a 256 "$1" | awk '{print tolower($1)}'
    elif command -v openssl >/dev/null 2>&1; then
        openssl dgst -sha256 "$1" | awk '{print tolower($NF)}'
    else
        die "no SHA-256 tool found (need sha256sum, shasum, or openssl). Nothing was installed."
    fi
}

sha512_file() {
    if command -v sha512sum >/dev/null 2>&1; then
        sha512sum "$1" | awk '{print tolower($1)}'
    elif command -v shasum >/dev/null 2>&1; then
        shasum -a 512 "$1" | awk '{print tolower($1)}'
    elif command -v openssl >/dev/null 2>&1; then
        openssl dgst -sha512 "$1" | awk '{print tolower($NF)}'
    else
        return 1
    fi
}

detect_b64_decoder() {
    _probe="$ODEA_TMP_DIR/b64.probe"
    if command -v openssl >/dev/null 2>&1; then
        if printf 'b2RlYQ==' | openssl base64 -d -A > "$_probe" 2>/dev/null; then
            if [ "$(bytes_to_hex "$_probe")" = "6f646561" ]; then
                ODEA_B64_MODE='openssl'
                rm -f "$_probe"
                return 0
            fi
        fi
    fi
    if command -v base64 >/dev/null 2>&1; then
        if printf 'b2RlYQ==' | base64 -d > "$_probe" 2>/dev/null; then
            if [ "$(bytes_to_hex "$_probe")" = "6f646561" ]; then
                ODEA_B64_MODE='base64-d'
                rm -f "$_probe"
                return 0
            fi
        fi
        if printf 'b2RlYQ==' | base64 -D > "$_probe" 2>/dev/null; then
            if [ "$(bytes_to_hex "$_probe")" = "6f646561" ]; then
                ODEA_B64_MODE='base64-D'
                rm -f "$_probe"
                return 0
            fi
        fi
    fi
    rm -f "$_probe"
    die "no base64 decoder found (need openssl or base64). Nothing was installed."
}

decode_b64_strict() {
    _b64_raw="$1"
    _out_file="$2"
    _want_len="$3"

    _clean="$(printf '%s' "$_b64_raw" | tr -d '\r\n')"
    if [ -z "$_clean" ]; then
        return 1
    fi
    if ! match_single_line "$_clean" '^[A-Za-z0-9+/]+={0,2}$'; then
        return 1
    fi
    _slen="${#_clean}"
    if [ $((_slen % 4)) -ne 0 ]; then
        return 1
    fi

    case "$ODEA_B64_MODE" in
        openssl)
            printf '%s' "$_clean" | openssl base64 -d -A > "$_out_file" 2>/dev/null || return 1
            ;;
        base64-d)
            printf '%s' "$_clean" | base64 -d > "$_out_file" 2>/dev/null || return 1
            ;;
        base64-D)
            printf '%s' "$_clean" | base64 -D > "$_out_file" 2>/dev/null || return 1
            ;;
        *)
            return 1
            ;;
    esac

    _got_len="$(wc -c < "$_out_file" | tr -d ' \t\r\n')"
    [ "$_got_len" -eq "$_want_len" ]
}

encode_b64_file() {
    _in="$1"
    case "$ODEA_B64_MODE" in
        openssl)
            openssl base64 -A < "$_in"
            ;;
        *)
            base64 < "$_in" | tr -d '\r\n'
            ;;
    esac
}

write_spki_pem() {
    _pem_raw_pub="$1"
    _pem_out="$2"
    _pem_der="$ODEA_TMP_DIR/pub.der"
    printf '\060\052\060\005\006\003\053\145\160\003\041\000' > "$_pem_der"
    cat "$_pem_raw_pub" >> "$_pem_der"
    _pem_spki_b64="$(encode_b64_file "$_pem_der")"
    rm -f "$_pem_der"
    printf '%s\n%s\n%s\n' '-----BEGIN PUBLIC KEY-----' "$_pem_spki_b64" '-----END PUBLIC KEY-----' > "$_pem_out"
}

verify_ed25519_openssl() {
    _ossl_pub="$1"
    _ossl_payload="$2"
    _ossl_sig="$3"
    _ossl_pem="$ODEA_TMP_DIR/verify.pem"
    write_spki_pem "$_ossl_pub" "$_ossl_pem"
    if openssl pkeyutl -verify -pubin -inkey "$_ossl_pem" -rawin -in "$_ossl_payload" -sigfile "$_ossl_sig" >/dev/null 2>&1; then
        rm -f "$_ossl_pem"
        return 0
    fi
    rm -f "$_ossl_pem"
    return 1
}

verify_ed25519_bc() {
    _bc_pub="$1"
    _bc_payload="$2"
    _bc_sig="$3"

    _bc_r_bin="$ODEA_TMP_DIR/ed_r.bin"
    _bc_s_bin="$ODEA_TMP_DIR/ed_s.bin"
    _bc_h_in="$ODEA_TMP_DIR/ed_h.in"
    dd if="$_bc_sig" of="$_bc_r_bin" bs=1 count=32 2>/dev/null || return 1
    dd if="$_bc_sig" of="$_bc_s_bin" bs=1 skip=32 count=32 2>/dev/null || return 1
    cat "$_bc_r_bin" "$_bc_pub" "$_bc_payload" > "$_bc_h_in" || return 1
    _bc_h_hex="$(sha512_file "$_bc_h_in")" || return 1
    _bc_pub_hex="$(bytes_to_hex "$_bc_pub")"
    _bc_r_hex="$(bytes_to_hex "$_bc_r_bin")"
    _bc_s_hex="$(bytes_to_hex "$_bc_s_bin")"
    rm -f "$_bc_r_bin" "$_bc_s_bin" "$_bc_h_in"

    if [ "${#_bc_pub_hex}" -ne 64 ] || [ "${#_bc_r_hex}" -ne 64 ] || [ "${#_bc_s_hex}" -ne 64 ] || [ "${#_bc_h_hex}" -ne 128 ]; then
        return 1
    fi

    _a_be="$(rev_hex_upper "$_bc_pub_hex")"
    _r_be="$(rev_hex_upper "$_bc_r_hex")"
    _s_be="$(rev_hex_upper "$_bc_s_hex")"
    _h_be="$(rev_hex_upper "$_bc_h_hex")"

    _res="$(bc 2>/dev/null <<EOF
scale = 0
p = 57896044618658097711785492504343953926634992332820282019728792003956564819949
l = 7237005577332262213973186563042994240857116359379907606001950938285454250989
d = 37095705934669439343138083508754565189542113879843219016388785533085940283555
i = 19681161376707505956807079304988542015446066515923890162744021073123829784752
e = 7237005577332262213973186563042994240829374041602535252466099000494570602493
q = 57896044618658097711785492504343953926634992332820282019728792003956564819968
b[0] = 15112221349535400772501151409588531511454012693041857206046113283949847762202
b[1] = 46316835694926478169428394003475163141307993866256225615783033603165251855960
b[2] = 1
b[3] = 46827403850823179245072216630277197565144205554125654976674165829533817101731

define m(x) {
  auto r
  r = x % p
  if (r < 0) r = r + p
  return (r)
}

define w(x, n) {
  auto r
  r = 1
  x = m(x)
  while (n > 0) {
    if (n % 2 == 1) r = (r * x) % p
    x = (x * x) % p
    n = n / 2
  }
  return (r)
}

define u(k) {
  auto a, y, c, r, x, h
  a = k / q
  y = k % q
  if (y >= p) return (0)
  c = m(y * y - 1)
  r = m(d * y * y + 1)
  if (r == 0) return (0)
  x = m(c * w(r, 3))
  x = m(x * w(m(c * w(r, 7)), e))
  h = 0
  if (m(r * x * x - c) == 0) h = 1
  if (h == 0) {
    if (m(r * x * x + c) == 0) {
      x = m(x * i)
      h = 1
    }
  }
  if (h == 0) return (0)
  if (x == 0) {
    if (a == 1) return (0)
  }
  if (x % 2 != a) x = p - x
  j[0] = x
  j[1] = y
  j[2] = 1
  j[3] = m(x * y)
  return (1)
}

define f(x, y, s, t, a, c, n, h) {
  auto k, r
  k = m((y - x) * (c - a))
  r = m((y + x) * (c + a))
  a = m(2 * d * t * h)
  c = m(2 * s * n)
  x = m(r - k)
  y = m(c - a)
  s = m(c + a)
  t = m(r + k)
  o[0] = m(x * y)
  o[1] = m(s * t)
  o[2] = m(y * s)
  o[3] = m(x * t)
  return (1)
}

define g(s, x, y, n, t) {
  auto a, c, h, k, r
  a = 0; c = 1; h = 1; k = 0
  while (s > 0) {
    if (s % 2 == 1) {
      r = f(a, c, h, k, x, y, n, t)
      a = o[0]; c = o[1]; h = o[2]; k = o[3]
    }
    r = f(x, y, n, t, x, y, n, t)
    x = o[0]; y = o[1]; n = o[2]; t = o[3]
    s = s / 2
  }
  o[0] = a; o[1] = c; o[2] = h; o[3] = k
  return (1)
}

define v(a, r, s, h) {
  auto k, n, x, y, c, t
  if (s < 0) return (0)
  if (s >= l) return (0)
  if (u(a) == 0) return (0)
  x = j[0]; y = j[1]; t = j[3]
  if (u(r) == 0) return (0)
  z[0] = j[0]; z[1] = j[1]; z[2] = j[2]; z[3] = j[3]
  k = h % l
  n = g(s, b[0], b[1], b[2], b[3])
  c = o[0]; r = o[1]; a = o[2]
  n = g(k, x, y, 1, t)
  n = f(z[0], z[1], z[2], z[3], o[0], o[1], o[2], o[3])
  if (m(c * o[2] - o[0] * a) != 0) return (0)
  if (m(r * o[2] - o[1] * a) != 0) return (0)
  return (1)
}

ibase = 16
a = ${_a_be}
r = ${_r_be}
s = ${_s_be}
h = ${_h_be}
ibase = A
v(a, r, s, h)
EOF
)" || return 1

    [ "$(printf '%s' "$_res" | tr -d ' \t\r\n')" = "1" ]
}

python3_safe_available() {
    _py="$(command -v python3 2>/dev/null || true)"
    [ -n "$_py" ] || return 1
    if [ "$ODEA_OS" = "darwin" ] && [ "$_py" = "/usr/bin/python3" ]; then
        xcode-select -p >/dev/null 2>&1 || return 1
    fi
    return 0
}

verify_ed25519_python() {
    _py_pub="$1"
    _py_payload="$2"
    _py_sig="$3"
    python3 - "$_py_pub" "$_py_payload" "$_py_sig" <<'PY' >/dev/null 2>&1
import hashlib, sys

p = (1 << 255) - 19
L = (1 << 252) + 27742317777372353535851937790883648493
d = (-121665 * pow(121666, p - 2, p)) % p
I = pow(2, (p - 1) // 4, p)
By = (4 * pow(5, p - 2, p)) % p
Bx = 15112221349535400772501151409588531511454012693041857206046113283949847762202
B = (Bx, By, 1, (Bx * By) % p)

def decode_point(raw):
    if len(raw) != 32:
        return None
    v_int = int.from_bytes(raw, "little")
    sign = v_int >> 255
    y = v_int & ((1 << 255) - 1)
    if y >= p:
        return None
    u = (y * y - 1) % p
    v = (d * y * y + 1) % p
    if v == 0:
        return None
    x = (u * pow(v, 3, p) * pow((u * pow(v, 7, p)) % p, (p - 5) // 8, p)) % p
    if (v * x * x - u) % p != 0:
        if (v * x * x + u) % p == 0:
            x = (x * I) % p
        else:
            return None
    if x == 0 and sign == 1:
        return None
    if (x & 1) != sign:
        x = p - x
    return (x, y, 1, (x * y) % p)

def padd(P, Q):
    X1, Y1, Z1, T1 = P
    X2, Y2, Z2, T2 = Q
    A = ((Y1 - X1) * (Y2 - X2)) % p
    B_ = ((Y1 + X1) * (Y2 + X2)) % p
    C = (2 * d * T1 * T2) % p
    D = (2 * Z1 * Z2) % p
    E = (B_ - A) % p
    F = (D - C) % p
    G = (D + C) % p
    H = (B_ + A) % p
    return ((E * F) % p, (G * H) % p, (F * G) % p, (E * H) % p)

def pmul(s, P):
    R = (0, 1, 1, 0)
    Q = P
    while s > 0:
        if s & 1:
            R = padd(R, Q)
        Q = padd(Q, Q)
        s >>= 1
    return R

pub = open(sys.argv[1], "rb").read()
msg = open(sys.argv[2], "rb").read()
sig = open(sys.argv[3], "rb").read()
if len(pub) != 32 or len(sig) != 64:
    sys.exit(1)
S = int.from_bytes(sig[32:], "little")
if S >= L:
    sys.exit(1)
A = decode_point(pub)
R = decode_point(sig[:32])
if A is None or R is None:
    sys.exit(1)
k = int.from_bytes(hashlib.sha512(sig[:32] + pub + msg).digest(), "little") % L
lhs = pmul(S, B)
rhs = padd(R, pmul(k, A))
ok = ((lhs[0] * rhs[2] - rhs[0] * lhs[2]) % p == 0) and ((lhs[1] * rhs[2] - rhs[1] * lhs[2]) % p == 0)
sys.exit(0 if ok else 1)
PY
}

select_ed25519_verifier() {
    _sel_pub="$ODEA_TMP_DIR/vec2.pub"
    _sel_msg="$ODEA_TMP_DIR/vec2.msg"
    _sel_sig="$ODEA_TMP_DIR/vec2.sig"
    _sel_badmsg="$ODEA_TMP_DIR/vec2.badmsg"

    decode_b64_strict 'PUAXw+hDiVqStwqnTRt+vJyYLM8uxJaMwM1V8Sr0Zgw=' "$_sel_pub" 32 || die "internal verifier setup failed."
    printf 'r' > "$_sel_msg"
    decode_b64_strict 'kqAJqfDUyrhyDoILX2QlQKKye1QWUD+Ps3YiI+vbadoIWsHkPhWZbkWPNhPQ8R2MOHsurrQwKu6wDSkWErsMAA==' "$_sel_sig" 64 || die "internal verifier setup failed."
    printf 's' > "$_sel_badmsg"

    if command -v openssl >/dev/null 2>&1; then
        if verify_ed25519_openssl "$_sel_pub" "$_sel_msg" "$_sel_sig"; then
            if ! verify_ed25519_openssl "$_sel_pub" "$_sel_badmsg" "$_sel_sig"; then
                ODEA_VERIFIER='openssl'
                rm -f "$_sel_pub" "$_sel_msg" "$_sel_sig" "$_sel_badmsg"
                return 0
            fi
        fi
    fi

    if command -v bc >/dev/null 2>&1; then
        if verify_ed25519_bc "$_sel_pub" "$_sel_msg" "$_sel_sig"; then
            if ! verify_ed25519_bc "$_sel_pub" "$_sel_badmsg" "$_sel_sig"; then
                ODEA_VERIFIER='bc'
                rm -f "$_sel_pub" "$_sel_msg" "$_sel_sig" "$_sel_badmsg"
                return 0
            fi
        fi
    fi

    if python3_safe_available; then
        if verify_ed25519_python "$_sel_pub" "$_sel_msg" "$_sel_sig"; then
            if ! verify_ed25519_python "$_sel_pub" "$_sel_badmsg" "$_sel_sig"; then
                ODEA_VERIFIER='python3'
                rm -f "$_sel_pub" "$_sel_msg" "$_sel_sig" "$_sel_badmsg"
                return 0
            fi
        fi
    fi

    rm -f "$_sel_pub" "$_sel_msg" "$_sel_sig" "$_sel_badmsg"
    die "cannot verify Ed25519 release signatures on this host (need OpenSSL 1.1.1+, POSIX bc with SHA-512, or Python 3). Nothing was installed."
}

verify_ed25519() {
    case "$ODEA_VERIFIER" in
        openssl) verify_ed25519_openssl "$1" "$2" "$3" ;;
        bc)      verify_ed25519_bc "$1" "$2" "$3" ;;
        python3) verify_ed25519_python "$1" "$2" "$3" ;;
        *)       return 1 ;;
    esac
}

fetch_bounded() {
    _url="$1"
    _dest="$2"
    _max="$3"

    if [ "$ODEA_IS_HTTPS" -eq 1 ]; then
        curl -fsSL --proto '=https' --proto-redir '=https' --tlsv1.2 --connect-timeout 30 --max-time 600 --max-redirs 5 --max-filesize "$_max" "$_url" -o "$_dest" || return 1
    else
        curl -fsSL --proto '=http,https' --proto-redir '=http,https' --connect-timeout 30 --max-time 600 --max-redirs 5 --max-filesize "$_max" "$_url" -o "$_dest" || return 1
    fi
    _got="$(wc -c < "$_dest" | tr -d ' \t\r\n')"
    if [ "$_got" -le 0 ] || [ "$_got" -gt "$_max" ]; then
        rm -f "$_dest"
        return 1
    fi
    return 0
}

parse_release_manifest() {
    _manifest_file="$1"
    _target="$2"

    awk -v want_target="$_target" '
    function fail(msg) {
        err = msg
        failed = 1
    }
    function skip_ws(   c) {
        while (pos <= len) {
            c = substr(src, pos, 1)
            if (c == " " || c == "\t" || c == "\r" || c == "\n") {
                pos++
            } else {
                break
            }
        }
    }
    function parse_str(   out, c, esc, hex) {
        if (substr(src, pos, 1) != "\"") { fail("expected string"); return "" }
        pos++
        out = ""
        while (pos <= len) {
            c = substr(src, pos, 1)
            pos++
            if (c == "\"") {
                return out
            }
            if (c == "\\") {
                if (pos > len) { fail("unterminated escape"); return "" }
                esc = substr(src, pos, 1)
                pos++
                if (esc == "\"" || esc == "\\" || esc == "/") out = out esc
                else if (esc == "b") out = out "\b"
                else if (esc == "f") out = out "\f"
                else if (esc == "n") out = out "\n"
                else if (esc == "r") out = out "\r"
                else if (esc == "t") out = out "\t"
                else if (esc == "u") {
                    hex = substr(src, pos, 4)
                    if (hex !~ /^[0-9A-Fa-f][0-9A-Fa-f][0-9A-Fa-f][0-9A-Fa-f]$/) { fail("bad unicode escape"); return "" }
                    pos += 4
                    out = out "\\u" hex
                } else {
                    fail("bad escape")
                    return ""
                }
            } else if (c == "\n" || c == "\r") {
                fail("raw newline in string")
                return ""
            } else {
                out = out c
            }
        }
        fail("unterminated string")
        return ""
    }
    function record(path, kind, val) {
        if (path in seen) {
            fail("duplicate key " path)
            return
        }
        seen[path] = 1
        vals[path] = val
        kinds[path] = kind
    }
    function parse_obj(path,   k, child, c) {
        pos++
        skip_ws()
        if (substr(src, pos, 1) == "}") { pos++; return }
        while (!failed) {
            skip_ws()
            if (substr(src, pos, 1) != "\"") { fail("expected object key"); return }
            k = parse_str()
            if (failed) return
            skip_ws()
            if (substr(src, pos, 1) != ":") { fail("expected colon"); return }
            pos++
            child = (path == "" ? k : path "." k)
            parse_val(child)
            if (failed) return
            skip_ws()
            c = substr(src, pos, 1)
            if (c == ",") {
                pos++
            } else if (c == "}") {
                pos++
                return
            } else {
                fail("expected comma or closing brace")
                return
            }
        }
    }
    function parse_arr(path,   idx, c) {
        pos++
        skip_ws()
        if (substr(src, pos, 1) == "]") { pos++; return }
        idx = 0
        while (!failed) {
            parse_val(path "[" idx "]")
            if (failed) return
            idx++
            skip_ws()
            c = substr(src, pos, 1)
            if (c == ",") {
                pos++
            } else if (c == "]") {
                pos++
                return
            } else {
                fail("expected comma or closing bracket")
                return
            }
        }
    }
    function parse_val(path,   c, rest, s) {
        skip_ws()
        if (pos > len) { fail("unexpected end of input"); return }
        c = substr(src, pos, 1)
        if (c == "{") {
            parse_obj(path)
        } else if (c == "[") {
            parse_arr(path)
        } else if (c == "\"") {
            s = parse_str()
            if (!failed) record(path, "str", s)
        } else if (c ~ /[-0-9]/) {
            rest = substr(src, pos)
            if (match(rest, /^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?/)) {
                s = substr(rest, 1, RLENGTH)
                pos += RLENGTH
                record(path, "num", s)
            } else {
                fail("invalid number")
            }
        } else if (substr(src, pos, 4) == "true") {
            pos += 4
            record(path, "lit", "true")
        } else if (substr(src, pos, 5) == "false") {
            pos += 5
            record(path, "lit", "false")
        } else if (substr(src, pos, 4) == "null") {
            pos += 4
            record(path, "lit", "null")
        } else {
            fail("unexpected token")
        }
    }
    function emit(name, path, want_kind,   v) {
        if (!(path in vals) || kinds[path] != want_kind) {
            fail("missing or invalid " path)
            return
        }
        v = vals[path]
        if (v ~ /[\r\n]/) {
            fail("newline in " path)
            return
        }
        printf "%s=%s\n", name, v
    }
    { src = src $0 "\n" }
    END {
        pos = 1
        len = length(src)
        failed = 0
        skip_ws()
        if (substr(src, pos, 1) != "{") fail("root must be object")
        else parse_obj("")
        skip_ws()
        if (!failed && pos <= len) fail("trailing characters")
        if (failed) {
            printf "PARSE_ERROR=%s\n", err > "/dev/stderr"
            exit 1
        }
        emit("MANIFEST_FORMAT", "format", "num")
        emit("MANIFEST_KIND", "kind", "str")
        emit("MANIFEST_VERSION", "version", "str")
        emit("MANIFEST_RELEASE_TAG", "release_tag", "str")
        emit("MANIFEST_SIGNING_ALG", "signing.algorithm", "str")
        emit("MANIFEST_SIGNING_KEY_ID", "signing.key_id", "str")
        emit("MANIFEST_SIGNING_PUBKEY", "signing.public_key", "str")
        emit("MANIFEST_BIN_FILENAME", "connectors." want_target ".filename", "str")
        emit("MANIFEST_BIN_SHA256", "connectors." want_target ".sha256", "str")
        emit("MANIFEST_BIN_SIZE", "connectors." want_target ".size", "num")
        if (failed) {
            printf "PARSE_ERROR=%s\n", err > "/dev/stderr"
            exit 1
        }
    }' "$_manifest_file"
}

install_user_symlink() {
    _bin_path="$1"
    _link_dir="$HOME/.local/bin"
    _link_path="$_link_dir/odea"

    if [ -L "$_link_path" ]; then
        _cur_target="$(readlink "$_link_path" 2>/dev/null || true)"
        if [ "$_cur_target" = "$_bin_path" ]; then
            return 0
        fi
        case "$_cur_target" in
            */.odea/bin/odea|*odea*/odea)
                rm -f "$_link_path"
                ;;
            *)
                return 0
                ;;
        esac
    elif [ -e "$_link_path" ]; then
        return 0
    fi

    if mkdir -p "$_link_dir" 2>/dev/null; then
        ln -s "$_bin_path" "$_link_path" 2>/dev/null || true
    fi
}

should_open_browser() {
    [ "$ODEA_NO_OPEN_VAL" -eq 0 ] || return 1
    [ -z "${CI:-}" ] || return 1
    [ -z "${SSH_CONNECTION:-}" ] || return 1
    [ -z "${SSH_TTY:-}" ] || return 1
    if [ "$ODEA_OS" = "linux" ]; then
        if [ -z "${DISPLAY:-}" ] && [ -z "${WAYLAND_DISPLAY:-}" ]; then
            return 1
        fi
        command -v xdg-open >/dev/null 2>&1 || return 1
        return 0
    fi
    if [ "$ODEA_OS" = "darwin" ]; then
        command -v open >/dev/null 2>&1 || return 1
        return 0
    fi
    return 1
}

open_local_browser() {
    _url="http://127.0.0.1:${ODEA_PORT_VAL}"
    printf 'Odea is ready at %s\n' "$_url"
    if ! should_open_browser; then
        return 0
    fi
    if [ "$ODEA_OS" = "darwin" ]; then
        open "$_url" </dev/null >/dev/null 2>&1 || true
    else
        xdg-open "$_url" </dev/null >/dev/null 2>&1 &
    fi
}

path_contains() {
    _pc_dir="$1"
    case ":${PATH:-}:" in
        *":${_pc_dir}:"*|*":${_pc_dir}/:"*) return 0 ;;
        *) return 1 ;;
    esac
}

print_path_hint() {
    _ph_odea_bin="$1"
    _ph_local_bin="$HOME/.local/bin"
    if path_contains "$_ph_odea_bin"; then
        return 0
    fi
    if [ -L "$_ph_local_bin/odea" ] && [ "$(readlink "$_ph_local_bin/odea" 2>/dev/null || true)" = "$_ph_odea_bin/odea" ]; then
        if path_contains "$_ph_local_bin"; then
            return 0
        fi
    fi
    printf 'Add %s to your PATH to run odea from any terminal (e.g. export PATH="%s:$PATH").\n' "$_ph_odea_bin" "$_ph_odea_bin"
}

main() {
    parse_args "$@"
    check_host_floor

    command -v curl >/dev/null 2>&1 || die "curl is required to download Odea. Nothing was installed."

    umask 077
    ODEA_TMP_DIR="$(mktemp -d "${TMPDIR:-/tmp}/odea-install.XXXXXX")"
    chmod 700 "$ODEA_TMP_DIR"
    trap cleanup EXIT
    trap 'cleanup; exit 130' INT
    trap 'cleanup; exit 143' TERM

    detect_b64_decoder

    _m_pub_bin="$ODEA_TMP_DIR/release.pub"
    decode_b64_strict "$ODEA_RELEASE_PUBLIC_KEY" "$_m_pub_bin" 32 || die "invalid embedded release signing key. Nothing was installed."
    _m_actual_kid="$(sha256_file "$_m_pub_bin" | cut -c1-16)"
    if [ "$_m_actual_kid" != "$ODEA_RELEASE_KEY_ID" ]; then
        die "embedded release key_id mismatch. Nothing was installed."
    fi

    select_ed25519_verifier

    if [ -n "$ODEA_REQ_TAG" ]; then
        _m_manifest_url="${ODEA_CLEAN_URL}/download/${ODEA_REQ_TAG}/release-manifest.json"
        _m_sig_url="${ODEA_CLEAN_URL}/download/${ODEA_REQ_TAG}/release-manifest.json.sig"
    else
        _m_manifest_url="${ODEA_CLEAN_URL}/latest/download/release-manifest.json"
        _m_sig_url="${ODEA_CLEAN_URL}/latest/download/release-manifest.json.sig"
    fi

    _m_manifest_file="$ODEA_TMP_DIR/release-manifest.json"
    _m_sig_txt="$ODEA_TMP_DIR/release-manifest.json.sig"
    _m_sig_bin="$ODEA_TMP_DIR/release-manifest.sig.bin"
    _m_payload="$ODEA_TMP_DIR/release-manifest.payload"

    fetch_bounded "$_m_manifest_url" "$_m_manifest_file" "$ODEA_MAX_MANIFEST_BYTES" || die "failed to download release manifest from ${_m_manifest_url}. Nothing was installed."
    fetch_bounded "$_m_sig_url" "$_m_sig_txt" "$ODEA_MAX_SIG_BYTES" || die "failed to download release manifest signature from ${_m_sig_url}. Nothing was installed."

    _m_sig_b64="$(cat "$_m_sig_txt")"
    decode_b64_strict "$_m_sig_b64" "$_m_sig_bin" 64 || die "invalid detached Ed25519 signature encoding. Nothing was installed."

    printf '%s\n' "$ODEA_RELEASE_DOMAIN" > "$_m_payload"
    cat "$_m_manifest_file" >> "$_m_payload"

    if ! verify_ed25519 "$_m_pub_bin" "$_m_payload" "$_m_sig_bin"; then
        die "Ed25519 release manifest signature verification failed (key_id ${ODEA_RELEASE_KEY_ID}). Nothing was installed."
    fi

    _m_parsed="$ODEA_TMP_DIR/manifest.fields"
    if ! parse_release_manifest "$_m_manifest_file" "$ODEA_TARGET" > "$_m_parsed"; then
        die "release manifest is invalid or missing target ${ODEA_TARGET}. Nothing was installed."
    fi

    MANIFEST_FORMAT=''
    MANIFEST_KIND=''
    MANIFEST_VERSION=''
    MANIFEST_RELEASE_TAG=''
    MANIFEST_SIGNING_ALG=''
    MANIFEST_SIGNING_KEY_ID=''
    MANIFEST_SIGNING_PUBKEY=''
    MANIFEST_BIN_FILENAME=''
    MANIFEST_BIN_SHA256=''
    MANIFEST_BIN_SIZE=''
    while IFS= read -r _ml; do
        _mk="${_ml%%=*}"
        _mv="${_ml#*=}"
        case "$_mk" in
            MANIFEST_FORMAT)         MANIFEST_FORMAT="$_mv" ;;
            MANIFEST_KIND)           MANIFEST_KIND="$_mv" ;;
            MANIFEST_VERSION)        MANIFEST_VERSION="$_mv" ;;
            MANIFEST_RELEASE_TAG)    MANIFEST_RELEASE_TAG="$_mv" ;;
            MANIFEST_SIGNING_ALG)    MANIFEST_SIGNING_ALG="$_mv" ;;
            MANIFEST_SIGNING_KEY_ID) MANIFEST_SIGNING_KEY_ID="$_mv" ;;
            MANIFEST_SIGNING_PUBKEY) MANIFEST_SIGNING_PUBKEY="$_mv" ;;
            MANIFEST_BIN_FILENAME)   MANIFEST_BIN_FILENAME="$_mv" ;;
            MANIFEST_BIN_SHA256)     MANIFEST_BIN_SHA256="$_mv" ;;
            MANIFEST_BIN_SIZE)       MANIFEST_BIN_SIZE="$_mv" ;;
        esac
    done < "$_m_parsed"

    [ "$MANIFEST_FORMAT" = "1" ] || die "unsupported release manifest format '${MANIFEST_FORMAT}'. Nothing was installed."
    [ "$MANIFEST_KIND" = "odea-release" ] || die "unexpected manifest kind '${MANIFEST_KIND}'. Nothing was installed."
    [ "$MANIFEST_SIGNING_ALG" = "ed25519" ] || die "unsupported manifest signing algorithm '${MANIFEST_SIGNING_ALG}'. Nothing was installed."
    [ "$MANIFEST_SIGNING_KEY_ID" = "$ODEA_RELEASE_KEY_ID" ] || die "untrusted release signing key_id '${MANIFEST_SIGNING_KEY_ID}'. Nothing was installed."
    [ "$MANIFEST_SIGNING_PUBKEY" = "$ODEA_RELEASE_PUBLIC_KEY" ] || die "manifest signing public_key does not match trusted key. Nothing was installed."
    match_single_line "$MANIFEST_VERSION" '^[0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,4}(-[0-9A-Za-z][0-9A-Za-z.]{0,30})?$' || die "invalid release version '${MANIFEST_VERSION}'. Nothing was installed."
    [ "$MANIFEST_RELEASE_TAG" = "v${MANIFEST_VERSION}" ] || die "inconsistent release tag '${MANIFEST_RELEASE_TAG}' and version '${MANIFEST_VERSION}'. Nothing was installed."
    if [ -n "$ODEA_REQ_TAG" ] && [ "$MANIFEST_RELEASE_TAG" != "$ODEA_REQ_TAG" ]; then
        die "release tag mismatch: got '${MANIFEST_RELEASE_TAG}', want '${ODEA_REQ_TAG}'. Nothing was installed."
    fi

    _m_want_filename="odea-${ODEA_TARGET}"
    [ "$MANIFEST_BIN_FILENAME" = "$_m_want_filename" ] || die "unexpected connector filename '${MANIFEST_BIN_FILENAME}'. Nothing was installed."
    match_single_line "$MANIFEST_BIN_SHA256" '^[0-9a-f]{64}$' || die "invalid connector sha256 in release manifest. Nothing was installed."
    match_single_line "$MANIFEST_BIN_SIZE" '^[1-9][0-9]*$' || die "invalid connector size in release manifest. Nothing was installed."
    if [ "$MANIFEST_BIN_SIZE" -gt "$ODEA_MAX_BINARY_BYTES" ]; then
        die "connector size exceeds maximum allowed (${ODEA_MAX_BINARY_BYTES} bytes). Nothing was installed."
    fi

    _m_bin_url="${ODEA_CLEAN_URL}/download/${MANIFEST_RELEASE_TAG}/${MANIFEST_BIN_FILENAME}"
    _m_bin_tmp="$ODEA_TMP_DIR/odea.bin"
    printf 'Downloading %s (%s)...\n' "$MANIFEST_BIN_FILENAME" "$MANIFEST_RELEASE_TAG"
    fetch_bounded "$_m_bin_url" "$_m_bin_tmp" "$MANIFEST_BIN_SIZE" || die "failed to download ${MANIFEST_BIN_FILENAME} from ${_m_bin_url}. Nothing was installed."

    _m_got_size="$(wc -c < "$_m_bin_tmp" | tr -d ' \t\r\n')"
    if [ "$_m_got_size" -ne "$MANIFEST_BIN_SIZE" ]; then
        die "size mismatch for ${MANIFEST_BIN_FILENAME} (got ${_m_got_size}, expected ${MANIFEST_BIN_SIZE}). Nothing was installed."
    fi
    _m_got_sha="$(sha256_file "$_m_bin_tmp")"
    if [ "$_m_got_sha" != "$MANIFEST_BIN_SHA256" ]; then
        die "SHA-256 mismatch for ${MANIFEST_BIN_FILENAME} (refusing unverified binary). Nothing was installed."
    fi

    [ -n "${HOME:-}" ] || die "HOME is not set. Nothing was installed."
    _m_odea_home="$HOME/.odea"
    _m_bin_dir="$_m_odea_home/bin"
    _m_dest_bin="$_m_bin_dir/odea"
    mkdir -p "$_m_bin_dir"
    chmod 700 "$_m_odea_home"
    ODEA_STAGED_BIN="$_m_bin_dir/.odea.install.$$"
    cp "$_m_bin_tmp" "$ODEA_STAGED_BIN"
    chmod 755 "$ODEA_STAGED_BIN"
    if [ -f "$_m_dest_bin" ]; then
        cp -f "$_m_dest_bin" "${_m_dest_bin}.previous" 2>/dev/null || true
    fi
    mv -f "$ODEA_STAGED_BIN" "$_m_dest_bin"
    ODEA_STAGED_BIN=''

    install_user_symlink "$_m_dest_bin"

    cleanup
    trap - EXIT INT TERM

    set -- server install --port "$ODEA_PORT_VAL" --version "$MANIFEST_RELEASE_TAG"
    if [ "$ODEA_CLEAN_URL" != "$ODEA_DEFAULT_RELEASE_URL" ]; then
        set -- "$@" --release-url "$ODEA_CLEAN_URL"
    fi
    if [ "$ODEA_NO_SERVICE_VAL" -eq 1 ]; then
        set -- "$@" --no-service
    fi

    "$_m_dest_bin" "$@"
    open_local_browser
    print_path_hint "$_m_bin_dir"
}

main "$@"
