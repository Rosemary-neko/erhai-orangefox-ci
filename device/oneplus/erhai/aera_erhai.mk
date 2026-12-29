#
# Copyright (C) 2025 The OrangeFox Recovery Project
# Copyright (C) 2026 AERA Recovery Project contributors
#
# Adapted from AERA-Recovery/android_device_oneplus_dodge-AERA (Jonas Salo & Daniel Springer)
# SPDX-License-Identifier: GPL-3.0-or-later
#

OF_MAINTAINER := Rosemary

# 2400x3392 portrait aspect ratio (1 : 1.4133) scaled cleanly into AERA's 1080-base units:
# 1485 x 2099 -> 1980 x 2798 logical canvas (exact panel aspect ratio, zero stretching)
OF_SCREEN_H := 2400
OF_STATUS_H := 72
OF_HIDE_NOTCH := 0
OF_STATUS_INDENT_LEFT := 64
OF_STATUS_INDENT_RIGHT := 64
OF_OPTIONS_LIST_NUM := 6
OF_USE_GREEN_LED := 0

OF_ENABLE_ALL_PARTITION_TOOLS := 1
OF_WORKAROUND_BACKUP_BUG := 1
# AIDL boot control handled by OrangeFox
OF_FORCE_DATA_FORMAT_F2FS := 1
OF_UNBIND_SDCARD_F2FS := 1
OF_WIPE_METADATA_AFTER_DATAFORMAT := 1
OF_DYNAMIC_FULL_SIZE := 13304619008
OF_DISPLAY_FORMAT_FILESYSTEMS_DEBUG_INFO := 1
OF_FORCE_PREBUILT_KERNEL := 1
OF_NO_RELOAD_AFTER_DECRYPTION := 1
OF_NO_TREBLE_COMPATIBILITY_CHECK := 1
OF_AB_DEVICE_WITH_RECOVERY_PARTITION := 1
OF_ENABLE_FRP_WIPE := 1
OF_USE_LZ4_COMPRESSION := 1
# WLAN via device init scripts
