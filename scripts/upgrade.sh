#!/usr/bin/env bash
set -euo pipefail

REPO="krisk248/buildserver"
BINARY_NAME="buildserver-linux-amd64"
INSTALL_PATH="/usr/local/bin/buildserver"
SERVICE_NAME="buildserver"
TMP_DIR=$(mktemp -d)

cleanup() { rm -rf "$TMP_DIR"; }
trap cleanup EXIT

echo "==> Fetching latest release from $REPO..."
LATEST=$(curl -sL "https://api.github.com/repos/$REPO/releases/latest" | grep '"tag_name"' | sed -E 's/.*"([^"]+)".*/\1/')

if [ -z "$LATEST" ]; then
    echo "ERROR: Could not determine latest release"
    exit 1
fi

echo "==> Latest release: $LATEST"

CURRENT=""
if [ -f "$INSTALL_PATH" ]; then
    CURRENT=$("$INSTALL_PATH" version 2>/dev/null | awk '{print $NF}' || echo "unknown")
fi

echo "==> Current version: ${CURRENT:-not installed}"

if [ "$CURRENT" = "$LATEST" ]; then
    echo "==> Already up to date"
    exit 0
fi

echo "==> Downloading $BINARY_NAME..."
curl -sL "https://github.com/$REPO/releases/download/$LATEST/$BINARY_NAME" -o "$TMP_DIR/$BINARY_NAME"

chmod +x "$TMP_DIR/$BINARY_NAME"

echo "==> Verifying download..."
"$TMP_DIR/$BINARY_NAME" version

echo "==> Stopping $SERVICE_NAME..."
sudo systemctl stop "$SERVICE_NAME" || true

if [ -f "$INSTALL_PATH" ]; then
    echo "==> Backing up current binary..."
    sudo cp "$INSTALL_PATH" "${INSTALL_PATH}.bak"
fi

echo "==> Installing new binary..."
sudo mv "$TMP_DIR/$BINARY_NAME" "$INSTALL_PATH"

echo "==> Starting $SERVICE_NAME..."
sudo systemctl start "$SERVICE_NAME"

echo "==> Verifying service..."
sleep 2
if sudo systemctl is-active --quiet "$SERVICE_NAME"; then
    echo "==> Upgrade successful! Running: $LATEST"
    sudo rm -f "${INSTALL_PATH}.bak"
else
    echo "ERROR: Service failed to start, rolling back..."
    if [ -f "${INSTALL_PATH}.bak" ]; then
        sudo mv "${INSTALL_PATH}.bak" "$INSTALL_PATH"
        sudo systemctl start "$SERVICE_NAME"
        echo "==> Rolled back to previous version"
    fi
    exit 1
fi
