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
#
# The dizi-derived overlay only ships a subset of pages/resources and relies on
# the stock theme for everything it does not override (main.xml, files.xml,
# fox.xml, dialogs.xml, templates.xml, resources/images.xml, themes/font.xml,
# ...).  Copy the stock portrait_hdpi theme as the base first, then overlay our
# files on top, otherwise ui.xml references pages that do not exist and the
# recovery UI fails to load.
THEME_DEST="$SRC/bootable/recovery/gui/theme/landscape_hdpi"
STOCK_THEME="$SRC/bootable/recovery/gui/theme/portrait_hdpi"
if [ -d "$REPO/theme/landscape_hdpi" ]; then
    rm -rf "$THEME_DEST"
    cp -a "$STOCK_THEME" "$THEME_DEST"
    cp -a "$REPO/theme/landscape_hdpi/." "$THEME_DEST/"
    # OrangeFox's Soong glue expects gui/theme/common/<prefix>.xml to exist for
    # the selected theme prefix ("landscape"). The dizi tree ships one in the
    # vendor overlay; create it here if the source tree does not have it.
    PREFIX="${THEME_DEST##*/}"; PREFIX="${PREFIX%%_*}"
    if [ ! -f "$SRC/bootable/recovery/gui/theme/common/${PREFIX}.xml" ]; then
        cp -a "$REPO/theme/common/${PREFIX}.xml" "$SRC/bootable/recovery/gui/theme/common/${PREFIX}.xml"
    fi
fi

# 3. recovery patches
if [ -d "$REPO/patches" ]; then
    for p in "$REPO"/patches/*.patch; do
        [ -f "$p" ] || continue
        name="$(basename "$p")"
        if git -C "$SRC/bootable/recovery" apply --reverse --check "$p" >/dev/null 2>&1; then
            echo "I: patch already applied: $name"
        elif git -C "$SRC/bootable/recovery" apply "$p" >/dev/null 2>&1; then
            echo "I: applied: $name"
        elif (cd "$SRC/bootable/recovery" && patch -p1 --forward --silent < "$p") >/dev/null 2>&1; then
            echo "I: applied (patch -p1): $name"
        else
            echo "W: patch does not apply cleanly: $name (upstream drift?)" >&2
            echo "W: continuing without it; check that the matching fix is in theme/ or another patch" >&2
        fi
    done
fi

echo "== overlay done"
