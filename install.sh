#!/bin/sh
set -eu

fail() {
    printf 'Joria CLI: %s\n' "$*" >&2
    exit 1
}

download() {
    curl --fail --silent --show-error --location --proto '=https' --proto-redir '=https' \
        --connect-timeout 15 --max-time 300 --retry 2 --output "$2" "$1" \
        || fail "Unable to download $1"
}

cleanup() {
    if [ -n "$staged" ]; then
        rm -f "$staged"
    fi
    rm -rf "$work"
}

main() {
    if [ "$#" -eq 1 ] && [ "$1" = "--help" ]; then
        printf '%s\n' 'Usage: [JORIA_INSTALL_DIR=directory] sh install.sh' \
            'Installs the latest Joria CLI release. Default directory: ~/.local/bin'
        return
    fi
    [ "$#" -eq 0 ] || fail "Run with --help for usage."
    [ "$(uname -s)" = "Darwin" ] || fail "Installation requires macOS 14 or later."

    macos_version=$(sw_vers -productVersion)
    major=${macos_version%%.*}
    case "$major" in
        ''|*[!0-9]*) fail "Unable to determine the macOS version." ;;
    esac
    [ "$major" -ge 14 ] || fail "Installation requires macOS 14 or later."

    case "$(uname -m)" in
        arm64) arch=arm64 ;;
        x86_64) arch=amd64 ;;
        *) fail "This Mac's architecture is unsupported." ;;
    esac

    bin_dir=${JORIA_INSTALL_DIR:-$HOME/.local/bin}
    case "$bin_dir" in
        /*) ;;
        *) bin_dir="$(pwd)/$bin_dir" ;;
    esac

    work=$(mktemp -d "${TMPDIR:-/tmp}/joria-install.XXXXXXXX")
    staged=
    trap cleanup EXIT
    trap 'exit 1' HUP INT TERM

    releases=https://github.com/nanbingxyz/Joria-cli/releases
    download "$releases/latest/download/SHA256SUMS" "$work/SHA256SUMS"

    # The manifest names the release version. Use that tag for the binary
    # download even if a new release becomes latest during installation.
    awk -v arch="$arch" '
        NF == 2 && length($1) == 64 && $1 !~ /[^[:xdigit:]]/ &&
            $2 ~ ("^joria-v[0-9][0-9A-Za-z._-]*-darwin-" arch "\\.tar\\.gz$") {
            ++count
            record = $1 "  " $2
        }
        END {
            if (count != 1) exit 1
            print record
        }
    ' "$work/SHA256SUMS" > "$work/selected.sha256" \
        || fail "The latest release does not have exactly one matching macOS $arch archive."

    read -r _ archive < "$work/selected.sha256"
    bundle=${archive%.tar.gz}
    tag=${bundle#joria-}
    tag=${tag%-darwin-$arch}

    download "$releases/download/$tag/$archive" "$work/$archive"
    (cd "$work" && shasum -a 256 -c selected.sha256 >/dev/null) \
        || fail "SHA-256 verification failed for $archive."
    tar -xOzf "$work/$archive" "$bundle/joria" > "$work/joria" \
        || fail "Unable to extract the joria executable."
    [ -s "$work/joria" ] || fail "The release archive contains an empty executable."

    mkdir -p "$bin_dir"
    destination="$bin_dir/joria"
    [ ! -d "$destination" ] || fail "$destination is a directory."

    # Keep the existing installation in place until the replacement is ready.
    staged=$(mktemp "$bin_dir/.joria.XXXXXXXX")
    install -m 0755 "$work/joria" "$staged"
    mv -f "$staged" "$destination"
    staged=

    printf 'Installed Joria CLI %s at %s\n' "$tag" "$destination"
    case ":${PATH:-}:" in
        *":$bin_dir:"*) ;;
        *) printf 'Add %s to PATH to run joria by name.\n' "$bin_dir" ;;
    esac
}

main "$@"
