# RetroSend

[![license-badge]][license]
[![release-badge]][release]
[![stars-badge]][stars]
[![downloads-badge]][downloads]

A custom implementation of the [LocalSend](https://localsend.org) protocol for retro gaming handhelds and embedded
devices.

---

## Supported Firmware

- **NextUI**
- **muOS**
- **Knulli**
- **ROCKNIX**
- **Spruce (v4)**

---

## Installation

Download the latest release for your firmware from the [Releases](https://github.com/BrandonKowalski/retrosend/releases)
page.

### NextUI

#### Pak Store (Recommended)

1. Launch the NextUI Pak Store from the `Tools` menu.
2. Navigate to the `File Management` category.
3. Select RetroSend and install.
4. Launch RetroSend from the `Tools` menu.

#### Manual Installation

1. Download `RetroSend.pak.zip` from the latest release.
2. Unzip the downloaded archive.
3. Place the `RetroSend.pak` folder into `SD_ROOT/Tools/tg5040`.
4. Launch RetroSend from the `Tools` menu.

### muOS

1. Download `RetroSend.muxapp` from the latest release.
2. Transfer the file to an `ARCHIVE` folder on your device:
    - `/mnt/mmc/ARCHIVE` or `/mnt/sdcard/ARCHIVE`
3. Open Applications and launch Archive Manager.
4. Select `RetroSend` from the list and let it extract.
5. Exit Archive Manager.
6. Launch RetroSend from the `Apps` menu.

### Knulli

1. Download `RetroSend-Knulli.zip` from the latest release.
2. Unzip the downloaded archive.
3. Copy the `RetroSend` folder to `/userdata/roms/tools`.
4. On the main menu, press `Start` → `Game Settings` → `Update Gameslist`.
5. Launch RetroSend from the `Tools` menu.

### ROCKNIX

1. Download `RetroSend-ROCKNIX.zip` from the latest release.
2. Unzip the downloaded archive.
3. Copy the `RetroSend` folder and `RetroSend.sh` to your Ports directory:
    - Single SD: `/games-internal/roms/ports`
    - Dual SD: `/games-external/roms/ports`
4. On the main menu, press `Start` → `Game Settings` → `Update Gameslist`.
5. Launch RetroSend from the `Ports` menu.

### Spruce

1. Download `RetroSend-Spruce.zip` from the latest release.
2. Unzip the downloaded archive.
3. Place the `RetroSend` folder into `SD_ROOT/App/`.
4. Launch RetroSend from the `App` menu.

---

## Usage

1. Launch RetroSend from your device's apps / tools menu
2. Select **Send** to share files or **Receive** to accept incoming transfers
3. When sending, browse and select your files, then choose a destination device
4. When receiving, accept incoming requests and choose where to save the incoming files

[license-badge]: https://img.shields.io/github/license/BrandonKowalski/retrosend?style=for-the-badge&color=bab1ff

[license]: LICENSE

[release-badge]: https://img.shields.io/github/v/release/BrandonKowalski/retrosend?style=for-the-badge&color=bab1ff

[release]: https://github.com/BrandonKowalski/retrosend/releases

[stars-badge]: https://img.shields.io/github/stars/BrandonKowalski/retrosend?style=for-the-badge&color=bab1ff

[stars]: https://github.com/BrandonKowalski/retrosend/stargazers

[downloads-badge]: https://img.shields.io/github/downloads/BrandonKowalski/retrosend/total?style=for-the-badge&color=bab1ff

[downloads]: https://github.com/BrandonKowalski/retrosend/releases