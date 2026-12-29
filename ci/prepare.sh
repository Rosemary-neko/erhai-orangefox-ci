#!/usr/bin/env bash
# Apply the erhai OrangeFox overlay on top of a synced OrangeFox source tree.
# Runs inside the CI checkout (repo root = $GITHUB_WORKSPACE).
set -euo pipefail

SRC="${FOX_SOURCE:-$PWD/fox}"
REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DEVICE_DEST="$SRC/device/oneplus/erhai"

echo "== erhai overlay: repo=$REPO src=$SRC"

# 1. device tree
rm -rf "$DEVICE_DEST"
mkdir -p "$(dirname "$DEVICE_DEST")"
cp -a "$REPO/device/oneplus/erhai" "$DEVICE_DEST"

# 2. landscape theme overlay (TW_THEME=landscape_hdpi)
THEME_DEST="$SRC/bootable/recovery/gui/theme/landscape_hdpi"
if [ -d "$REPO/theme/landscape_hdpi" ]; then
    rm -rf "$THEME_DEST"
    cp -a "$REPO/theme/landscape_hdpi" "$THEME_DEST"
fi

# 3. recovery patches
if [ -d "$REPO/patches" ]; then
    for p in "$REPO"/patches/*.patch; do
        [ -f "$p" ] || continue
        if git -C "$SRC/bootable/recovery" apply --reverse --check "$p" >/dev/null 2>&1; then
            echo "I: patch already applied: $(basename "$p")"
        else
            git -C "$SRC/bootable/recovery" apply "$p" && echo "I: applied: $(basename "$p")"
        fi
    done
fi

echo "== overlay done"
