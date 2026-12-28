# InstantCapture

[한국어](README.md) · **English**

A screen capture and annotation tool for Windows. Mark up, copy, and save a capture right where you selected it.

> **Vibe-coded project.** Nearly all of the code and documentation was written by AI coding assistants, directed and tested by a human, without a line-by-line human review. Read the code before relying on it for anything important.

The app's interface is in Korean. This page gives the Korean labels where you need them.

## Features

- **Capture** a region, window, freeform shape, full screen, or scrolling content from a hotkey.
- **Edit in place:** draw on and crop the capture over the frozen screen, without opening an editor window.
- **Quick copy:** copy without leaving a file, one capture at a time or as a mode that stays on.
- **Annotate** with pen, shapes, arrows, text, highlighter, and mosaic; crop, rotate, and flip.
- **Copy as PNG or JPEG** at the quality and size you choose, to keep documents small.
- **Repeat captures** of saved screen regions instantly.

## Install

Requires Windows 10 or later (x64).

1. Download `InstantCapture-<version>-windows-x64.zip` from the [releases page](https://github.com/dev-sms/InstantCapture/releases).
2. Extract it to a folder you can write to, such as one under `Documents`. Settings are stored next to the executable, so avoid `Program Files`.
3. Run `instantcapture.exe`. Keep `instantcapture-window-helper.exe` in the same folder; window and scroll capture need it.

The binaries are not code-signed, so SmartScreen or security software may warn. If you trust the download, choose **More info → Run anyway**. The `.sha256` file next to each zip lets you verify it.

## Usage

1. Press the hotkey (default `Ctrl+Shift+C`) and drag over an area. The capture is copied to the clipboard right away.
2. If you like, draw with the toolbar that appears, or drag the edges to crop.
3. Finish in one of these ways:

| Action | Shortcut | Copied | Saved to a file |
|---|---|---|---|
| `복사·저장` (copy and save) | `Enter`, `Ctrl+C`, or click outside the capture | Yes | When auto-save is on |
| `복사만` (copy only) | `Shift+Enter` | Yes | No |
| Copy and always save | `Ctrl+S` | Yes | Yes |
| Open in the editor window | `Ctrl+E` | Yes | The original, when auto-save is on |
| Close without saving | `Esc` (twice after editing) | Only the original, copied at the start | No |

- Saved files include your annotations. Switching to another window finishes like `Enter`.
- Right-click **before** selecting an area to open the editor window; press `Esc` to cancel.
- Right-click **after** selecting for a menu with earlier captures, quick copy mode, and more.
- An image you were working on in the editor window stays there when you take a new capture. It is replaced only when you open the new capture in the editor window.

### Quick copy mode

Quick copy mode (`빠른 복사 모드`) copies as soon as you select an area, with no editor and no file. Turn it on from the tray menu, the settings, or the right-click menu.

### Delayed capture

Use this for things that close when you press the hotkey, such as context menus. Choose `3초 뒤 캡처` (capture in 3 seconds) from the tray menu or the capture mode menu in the editor window, then open the menu while the number counts down. Pressing the hotkey during the wait captures at once. To wait on every hotkey capture, set a delay under `캡처 지연` in the settings.

A hotkey that includes `Alt` closes open menus as soon as `Alt` is pressed. If you often capture menus, choose one without it, such as `PrintScreen`.

### Using the PrintScreen key

You can set the hotkey to `PrintScreen` under `일반` (general) in the settings. If the Windows Snipping Tool is using that key, a notice appears below the hotkey, and `끄고 InstantCapture로 쓰기` (turn it off and use InstantCapture) turns off the Windows setting for you. Choosing another hotkey turns it back on, so do that before removing the app. `Win+Shift+S` keeps working.

### Scroll capture

Drag over the part of a window to capture. InstantCapture scrolls down, stitches the result, and returns to where the page was. Press `Esc` to cancel. The result is taller than the screen, so it opens in the editor window.

## Editing

| Tool | Shortcut |
|---|---|
| Rectangle → triangle → ellipse | `1` |
| Pen | `2` |
| Arrow | `3` |
| Mosaic | `4` |
| Highlighter | `5` |
| Text | `6` |

- **Drawing mode:** press the pen, mosaic, or highlighter shortcut again to switch between straight, freehand, and so on.
- **Width:** use the toolbar slider, or hold `Alt` and right-drag on the canvas. Left and right change the width; up and down change highlighter opacity or mosaic block size.
- **Color:** the color button changes the active tool's color. Drag in the picker or type `#RRGGBB` or `R,G,B`. Recent colors are kept.
- **Text:** finish with `Ctrl+Enter`, cancel with `Esc`.
- **History:** undo with `Ctrl+Z`, redo with `Ctrl+Y`.

The editor window adds:

- **Zoom and pan:** `Ctrl`+wheel to zoom, middle-drag to pan.
- **Rotate and flip:** use the rotate button in the toolbar, or drag the `↻` above the image to turn it in 1° steps. This merges the crop and annotations into one image; `Ctrl+Z` brings them back.
- **Copy format:** the menu next to `복사` (copy) sets PNG or JPEG, quality, and size. It does not affect saved files.
- **Open images:** drop a file, paste with `Ctrl+V`, or reopen an earlier capture from the list on the right.
- **Save:** `Ctrl+S` saves as a new file; `Ctrl+Shift+S` overwrites the file you opened.

## Settings

- **After capture (`캡처 후`):** edit over the screen (default), open the editor window, or process without a window.
- **Text (`텍스트`):** the font, size, and color new text starts with.
- **Saved regions (`화면 좌표 추가`):** store areas you capture often. You can name a region right after adding it, or later with `이름 변경` (rename). Point at one in the list to see it outlined on the screen. With `기억한 좌표를 바로 캡처하기` on, the hotkey captures the selected region immediately.
- **Auto-save (`자동 저장`):** a switch at the top of the editor window. It is on for new installs and saves to `Pictures\Screenshots` by default.

Settings are saved as `config.json` next to the executable. If that file cannot be read, it is kept as `config.broken-<time>.json` and the app starts with default settings.

## Privacy

InstantCapture makes no network connections; captures are processed only on your PC. `config.json` contains your save folder and saved screen regions, so take care when sharing it.

## Development

- Go 1.26.12 or later
- Visual Studio 2022 or 2019 Build Tools with the C++ workload and a Windows 10/11 SDK

```powershell
.\build.cmd
dist\instantcapture.exe --smoke
dist\instantcapture.exe
```

`build.cmd` runs the tests and writes the executables to `dist\`. See [`docs/README.md`](docs/README.md) for architecture and design decisions, and [`AGENTS.md`](AGENTS.md) for contributor rules.

### Releasing

1. Update the four version fields in `winres.json`.
2. If dependencies changed, run `powershell -ExecutionPolicy Bypass -File tools\third-party-notices.ps1`.
3. Run `.\package.cmd`. It writes the zip and its `.sha256` to `release\`. Your local `config.json` is not included.

## License

Released under the [MIT License](LICENSE). Third-party components and their licenses are listed in [`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md).
