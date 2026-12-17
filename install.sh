#!/bin/sh
# Install mlflow-tui from GitHub releases.
#
#   curl -fsSL https://raw.githubusercontent.com/mgierada/mlflow-tui/main/install.sh | sh
#
# Environment:
#   VERSION      release tag to install (default: latest), e.g. v0.1.0
#   INSTALL_DIR  target directory (default: /usr/local/bin if writable, else ~/.local/bin)
set -eu

REPO="mgierada/mlflow-tui"
BIN="mlflow-tui"

fail() {
  echo "install.sh: $*" >&2
  exit 1
}

need() {
  command -v "$1" >/dev/null 2>&1 || fail "required command not found: $1"
}

detect_os() {
  case "$(uname -s)" in
  Darwin) echo darwin ;;
  Linux) echo linux ;;
  *) fail "unsupported OS: $(uname -s)" ;;
  esac
}

detect_arch() {
  case "$(uname -m)" in
  x86_64 | amd64) echo amd64 ;;
  arm64 | aarch64) echo arm64 ;;
  *) fail "unsupported architecture: $(uname -m)" ;;
  esac
}

latest_tag() {
  url=$(curl -fsSLI -o /dev/null -w '%{url_effective}' \
    "https://github.com/${REPO}/releases/latest") || fail "could not resolve the latest release"
  tag=${url##*/}
  [ "$tag" != "latest" ] || fail "no releases published yet"
  echo "$tag"
}

sha256() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | cut -d' ' -f1
  else
    shasum -a 256 "$1" | cut -d' ' -f1
  fi
}

default_install_dir() {
  if [ -w /usr/local/bin ]; then
    echo /usr/local/bin
  else
    echo "${HOME}/.local/bin"
  fi
}

main() {
  need curl
  need tar
  need uname

  os=$(detect_os)
  arch=$(detect_arch)
  tag=${VERSION:-$(latest_tag)}
  version=${tag#v}
  archive="${BIN}_${version}_${os}_${arch}.tar.gz"
  base="https://github.com/${REPO}/releases/download/${tag}"
  dir=${INSTALL_DIR:-$(default_install_dir)}

  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT

  echo "Downloading ${BIN} ${tag} (${os}/${arch})"
  curl -fsSL -o "${tmp}/${archive}" "${base}/${archive}" ||
    fail "download failed: ${base}/${archive}"
  curl -fsSL -o "${tmp}/checksums.txt" "${base}/checksums.txt" || fail "checksums download failed"

  expected=$(grep " ${archive}\$" "${tmp}/checksums.txt" | cut -d' ' -f1)
  [ -n "$expected" ] || fail "no checksum listed for ${archive}"
  [ "$(sha256 "${tmp}/${archive}")" = "$expected" ] || fail "checksum mismatch for ${archive}"

  tar -xzf "${tmp}/${archive}" -C "$tmp" "$BIN"
  mkdir -p "$dir"
  install -m 0755 "${tmp}/${BIN}" "${dir}/${BIN}"
  echo "Installed ${dir}/${BIN}"

  case ":${PATH}:" in
  *":${dir}:"*) ;;
  *) echo "Note: ${dir} is not on your PATH; add it to run ${BIN}." ;;
  esac
}

main "$@"
