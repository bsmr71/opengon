#!/usr/bin/env sh
# Universal OpenGon Linux Installer (works on Debian/Ubuntu, Fedora, Arch, openSUSE, etc.)
# Usage: curl -fsSL https://raw.githubusercontent.com/bsmr71/opengone/master/packaging/install.sh | sh
set -eu

REPO="bsmr71/opengone"
ARCH="$(uname -m)"
if [ "$ARCH" != "x86_64" ] && [ "$ARCH" != "amd64" ]; then
  echo "Unsupported architecture: $ARCH (currently linux/amd64 is supported)" >&2
  exit 1
fi

TAG="${OPENGON_VERSION:-}"
if [ -z "$TAG" ]; then
  TAG="$(curl -fsSL "https://api.github.com/repos/${REPO}/releases" | grep -m1 '"tag_name":' | sed -E 's/.*"([^"]+)".*/\1/')"
fi

if [ -z "$TAG" ]; then
  echo "Could not determine latest OpenGon release tag." >&2
  exit 1
fi

URL="https://github.com/${REPO}/releases/download/${TAG}/opengon-linux-amd64.tar.gz"
TMPDIR="$(mktemp -d)"
trap 'rm -rf "$TMPDIR"' EXIT

echo "Downloading OpenGon ${TAG}..."
curl -fsSL "$URL" -o "$TMPDIR/opengon.tar.gz"
tar -xzf "$TMPDIR/opengon.tar.gz" -C "$TMPDIR"

SUDO=""
if [ "$(id -u)" -ne 0 ]; then
  SUDO="sudo"
fi

echo "Installing to /usr/local/bin..."
$SUDO install -Dm755 "$TMPDIR/opengon" /usr/local/bin/opengon
$SUDO install -Dm755 "$TMPDIR/opengon-cli" /usr/local/bin/opengon-cli
$SUDO install -Dm644 "$TMPDIR/opengon.desktop" /usr/share/applications/opengon.desktop
$SUDO install -Dm644 "$TMPDIR/opengon.png" /usr/share/icons/hicolor/256x256/apps/opengon.png

echo "OpenGon ${TAG} installed! Run 'opengon' or 'opengon-cli status'."
