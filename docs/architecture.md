# InstantCapture architecture

Last code audit: 2026-09-01. Updated for the 2026-12-25 reliability changes.

This living document describes the current working tree. The working tree contained substantial pre-existing, uncommitted development beyond `HEAD` during the audit; those changes were preserved and are included only where verified in code and tests.

## System overview

InstantCapture is a Windows-first desktop screen-capture and annotation application. The main executable and most UI/domain code are Go. Gio provides the application window, while direct Win32 integrations provide the tray, global shortcuts, native selection overlay, file dialogs, drag/drop, window discovery, and other Windows behavior. A separately built C++/WinRT helper performs WGC window and scroll capture.

## Package ownership

- `cmd/instantcapture`: CLI flags, smoke checks, single-instance startup, and Gio main-loop entry.
- `internal/app`: application bootstrap, DPI setup, and single-instance policy.
- `internal/ui`: main-window composition, event serialization, capture dispatch, settings, editor interaction, import/drop, filmstrip, tray, and shortcut behavior. `window.go` holds the state, main loop, and button dispatch; `captureflow.go`, `canvas.go`, `textedit.go`, `imagefiles.go`, `exports.go`, `settings.go`, `shortcuts.go`, `toolbar.go`, `toast.go`, `colors.go`, `colorpicker.go`, and `widgets.go` hold one concern each.
- `internal/capture`: display enumeration and screen-capture abstraction.
- `internal/workflow`: capture/edit state machine, virtual-screen stitching, crop state, bounded history, rendering requests, and save/copy operations.
- `internal/editor`: annotation models, validation, editor state, and render commands.
- `internal/exporter`: rendering, clipboard output, and image encoding.
- `internal/atomicfile`: same-directory temporary write plus atomic replacement, shared by image saves and configuration.
- `internal/nativeoverlay`: primary Win32 selection overlay and scroll-selection interaction.
- `internal/overlay`: Gio fallback selector and shared overlay options/selection state.
- `internal/platform/windows`: Windows API adapters, window targeting, helper invocation, dialogs, known folders, recycle bin, single-instance primitives, and drag/drop.
- `internal/hotkey` and `internal/tray`: global capture shortcut and CGO-free tray icon/message loop, including capture-completion balloon notifications while the main window remains hidden.
- `tools/window-capture-helper`: C++/WinRT WGC and scroll-stitching helper.
- `tools/makeicon`: generated application icon tooling.

Dependencies flow from the UI toward workflow/domain packages and platform adapters. The workflow and editor packages do not own windows or tray state.

## Startup and shutdown

1. The executable parses diagnostic flags and enables DPI awareness.
2. Normal GUI startup acquires a per-user named mutex. A second process activates the existing visible window and exits.
3. The app starts `internal/ui.RunMainWindow` and enters Gio's main loop.
4. The UI loads executable-adjacent JSON configuration, creates the workflow controller, and starts tray, global-hotkey, filmstrip, focus polling, and window-event handling.
5. UI state changes are serialized through the main select loop. Background operations report through buffered channels.
6. Context cancellation, tray Quit, or window destruction exits the loop; deferred cleanup waits for queued exports and stops the tray, hotkey registrar, and native resources.

## Capture flow

