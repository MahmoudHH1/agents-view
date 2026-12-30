#!/bin/sh
# Agents View — One-line installer for Linux & macOS
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/MahmoudHH1/agents-view/main/install.sh | sh
#
# Optional environment overrides:
#   AGENTS_VIEW_REPO="MahmoudHH1/agents-view"
#   AGENTS_VIEW_VERSION="v0.2.0"       # defaults to latest GitHub release
#   AGENTS_VIEW_INSTALL_DIR="$HOME/.local/bin"

set -eu

REPO="${AGENTS_VIEW_REPO:-MahmoudHH1/agents-view}"
BINARY="agents-view"
VERSION="${AGENTS_VIEW_VERSION:-}"

say() {
  printf '%s\n' "$*"
}

err() {
  printf 'error: %s\n' "$*" >&2
  exit 1
}

need_cmd() {
  command -v "$1" >/dev/null 2>&1 || err "required command not found: $1"
}

detect_os() {
  os="$(uname -s | tr '[:upper:]' '[:lower:]')"
  case "$os" in
    linux)  printf 'linux' ;;
    darwin) printf 'darwin' ;;
    *)      err "unsupported OS: $os (download a binary from https://github.com/${REPO}/releases or build with 'go install')" ;;
  esac
}

detect_arch() {
  arch="$(uname -m)"
  case "$arch" in
    x86_64|amd64)  printf 'amd64' ;;
    arm64|aarch64) printf 'arm64' ;;
    *)             err "unsupported architecture: $arch" ;;
  esac
}

choose_install_dir() {
  if [ -n "${AGENTS_VIEW_INSTALL_DIR:-}" ]; then
    printf '%s' "$AGENTS_VIEW_INSTALL_DIR"
    return
  fi
  if [ -w "/usr/local/bin" ]; then
    printf '/usr/local/bin'
  else
    printf '%s/.local/bin' "$HOME"
  fi
}

verify_checksum() {
  file="$1"
  checksums="$2"
  asset="$3"

  expected="$(awk -v name="$asset" '$2 == name || $2 == ("*" name) { print $1; exit }' "$checksums")"
  if [ -z "$expected" ]; then
    say "note: no checksum entry found for ${asset}; skipping verification"
    return 0
  fi

  if command -v sha256sum >/dev/null 2>&1; then
    actual="$(sha256sum "$file" | awk '{ print $1 }')"
  elif command -v shasum >/dev/null 2>&1; then
    actual="$(shasum -a 256 "$file" | awk '{ print $1 }')"
  else
    say "note: neither sha256sum nor shasum found; skipping checksum verification"
    return 0
  fi

  [ "$actual" = "$expected" ] || err "checksum mismatch for ${asset} (expected ${expected}, got ${actual})"
}

main() {
  need_cmd curl
  OS="$(detect_os)"
  ARCH="$(detect_arch)"
  ASSET="${BINARY}-${OS}-${ARCH}"
  INSTALL_DIR="$(choose_install_dir)"

  if [ -z "$VERSION" ]; then
    say "Resolving latest release of ${REPO}..."
    VERSION="$(curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest" \
      | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)"
    [ -n "$VERSION" ] || err "could not resolve latest release tag from GitHub (try building with: go install github.com/${REPO}/cmd/agents-view@latest)"
  fi

  BASE_URL="https://github.com/${REPO}/releases/download/${VERSION}"
  TMP_DIR="$(mktemp -d)"
  trap 'rm -rf "$TMP_DIR"' EXIT

  say "Downloading ${ASSET} (${VERSION})..."
  curl -fsSL "${BASE_URL}/${ASSET}" -o "${TMP_DIR}/${BINARY}"

  if curl -fsSL "${BASE_URL}/checksums.txt" -o "${TMP_DIR}/checksums.txt" 2>/dev/null; then
    verify_checksum "${TMP_DIR}/${BINARY}" "${TMP_DIR}/checksums.txt" "${ASSET}"
    say "Checksum verified."
  fi

  mkdir -p "$INSTALL_DIR"
  chmod +x "${TMP_DIR}/${BINARY}"
  mv "${TMP_DIR}/${BINARY}" "${INSTALL_DIR}/${BINARY}"

  say ""
  say "Installed ${BINARY} ${VERSION} -> ${INSTALL_DIR}/${BINARY}"
  case ":${PATH}:" in
    *":${INSTALL_DIR}:"*) ;;
    *)
      say ""
      say "Add ${INSTALL_DIR} to your PATH:"
      say "  export PATH=\"${INSTALL_DIR}:\$PATH\""
      ;;
  esac
  say ""
  say "Quick start:"
  say "  ${BINARY}                 # Auto-discover live coding agents on http://127.0.0.1:7788"
  say "  ${BINARY} --demo          # Preview with the 9-agent Studio Demo"
  say "  ${BINARY} --demo --demo-scale 100   # Preview 100 parallel agents"
  say "  ${BINARY} install-hooks   # Auto-configure Claude Code real-time hooks"
}

main "$@"
