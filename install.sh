#!/bin/sh
# install.sh — download and install skillchain from GitHub Releases
#
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/skillchain/skillchain/main/install.sh | sh
#   BIN_DIR=~/.local/bin sh install.sh   # install without root
set -eu

REPO="skillchain/skillchain"
BIN_DIR="${BIN_DIR:-/usr/local/bin}"

# ---------------------------------------------------------------------------

die() { echo "error: $*" >&2; exit 1; }

need() {
  command -v "$1" >/dev/null 2>&1 || die "required tool not found: $1"
}

need curl
need tar

# Detect OS
OS=$(uname -s)
case "$OS" in
  Linux)  OS=linux ;;
  Darwin) OS=darwin ;;
  *)      die "unsupported OS: $OS" ;;
esac

# Detect architecture
ARCH=$(uname -m)
case "$ARCH" in
  x86_64)         ARCH=amd64 ;;
  aarch64|arm64)  ARCH=arm64 ;;
  *)              die "unsupported architecture: $ARCH" ;;
esac

# Resolve latest version via GitHub API
echo "Fetching latest release..."
VERSION=$(curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest" \
  | grep '"tag_name"' \
  | sed 's/.*"tag_name": *"\(.*\)".*/\1/')

[ -n "$VERSION" ] || die "could not determine latest version"
echo "Installing skillchain ${VERSION}..."

# Build download URLs
BASE_URL="https://github.com/${REPO}/releases/download/${VERSION}"
ARCHIVE="skillchain_${VERSION#v}_${OS}_${ARCH}.tar.gz"
CHECKSUM_FILE="checksums.txt"

# Download to a temp directory
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

curl -fsSL "${BASE_URL}/${ARCHIVE}"      -o "${TMP}/${ARCHIVE}"
curl -fsSL "${BASE_URL}/${CHECKSUM_FILE}" -o "${TMP}/${CHECKSUM_FILE}"

# Verify checksum
cd "$TMP"
if command -v sha256sum >/dev/null 2>&1; then
  grep "${ARCHIVE}" "${CHECKSUM_FILE}" | sha256sum -c -
elif command -v shasum >/dev/null 2>&1; then
  grep "${ARCHIVE}" "${CHECKSUM_FILE}" | shasum -a 256 -c -
else
  echo "warning: sha256sum/shasum not found — skipping checksum verification" >&2
fi
cd - >/dev/null

# Extract and install
tar -xzf "${TMP}/${ARCHIVE}" -C "${TMP}"
install -d "${BIN_DIR}"
install -m 755 "${TMP}/skillchain" "${BIN_DIR}/skillchain"
ln -sf "${BIN_DIR}/skillchain" "${BIN_DIR}/sc"

echo ""
echo "Installed:"
echo "  ${BIN_DIR}/skillchain"
echo "  ${BIN_DIR}/sc  ->  skillchain"
echo ""

# Prompt to set up shell integration
printf "Set up shell functions (adds eval line to your shell profile)? [y/N] "
read -r REPLY
case "$REPLY" in
  [yY]*)
    PROFILE=""
    case "${SHELL:-}" in
      */zsh)  PROFILE="${ZDOTDIR:-$HOME}/.zshrc" ;;
      */bash) PROFILE="$HOME/.bashrc" ;;
    esac

    INIT_LINE='eval "$(skillchain shell-init)"'
    if [ -n "$PROFILE" ]; then
      if grep -qF "$INIT_LINE" "$PROFILE" 2>/dev/null; then
        echo "Shell integration already present in ${PROFILE}."
      else
        printf '\n%s\n' "$INIT_LINE" >> "$PROFILE"
        echo "Added to ${PROFILE}."
        echo "Run 'source ${PROFILE}' or open a new shell to activate."
      fi
    else
      echo "Unknown shell. Add this line to your shell profile manually:"
      echo "  ${INIT_LINE}"
    fi
    ;;
  *)
    echo "Skipped. To set up shell functions later, add to your shell profile:"
    echo '  eval "$(skillchain shell-init)"'
    ;;
esac
