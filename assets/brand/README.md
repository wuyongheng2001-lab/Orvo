# Orvo · 序间

The selected identity is the blue and graphite pair of independent workspace
planes. `orvo.svg` is the single editable source. Its `data-tray-viewbox` sets
the tighter framing for notification-area icons.

`scripts/generate-brand-assets.mjs` exports source assets only:

- `packaging/windows/Orvo.ico`: window, taskbar, shortcut and installer icon.
- `OrvoTrayLight.ico` / `OrvoTrayDark.ico`: the same mark with contrasting tray
  colors. The Windows host reads the system taskbar theme and refreshes on theme
  changes; it does not change the user's theme.
- `ui/src/logo.png`: shared by the sidebar, initialization and other app headers.
- `ui/public/cage.png`: favicon; its historical URL is retained for compatibility.
- `logo.png` and the PNG previews beside this file.

Each ICO includes 16, 24, 32, 48, 64, 128 and 256 pixel frames. Small frames are
32-bit DIBs with transparency masks; the 256 pixel frame is PNG. All variants
are rendered directly from the SVG, rather than resizing a screenshot.

To regenerate using Playwright and an installed Chromium/Edge browser:

```powershell
node scripts/generate-brand-assets.mjs --playwright=C:/path/to/playwright/index.mjs --browser=C:/path/to/msedge.exe
node scripts/generate-brand-assets.mjs --check
```

The local developer checkout also finds Playwright in `../qa/node_modules`.
`assets.json` records the master and output SHA256 hashes; `--check` performs a
read-only consistency check. This command does not build, package, install or
restart the application.

User-facing labels live in `ui/src/branding.mjs` and
`desktop/windows/Branding.cs`. Translation keys, filenames (`Cage.exe`), CLI,
configuration paths, ownership markers and communication protocols keep their
existing names so that the current independent installation remains compatible.
Upstream attribution and licenses are retained.