1. Capture startup captures each display into one virtual-screen image. If the main window is visible, or an app window left the screen within the last second, it first hides the window asynchronously, waits until it is no longer visible, and lets pending DWM composition settle; otherwise it captures immediately. The main window has its DWM transition animation turned off, because the fade-out stays visible to screen capture for up to about 190 ms after the window is hidden. An optional delay (`capture_delay`, or a one-shot 3 seconds) hides the window and shows a non-activating countdown that is excluded from capture; the hotkey ends it early.
2. Fullscreen mode commits the active monitor directly.
3. Region and freeform modes open the native Win32 overlay. Only native-overlay unavailability falls back to the Gio selector.
4. The screen outside an active rectangular region is dimmed while the selected interior is shown at original brightness. Native and Gio overlays must preserve this behavior consistently.
5. Window mode enumerates visible window targets, uses the native overlay for selection, attempts helper-based WGC capture, and falls back to a visible screen-region capture.
6. Scroll mode uses the native overlay only to select a window-local viewport region. The helper then owns each discrete wheel input, waits for measured movement and visual settlement, captures one accepted frame per step, detects the natural end, restores the original scroll position, and reuses the fixed/sticky-aware stitcher. The helper checks `Esc` before each step; a press restores the scroll position and returns `SCROLL_CANCELED`. The controller stays in the selection state until the result arrives because target coordinates are relative to that capture's virtual screen.
7. Remembered regions are stored as an unrestricted preset list in absolute Windows screen coordinates. One preset is active at a time, and the instant-capture hotkey can commit it directly from the virtual-screen snapshot without opening an overlay; the region must be fully covered by the current physical display rectangles. Pointing at a preset in Settings outlines it on screen with click-through windows that are excluded from capture.
8. `completeCapturedImage` picks the outcome. `quick_copy` copies without saving and overrides `after_capture`, which is `inplace`, `editor`, or `hidden`. Hidden outcomes copy, optionally save, notify through the tray, and end the capture; a failure opens the editor window.
9. In-place editing (`internal/ui/inplace.go`, `inplacebar.go`; both bars are built from `editBarTools` in `toolbar.go`) reuses the main Gio window: `platformwindows.WindowCover` strips its frame and stretches it, topmost, over the selected display while the frozen screen, dimmed exactly like the selection overlay, is the backdrop. The backdrop is a view into the captured screen buffer, which therefore stays in memory until in-place editing ends. The capture is copied immediately; saving waits until the user finishes so that copy-only never has to delete a file. The capture is released only after its copy or save succeeds. Captures that do not fit a display, such as scroll captures, use the editor window.

Beginning a capture suspends the current edit session (image, annotations, crop, and history) in the workflow controller. Moving the new image into the editor window drops it (`KeepCapture`); canceling, or finishing an in-place or hidden capture (`EndCapture`), restores it. The UI keeps the matching view, history, and source-file path alongside. A capture started from the tray returns to the tray when canceled. Freeform selections erase color as well as alpha outside the polygon, so opaque formats and alpha-ignoring clipboard readers never reveal it.

Capture-overlay `Esc` cancels selection and leaves the window as it was; right-click cancels it and opens the editor window. Both overlays report this. In the main window, unmodified `Esc` closes or cancels the active modal, editor, shortcut assignment, or canvas gesture and then hides the program to the tray. An active image rotation is canceled without hiding.

## Editing and output

The workflow controller owns the captured image, visible crop, selected screen coordinates, annotations, and a bounded 20-entry edit history. The UI owns transient gestures, text editing, pan/zoom, and canvas-view history. Export rendering applies the visible crop, annotations, mosaic/highlighter behavior, and optional output border.

Gio samples images bilinearly without mipmaps, so below 50% zoom the canvas draws a copy box-averaged by an integer factor (`internal/ui/imagescale.go`), cached per displayed bitmap and factor and released with the other transient caches. At whole-number zoom levels of 100% and above it uses nearest filtering; fractional zoom above 100% draws a nearest-enlarged copy by the next whole number that the GPU shrinks by less than 2x. Zoom ranges up to 6400%, and small captures open fitted to the canvas within that limit. The crop frame, its handles, and their hit band are sized in screen pixels at every zoom, and a dragged crop edge snaps to the pixel boundary nearest the pointer. The crop magnifier and rotation preview keep drawing the full-resolution bitmap.

Copy emits PNG or JPEG data plus a bitmap fallback. Save supports the formats implemented by the exporter and uses same-directory temporary files plus atomic replacement. While the editor is visible, rendering happens on the UI path and encoding, clipboard writes, and file writes run on one ordered worker (`internal/ui/exports.go`); completions return to the UI loop, and a completion applies a saved path only if the same image is still open. Captures that skip the editor export synchronously because the window is hidden and their failure handling decides whether to open it. Auto-save writes the cropped unannotated original. Imported, dropped, and clipboard images are decoded asynchronously with file-size and pixel-count limits.

## Image transforms

Image rotation/flip behavior is specified in [ADR-0001](adr/0001-flatten-image-transforms.md).

