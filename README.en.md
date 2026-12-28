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

## Quick start

![Selecting an area and marking it up in place](docs/images/demo.gif)

1. Run `instantcapture.exe` to open the editor window. Minimizing it hides it in the tray, where the hotkey keeps working. **Closing the window (X) quits the app.**
2. Press `Ctrl+Shift+C` and drag over an area. The capture is copied to the clipboard right away, so you can already paste it.
3. If you like, draw with the toolbar that appears, or drag the edges to crop.
4. Press `Enter` or click outside the capture to copy the result and close. It is also saved to a file when auto-save is on.

## Capturing

### Capture modes

Choose a mode from the menu next to `새 캡처` (new capture) at the top left of the editor window. The hotkey keeps using the mode you chose.

| Mode | How to use it |
|---|---|
| `영역` (region) | Drag over an area. Use the magnifier and the arrow keys to move 1px at a time. |
| `창` (window) | Point at a window and click. |
| `스크롤` (scroll) | Drag over the part of a window to capture. The app scrolls down, stitches the result, and returns to where the page was. The result opens in the editor window. |
| `자유형` (freeform) | Draw around the subject. Everything outside is erased. |
| `전체화면` (full screen) | Captures the display under the pointer at once. |

`Esc` cancels, even during a scroll capture. Right-click **before** selecting an area to open the editor window instead.

### Finishing a capture

| Action | Shortcut | Copied | Saved to a file |
|---|---|---|---|
| `복사·저장` (copy and save) | `Enter`, `Ctrl+C`, or click outside the capture | Yes | When auto-save is on |
| `복사만` (copy only) | `Shift+Enter` | Yes | No |
| Copy and always save | `Ctrl+S` | Yes | Yes |
| Open in the editor window | `Ctrl+E` | Yes | The original, when auto-save is on |
| Close without saving | `Esc` (twice after editing) | Only the original, copied at the start | No |

<img src="docs/images/menu.png" alt="Menu shown when right-clicking a capture" width="330">

Right-click **after** selecting to choose the same actions from a menu. Switching to another window finishes like `Enter`.

### Copy without editing

Turn on **quick copy mode** (`빠른 복사 모드`) to copy as soon as you select an area, with no editor and no file. Switch it on or off in the tray menu or the settings, or turn it on by right-clicking a capture and choosing `앞으로 계속 복사만 하기` (always copy only).

### Capture menus that close too soon

1. Choose `3초 뒤 캡처` (capture in 3 seconds) from the tray menu or the capture mode menu.
2. Open the menu you want to capture while the number counts down.
3. When it ends, the screen freezes and you select an area as usual.

Pressing the hotkey during the wait captures at once. To wait on every hotkey capture, choose 3 or 5 seconds under `캡처 지연` (capture delay) in the settings.

A hotkey that includes `Alt` closes open menus as soon as `Alt` is pressed. If you often capture menus, choose one without it, such as `PrintScreen`.

### Capture the same area again

![Saved regions in the settings](docs/images/saved-regions.png)

1. Under `캡처` (capture) in the settings, press `화면 좌표 추가` (add a screen region) and drag over an area.
2. Give it a name. You can change it later with `이름 변경` (rename).
3. Pick a region from the list. Pointing at one outlines it on the screen.
4. While `기억한 좌표를 바로 캡처하기` (capture the saved region at once) is on, the hotkey captures that region immediately. Adding or picking a region turns it on.

Turn that switch off to go back to selecting areas yourself.

### Change the hotkey

Press the hotkey button under `일반` (general) in the settings, then press the new keys. Use up to two of `Ctrl`, `Alt`, and `Shift` with one other key. `PrintScreen` also works alone.

If the Windows Snipping Tool is using `PrintScreen`, a notice appears below the button. `끄고 InstantCapture로 쓰기` (turn it off and use InstantCapture) turns off the Windows setting for you, and choosing another hotkey turns it back on. Do that before removing the app.

## Annotating

These tools work the same over the screen and in the editor window.

