#
# Copyright (C) 2020-2025 The OrangeFox Recovery Project
# Copyright (C) 2026 AERA Recovery Project contributors
#
# Adapted from AERA-Recovery/android_device_oneplus_dodge-AERA
# SPDX-License-Identifier: GPL-3.0-or-later
#

FDEVICE="erhai"

aera_get_target_device() {
local chkdev=$(echo "$BASH_SOURCE" | grep -w $FDEVICE)
   if [ -n "$chkdev" ]; then
      AERA_BUILD_DEVICE="$FDEVICE"
   else
      chkdev=$(set | grep BASH_ARGV | grep -w $FDEVICE)
      [ -n "$chkdev" ] && AERA_BUILD_DEVICE="$FDEVICE"
   fi
}

if [ -z "$1" -a -z "$AERA_BUILD_DEVICE" ]; then
   aera_get_target_device
fi

if [ "$1" = "$FDEVICE" -o "$AERA_BUILD_DEVICE" = "$FDEVICE" ]; then
    export LC_ALL="C"
    export FOX_AB_DEVICE=1

    # OnePlus Pad 2 Pro (CN: OPD2413) / OnePlus Pad 3 (Global: OPD2415)
    export TARGET_DEVICE_ALT="OPD2413,OPD2415,OP615EL1,ossi,erhai"
    export FOX_TARGET_DEVICES="$TARGET_DEVICE_ALT"
    unset FOX_MAINTAINER_PATCH_VERSION
fi