- `internal/workflow/transform.go` composes the existing preview, restricts it to the visible crop, and inverse-maps it into a new immutable RGBA bitmap. Exact quarter turns/flips preserve pixels; arbitrary integer degrees use premultiplied-alpha bilinear sampling with transparent surroundings and expanded bounds.
- The captured bitmap becomes the transformed composition, annotation lists are cleared, and the crop becomes the entire result. The existing 20-entry controller history restores the old bitmap, annotations, crop, and coordinate metadata. Popped history slots are zeroed to release otherwise-retained bitmap references.
- The output border remains an output setting, applied once after transformation; it is excluded from the flattened bitmap. Capture-time original auto-save remains unchanged. After a transform, `OriginalImage` refers to the new flattened editing base.
- The UI owns the rotation gesture and view-coordinate hit target, independent of the crop handles. Pointer grab tracks release outside the image; angle changes are rounded to degrees. During the gesture, Gio rotates the cached composition clipped to the current crop, without creating a CPU bitmap per frame or controller history. The output border is omitted until commit. Escape, pointer cancellation, secondary press, image replacement, and transient-cache release discard the gesture.
- Commit allocates one result and records one controller/UI history step; the view resets and undo restores its previous zoom/pan. Save/copy use the same committed rendering. The result allocation is limited to 64 million pixels before composing. A gesture has no separate retained image cache. Existing cache release and delayed OS-memory cleanup remain in use; large transforms execute synchronously on the UI event path.

## Persistence and integrations

- Configuration is JSON next to the executable, replaced atomically, and merged with defaults on load. A file that cannot be read or parsed is renamed to `config.broken-<time>.json` so saving defaults cannot destroy it. It includes the saved-region preset list, active preset, whether the hotkey uses it, the after-capture action, and quick copy mode. The former single-region field is migrated into the preset list on load.
- The default save location resolves through Windows known folders.
- The filmstrip scans the save folder, loads thumbnails on workers, and sends deletion through the Windows recycle bin. List thumbnails are decoded to their on-screen box in physical pixels; the hover preview decodes only the hovered file, on its own worker, and keeps that single image until transient caches are released. Both are produced at their display size: reductions use a box pre-pass followed by Catmull-Rom, and images smaller than the box are nearest-enlarged by a whole number and then bilinearly shrunk by less than 2x so pixels stay sharp blocks.
- The native helper is a hidden, timeout-bound child process that exchanges JSON metadata and temporary PNG files. `INSTANTCAPTURE_WINDOW_HELPER` can override helper discovery and is an executable trust boundary.

## Concurrency boundaries

- Gio UI mutations occur on the main event path.
- Capture, helper execution, image decoding, folder scans, thumbnail generation, and recycle operations use goroutines and channels.
- The tray runs an OS-thread-locked Win32 message loop and adds its icon again on `TaskbarCreated`, which Explorer broadcasts after a restart.
- Image encoding, clipboard writes, and saves from the visible editor run on a single export worker.
- `WindowCover` calls send messages to the Gio window thread, which waits for the UI loop to handle its events. They run on a second ordered worker; calling them from the UI loop would deadlock.
- OLE drag/drop registration is performed against the native Gio window handle.

## Runtime and security constraints

- The product targets Windows 10 or later, runs as the invoking user, and uses per-monitor-v2 DPI awareness.
- Protected content, secure desktops, elevated-process boundaries, minimized/cloaked windows, and unsupported renderer paths may not be capturable. The application does not bypass those controls.
- Scroll capture and helper execution use bounded steps, frames, timeouts, and output validation.
- Generated executables, resource objects, build trees, temporary images, and runtime configuration are not architecture sources.

## Verification

Final verification and packaging use `build.cmd`. It runs Go tests and the native helper tests, builds both executables into `dist/`, and removes intermediate compiler/resource files. The resource generator is pinned (`go-winres@v0.3.3`). `winres.json` is the only version declaration; `tools/version.ps1` reads it for the executable and the release name. `package.cmd` runs `build.cmd`, then `tools/package-release.ps1` zips an explicit file list (both executables, README, `LICENSE`, `THIRD_PARTY_NOTICES.md`) into git-ignored `release/` with a SHA-256 file, so the executable-adjacent runtime `config.json` is never shipped. `tools/third-party-notices.ps1` regenerates the notices from the modules linked into the Windows executable. Release binaries are not code-signed. GUI capture appearance and tray integration require a Windows manual smoke check in addition to automated tests.