| Tool | Shortcut | How to use it |
|---|---|---|
| Shapes | `1` | Each press switches between rectangle, triangle, and ellipse. |
| Pen | `2` | Press again for straight, freehand, or box. |
| Arrow | `3` | Drag toward what you want to point at. |
| Mosaic | `4` | Paint over what you want to hide. Press again for straight, freehand, or box. |
| Highlighter | `5` | Press again for straight or freehand. |
| Text | `6` | Drag a box and type. Click existing text to edit it. |

- **Crop:** drag an edge or corner of the image inward.
- **Width:** use the toolbar slider, or hold `Alt` and right-drag. Left and right change the width; up and down change highlighter opacity or mosaic block size.
- **Text:** finish with `Ctrl+Enter`, cancel with `Esc`. Select part of the text and press `Ctrl+B` to make it bold. Font, size, background, and outline are in the bar shown while you type.
- **History:** undo with `Ctrl+Z`, redo with `Ctrl+Y`.

![Color picker](docs/images/colors.png)

**Color:** the color button in the toolbar changes the active tool's color. Drag in the picker or type a value such as `#2563EB` or `37,99,235`. Recent colors are kept.

## Editor window

![Editor window with earlier captures](docs/images/editor.png)

Press `Ctrl+E` during a capture or click the tray icon to open it. Besides the tools above, you can:

- **Reopen earlier captures:** click the bar at the right edge to list saved captures. Point at one to enlarge it and click to open it. The trash button moves the file to the Recycle Bin. `폴더 열기` (open folder) shows another folder for now.
- **Open images:** press `이미지 열기` (open image), drop a file, or paste with `Ctrl+V`.
- **Zoom and pan:** `Ctrl`+wheel to zoom, middle-drag to pan.
- **Rotate and flip:** use the rotate button in the toolbar, or drag the round handle above the image to turn it in 1° steps. This merges the crop and annotations into one image; `Ctrl+Z` brings them back.
- **Copy format:** the `PNG` button sets PNG or JPEG, quality, and size, which keeps documents small. It does not affect saved files.
- **Outline:** `외곽선` at the top puts a border around the result. Set its color and width in the settings.
- **Save:** `Ctrl+S` saves as a new file; `Ctrl+Shift+S` overwrites the file you opened.

An image you were working on stays there when you take a new capture. It is replaced only when you open the new capture in the editor window.

## Settings

| Setting | What it does |
|---|---|
| `단축키를 누르면 캡처 대신 편집창 열기` | The hotkey opens the editor window instead of capturing. |
| `최소화하면 트레이로 숨기기` | Minimizing hides the window in the tray. When off, it stays in the taskbar. |
| `다른 창을 클릭하면 트레이로 숨기기` | Hides the editor window when you click another window. |
| `캡처 후` (after capture) | Edit over the screen (default), open the editor window, or process without a window, which only copies, auto-saves, and shows a notification. |
| `그리기`, `형광펜`, `모자이크` | Default colors and widths for drawing, highlighter, and mosaic, with a preview. |
| `텍스트` (text) | The font, size, and color new text starts with. |
| `저장 위치` (save location) | The auto-save folder, `Pictures\Screenshots` by default. |

**Auto-save** (`자동 저장`) is a switch at the top of the editor window. It is on for new installs.

Settings are saved as `config.json` next to the executable. If that file cannot be read, it is kept as `config.broken-<time>.json` and the app starts with default settings.

## Troubleshooting

- **The hotkey does nothing:** check that the app is in the tray. If it is, another program may be using the same keys; try a different hotkey.
- **`PrintScreen` opens the Snipping Tool:** press `끄고 InstantCapture로 쓰기` under `일반` in the settings. If it still opens, sign out of Windows and back in.
- **The hotkey captures without letting you select:** turn off `기억한 좌표를 바로 캡처하기` in the settings.
- **Window or scroll capture fails:** check that `instantcapture-window-helper.exe` is in the same folder. Protected video and windows running as administrator may not be capturable.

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
