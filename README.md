# erhai OrangeFox Recovery CI

OrangeFox Recovery for **OnePlus Pad 2 Pro** (CN `OPD2413`, global `OPD2415`,
internal `OP615EL1` / `erhai`, Snapdragon 8 Elite / SM8750).

Built with the classic OrangeFox `fox_16.0` UI (no Slint/Rust rewrite).

## Features

- Native **3392x2400 landscape** tablet UI (`TW_THEME=landscape_hdpi`,
  theme re-authored from the dizi 3360x2100 split-pane layout and scaled to
  the erhai panel).
- **Rosemary** splash logo and `#72A1BF` / `#5A8FAE` accent palette baked into
  the theme (`theme/landscape_hdpi/themes/accent.xml`,
  `splash.xml`).
- **`my_*` partitions** exposed in `twrp.flags` with `flashimg=1`, plus the
  OrangeFox dynamic-partition tools (`lpmake`, `lpadd`, `lpflash`, `lpunpack`,
  `lptools`).
- **Online update** page (Settings → 在线更新): queries the ColorOS/OnePlus
  OTA service (`/update/v5`), downloads the full OTA package to
  `/sdcard/Download/erhai-ota`, verifies MD5, then installs it through the
  OrangeFox ORS command FIFO.
- AERA device tree base (FBE v2 decryption, QTI KeyMint/Gatekeeper, Adreno 830
  zero-copy GPU, touch rotator, Wi-Fi).

## Layout

```
device/oneplus/erhai/      device tree (AERA base, OF_*/TW_* mapped)
theme/landscape_hdpi/      landscape OrangeFox theme + Rosemary assets
tools/erhai-ota/           Go OTA helper (static arm64)
ci/prepare.sh              overlay application script
ci/theme-transform.py      theme canvas scaling helper
.github/workflows/build.yml
```

## Build

Trigger **Actions → Build OrangeFox for OnePlus Pad 2 Pro (erhai)** with
`fox_branch=16.0`.

Outputs: `recovery.img` (and OrangeFox zip when produced), uploaded as
`OrangeFox-erhai` artifact.

## Notes

- `erhai-ota` uses the public ColorOS OTA v5 endpoint; the current baseline
  `otaVersion` is `OPD2413_11.F.01_0001_197001010000`, which the server maps
  to the latest published build (`OPD2413_17.0.1.200(CN01)` at time of
  writing).
- Auto-rotation (accelerometer driven) is not yet wired into the GUI; the
  panel currently boots in its native landscape orientation.
