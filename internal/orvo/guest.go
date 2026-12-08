package orvo

import (
	"al.essio.dev/pkg/shellescape"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/wuyongheng2001-lab/Orvo/internal/diagnostics"
	"github.com/wuyongheng2001-lab/Orvo/internal/version"
)

//go:embed guest-setup.sh
var guestDependencies string

//go:embed guest-services.sh
var guestServices string

//go:embed guest-wait-services.py
var guestWaitServices string

const claudeAccountHelper = "" // retired upstream compatibility symbol

//go:embed client_runtime.py
var ClientRuntimeHelper string

func clientRuntimeScript() string {
	return "sudo install -d -m 0755 /usr/local/libexec\nsudo tee /usr/local/bin/client_runtime.py >/dev/null <<'CLIENT_RUNTIME'\n" + ClientRuntimeHelper + "\nCLIENT_RUNTIME\nsudo chmod 0644 /usr/local/bin/client_runtime.py\n"
}

func claudeAccountScript() string { return clientRuntimeScript() }

//go:embed guest-audio.sh
var guestAudio string

//go:embed guest-audio-input.py
var guestAudioInput string

func guestAudioInputScript() string {
	return "sudo tee /usr/local/libexec/audio-input >/dev/null <<'ORVO_AUDIO_INPUT'\n" + guestAudioInput + "\nORVO_AUDIO_INPUT\nsudo chmod 0755 /usr/local/libexec/audio-input\n"
}

//go:embed guest-memory.sh
var guestMemory string

//go:embed novnc-patch.py
var novncPatch string

//go:embed clipboard.js
var clipboardJS string

//go:embed browser-vault.mjs
var browserVault string

//go:embed browser-agent.mjs
var browserAgent string

//go:embed browser-homepage.mjs
var browserHomepage string

//go:embed browser-visibility.mjs
var browserVisibility string

//go:embed browser-wheel.mjs
var browserWheel string

//go:embed display-density.mjs
var displayDensity string

//go:embed display-governor.py
var displayGovernor string

func displayGovernorScript() string {
	return "sudo install -d -m 0755 /usr/local/libexec\n" +
		"sudo tee /usr/local/libexec/display-governor >/dev/null <<'ORVO_DISPLAY_GOVERNOR'\n" + displayGovernor + "\nORVO_DISPLAY_GOVERNOR\nsudo chmod 0755 /usr/local/libexec/display-governor\n"
}

//go:embed browser-phone.mjs
var phoneBrowser string

//go:embed browser-phone-network.mjs
var phoneBrowserNetwork string

//go:embed browser-private.mjs
var browserPrivate string

//go:embed browser-cookies.mjs
var browserCookies string

//go:embed browser-extensions.mjs
var browserExtensions string

//go:embed browser-history.mjs
var browserHistory string

//go:embed browser-extension-archive.py
var browserExtensionArchive string

//go:embed browser-clipboard.mjs
var browserClipboard string

//go:embed split-extension/manifest.json
var splitManifest string

//go:embed split-extension/control.html
var splitPage string

//go:embed split-extension/settings.html
var browserSettingsPage string

//go:embed split-extension/control.js
var splitControl string

func splitExtensionScript() string {
	return "split_directory=/usr/local/lib/orvo-split\nsudo install -d -m 0755 \"$split_directory\"\n" +
		"sudo tee \"$split_directory\"/manifest.json >/dev/null <<'ORVO_MANIFEST'\n" + splitManifest + "\nORVO_MANIFEST\n" +
		"sudo tee \"$split_directory\"/control.html >/dev/null <<'ORVO_HTML'\n" + splitPage + "\nORVO_HTML\n" +
		"sudo tee \"$split_directory\"/settings.html >/dev/null <<'ORVO_SETTINGS_HTML'\n" + browserSettingsPage + "\nORVO_SETTINGS_HTML\n" +
		"sudo tee \"$split_directory\"/control.js >/dev/null <<'ORVO_CONTROL'\n" + splitControl + "\nORVO_CONTROL\n"
}

func browserClipboardScript() string {
	return sharedClipboardScript() + "sudo tee /usr/local/lib/browser-clipboard.mjs >/dev/null <<'ORVO_BROWSER_CLIPBOARD'\n" + browserClipboard + "\nORVO_BROWSER_CLIPBOARD\n"
}

//go:embed browser-audit.mjs
var browserAudit string

//go:embed device-observation.mjs
var deviceObservation string

func deviceObservationScript() string {
	return "sudo tee /usr/local/lib/device-observation.mjs >/dev/null <<'ORVO_DEVICE_OBSERVATION'\n" + deviceObservation + "\nORVO_DEVICE_OBSERVATION\n"
}

//go:embed browser-downloads.mjs
var browserDownloads string

//go:embed browser-uploads.mjs
var browserUploads string

//go:embed editor-migrate.py
var editorMigrate string

//go:embed save-download.py
var saveDownload string

//go:embed image-input.py
var imageInput string

//go:embed desktop-files.py
var desktopFiles string

//go:embed desktop-downloads.py
var desktopDownloads string

//go:embed native-ime.py
var nativeIME string

//go:embed native-ime-session.sh
var nativeIMESession string

//go:embed native-input.mjs
var nativeInputClient string

func nativeInputScript() string {
	return "\nsudo tee /usr/local/libexec/native-input >/dev/null <<'ORVO_NATIVE_INPUT'\n" + nativeIME + "\nORVO_NATIVE_INPUT\nsudo chmod 0755 /usr/local/libexec/native-input\n" +
		"sudo tee /usr/local/libexec/input-session >/dev/null <<'ORVO_INPUT_SESSION'\n" + nativeIMESession + "\nORVO_INPUT_SESSION\nsudo chmod 0755 /usr/local/libexec/input-session\n" +
		"sudo tee /usr/local/lib/native-input.mjs >/dev/null <<'ORVO_INPUT_CLIENT'\n" + nativeInputClient + "\nORVO_INPUT_CLIENT\n" +
		"printf 'orvo-browser ALL=(orvo) NOPASSWD: /usr/local/libexec/native-input --request, /usr/local/libexec/native-input --relay\\n' | sudo tee /etc/sudoers.d/native-input >/dev/null\nsudo chmod 0440 /etc/sudoers.d/native-input\n"
}

func fileInputScript() string {
	return "\nsudo tee /usr/local/libexec/desktop-files >/dev/null <<'ORVO_DESKTOP_FILES'\n" + desktopFiles + "\nORVO_DESKTOP_FILES\nsudo chmod 0755 /usr/local/libexec/desktop-files\n" +
		"sudo tee /usr/local/lib/desktop-downloads.py >/dev/null <<'ORVO_DESKTOP_DOWNLOADS'\n" + desktopDownloads + "\nORVO_DESKTOP_DOWNLOADS\n" +
		"sudo tee /usr/local/libexec/save-download >/dev/null <<'ORVO_DESKTOP_DOWNLOAD_COPY'\n" + saveDownload + "\nORVO_DESKTOP_DOWNLOAD_COPY\nsudo chmod 0755 /usr/local/libexec/save-download\n"
}

func imageInputScript() string {
	return nativeInputScript() + fileInputScript() + "\nsudo tee /usr/local/libexec/image-input >/dev/null <<'ORVO_IMAGE_INPUT'\n" + imageInput + "\nORVO_IMAGE_INPUT\nsudo chmod 0755 /usr/local/libexec/image-input\n"
}

func phoneBrowserScript() string {
	return "\nsudo tee /usr/local/lib/browser-phone.mjs >/dev/null <<'PHONE_BROWSER_MODULE'\n" + phoneBrowser + "\nPHONE_BROWSER_MODULE\n" +
		"sudo tee /usr/local/lib/browser-phone-network.mjs >/dev/null <<'PHONE_NETWORK_MODULE'\n" + phoneBrowserNetwork + "\nPHONE_NETWORK_MODULE\n"
}

func browserServices() string {
	// Earlier versions installed an unused Tailscale stdio client here.
	return "sudo rm -f /usr/local/lib/tailnet-client.mjs\n" + deviceObservationScript() + "sudo tee /usr/local/lib/wait-services.py >/dev/null <<'ORVO_WAIT_SERVICES'\n" + guestWaitServices + "\nORVO_WAIT_SERVICES\n" + toolInstallFunctions() + "\n" + "sudo tee /usr/local/lib/browser-homepage.mjs >/dev/null <<'ORVO_BROWSER_HOMEPAGE'\n" + browserHomepage + "\nORVO_BROWSER_HOMEPAGE\nsudo tee /usr/local/lib/browser-visibility.mjs >/dev/null <<'ORVO_BROWSER_VISIBILITY'\n" + browserVisibility + "\nORVO_BROWSER_VISIBILITY\nsudo tee /usr/local/lib/browser-wheel.mjs >/dev/null <<'ORVO_BROWSER_WHEEL'\n" + browserWheel + "\nORVO_BROWSER_WHEEL\nsudo tee /usr/local/lib/display-density.mjs >/dev/null <<'ORVO_DISPLAY_DENSITY'\n" + displayDensity + "\nORVO_DISPLAY_DENSITY\n" + displayGovernorScript() + PhoneDesktopProvisionScript() + phoneBrowserScript() + "\nsudo tee /usr/local/lib/browser-extensions.mjs >/dev/null <<'ORVO_BROWSER_EXTENSIONS'\n" + browserExtensions + "\nORVO_BROWSER_EXTENSIONS\n" + "\nsudo tee /usr/local/lib/browser-history.mjs >/dev/null <<'ORVO_BROWSER_HISTORY'\n" + browserHistory + "\nORVO_BROWSER_HISTORY\n" + "\nsudo tee /usr/local/lib/browser-extension-archive.py >/dev/null <<'ORVO_EXTENSION_ARCHIVE'\n" + browserExtensionArchive + "\nORVO_EXTENSION_ARCHIVE\n" + "\nsudo tee /usr/local/lib/browser-private.mjs >/dev/null <<'ORVO_BROWSER_PRIVATE'\n" + browserPrivate + "\nORVO_BROWSER_PRIVATE\n" + "\nsudo tee /usr/local/lib/browser-cookies.mjs >/dev/null <<'ORVO_BROWSER_COOKIES'\n" + browserCookies + "\nORVO_BROWSER_COOKIES\n" + "\nsudo tee /usr/local/lib/browser-vault.mjs >/dev/null <<'ORVO_BROWSER_VAULT'\n" + browserVault + "\nORVO_BROWSER_VAULT\n" + guestMemory + "\n" + GuestDiskGrowScript + "\n" + guestDiagnostics() + guestAudioInputScript() + guestAudio + "\n" + guestOpenScript() + splitExtensionScript() + browserClipboardScript() + imageInputScript() + "\nsudo tee /usr/local/lib/browser-uploads.mjs >/dev/null <<'ORVO_BROWSER_UPLOADS'\n" + browserUploads + "\nORVO_BROWSER_UPLOADS\n" + guestServices + "\nsudo tee /usr/local/lib/browser-downloads.mjs >/dev/null <<'ORVO_BROWSER_DOWNLOADS'\n" + browserDownloads + "\nORVO_BROWSER_DOWNLOADS\n" + "\nsudo tee /usr/local/libexec/editor-migrate >/dev/null <<'ORVO_EDITOR_MIGRATE'\n" + editorMigrate + "\nORVO_EDITOR_MIGRATE\nsudo chmod 0755 /usr/local/libexec/editor-migrate\n" + "\nsudo tee /usr/local/libexec/apply-theme >/dev/null <<'ORVO_APPLY_THEME'\n" + GuestThemeScript + "\nORVO_APPLY_THEME\nsudo chmod 0755 /usr/local/libexec/apply-theme\n" + "\nsudo tee /usr/local/lib/browser-audit.mjs >/dev/null <<'ORVO_BROWSER_AUDIT'\n" + browserAudit + "\nORVO_BROWSER_AUDIT\n" + "\nsudo tee /usr/local/lib/browser-agent.mjs >/dev/null <<'ORVO_BROWSER_AGENT'\n" + browserAgent + "\nORVO_BROWSER_AGENT\n" + "sudo tee /usr/local/libexec/save-download >/dev/null <<'ORVO_DOWNLOAD_HELPER'\n" + saveDownload + "\nORVO_DOWNLOAD_HELPER\nsudo chmod 0755 /usr/local/libexec/save-download\nprintf 'orvo-browser ALL=(root) NOPASSWD: /usr/local/libexec/save-download *\\n' | sudo tee /etc/sudoers.d/save-download >/dev/null\nsudo chmod 0440 /etc/sudoers.d/save-download\n" + "\nsudo python3 - \"$orvo_novnc_root\" <<'ORVO_NOVNC_PATCH'\n" + novncPatch + "\nORVO_NOVNC_PATCH\n" + "\nsudo tee \"$orvo_novnc_root/orvo-clipboard.js\" >/dev/null <<'ORVO_CLIPBOARD_JS'\n" + clipboardJS + "\nORVO_CLIPBOARD_JS\n" + `sudo python3 - <<'PYCODE'
from pathlib import Path
import re
p = Path("/usr/share/novnc/vnc.html")
s = p.read_text()
tag = '<script type="module" src="orvo-clipboard.js?orvo=8"></script>'
pattern = r'<script type="module" src="orvo-clipboard\.js(?:\?orvo=\d+)?"></script>'
if re.search(pattern, s):
    s = re.sub(pattern, lambda _: tag, s)
else:
    s = s.replace("</body>", tag + "\n</body>")
p.write_text(s)
PYCODE
`
}

var GuestSetup = APTBootstrapScript + "\n" + guestDependencies + "\n" + browserServices()

//go:embed editor-theme.json
var editorTheme string

//go:embed guest-theme.py
var GuestThemeScript string

// guestMigrationScript moves environments installed by earlier versions to
// the current names. It is the only place those names remain.
//
//go:embed guest-migrate.sh
var guestMigrate string

// dataRelocation gives the user's data directory its current name. It runs
// as the work account, first, so that a failure stops the update before
// anything else changes.
//
//go:embed data-relocate.py
var dataRelocation string

var guestMigrationScript = "python3 -I - \"$HOME\" \"$(date -u +%Y%m%dT%H%M%SZ)\" <<'DATA_RELOCATE'\n" + dataRelocation + "\nDATA_RELOCATE\n" + guestMigrate

// guestLegacyCleanup removes what earlier versions installed under former
// names once no process started before the update can still use it.
//
//go:embed guest-legacy-cleanup.sh
var guestLegacyCleanup string

//go:embed guest-start.sh
var guestStart string

//go:embed guest-env.sh
var guestEnv string

//go:embed tool-versions.env
var toolVersions string

//go:embed tool-download.py
var toolDownload string

//go:embed guest-tools.sh
var guestTools string

//go:embed debian-mirrors.sh
var DebianMirrorsScript string

//go:embed apt-bootstrap.sh
var aptBootstrap string

// APTBootstrapScript preserves the temporary maintenance proxy through sudo.
var APTBootstrapScript = "set -e\nsudo env APT_CONFIG=\"${ORVO_APT_CONFIG:-/dev/null}\" sh -se <<'ORVO_APT_BOOTSTRAP'\n" + aptBootstrap + "\nORVO_APT_BOOTSTRAP\n"

// DebianPrepareScript runs before Lima's own dependency installation as well
// as Orvo setup. Its version check also covers previously created guests.
var DebianPrepareScript = DebianPrepareScriptFor("")

// DebianMirrorEnv carries the workbench's Debian source choice to the host
// orvo CLI. It stays on the host: the guest receives the validated value as
// a non-exported shell variable of the preparation script. The cloud image
// build's ORVO_DEBIAN_MIRROR names a mirror URL instead, hence the distinct
// name.
const DebianMirrorEnv = "ORVO_DEBIAN_MIRROR_ORDER"

// GuestThemeEnv carries the workbench's resolved light/dark variant into guest startup scripts.
const GuestThemeEnv = "ORVO_GUEST_THEME"

// InstallTLS12Env carries the user's explicit opt-in TLS 1.2 compatibility
// switch to the host orvo CLI. It stays on the host; when set to "1", setup
// and tool-update subshells create a temporary CURL_HOME capped at TLS 1.2 so
// curl avoids proxy egresses that drop TLS 1.3 ClientHello packets. It defaults
// to off and never alters runtime browsing or API traffic.
const InstallTLS12Env = "ORVO_INSTALL_TLS12_COMPAT"

// InstallTLS12Prelude configures a temporary curl config capped at TLS 1.2 for
// the current install or tool-update shell when enabled is true. When false
// (the default), it emits nothing so TLS 1.3 stays active.
func InstallTLS12Prelude(enabled bool) string {
	if !enabled {
		return ""
	}
	return `_curl_compat_home="$(mktemp -d)"
printf 'tls-max = "1.2"\n' > "$_curl_compat_home/.curlrc"
export CURL_HOME="$_curl_compat_home"
trap 'rm -rf "$_curl_compat_home"' EXIT
`
}

// ValidDebianMirror reports whether preference names a Debian source policy:
// "auto" (official first), "official" (pinned), or "nju" / "ustc" (that
// domestic mirror first, the other next, the official source last).
func ValidDebianMirror(preference string) bool {
	switch preference {
	case "auto", "official", "nju", "ustc":
		return true
	}
	return false
}

func debianMirrorChoice(preference string) string {
	if !ValidDebianMirror(preference) {
		return ""
	}
	return "debian_mirror_choice=" + preference + "\n"
}

// DebianPrepareScriptFor pins the source policy for this run. An empty or
// unknown preference keeps the guest's saved choice or its default probe.
func DebianPrepareScriptFor(preference string) string {
	return "#!/bin/sh\n" + APTBootstrapScript + "\n" + debianMirrorChoice(preference) + DebianMirrorsScript
}

//go:embed chromium-download.py
var chromiumDownload string

func toolInstallFunctions() string {
	return toolVersions + `
orvo_curl_download() {
  ORVO_SETUP_PROGRESS="${ORVO_SETUP_PROGRESS:-}" python3 - "$@" <<'ORVO_DOWNLOAD_IDLE'
` + toolDownload + `
ORVO_DOWNLOAD_IDLE
}
` + guestTools + `
orvo_install_chromium() {
  orvo_cache_chromium --no-install-recommends chromium chromium-l10n
  sudo env DEBIAN_FRONTEND=noninteractive APT_CONFIG="${ORVO_APT_CONFIG:-/dev/null}" apt-get install -y --no-install-recommends chromium chromium-l10n </dev/null
}
`
}

func ToolInstallPrelude() string {
	return toolInstallFunctions() + `
orvo_cache_chromium() {
  local status=0
  sudo env APT_CONFIG="${ORVO_APT_CONFIG:-}" ORVO_SETUP_PROGRESS="${ORVO_SETUP_PROGRESS:-}" /usr/bin/python3 -I - "$@" <<'ORVO_CHROMIUM_DOWNLOAD' || status=$?
` + chromiumDownload + `
ORVO_CHROMIUM_DOWNLOAD
  if (( status >= 128 )); then return "$status"; fi
  if (( status != 0 )); then echo 'Chromium mirror prefetch unavailable; continuing with APT.' >&2; fi
}
`
}

func RequiredToolVersions() map[string]string {
	// Applications installed by the user are neither required nor managed by
	// environment maintenance, including code-server and agent CLIs.
	return map[string]string{"chromium": "Debian security repository"}
}

func ToolsUpdateScript() string { return ToolsUpdateScriptFor(false) }

func ToolsUpdateScriptFor(tls12Compat bool) string {
	return "set -euo pipefail\nexport PATH=\"$HOME/.local/bin:$PATH\"\n" + InstallTLS12Prelude(tls12Compat) + `
sudo env DEBIAN_FRONTEND=noninteractive dpkg --configure -a </dev/null
` + APTBootstrapScript + ToolInstallPrelude() + `
sudo env DEBIAN_FRONTEND=noninteractive APT_CONFIG="${ORVO_APT_CONFIG:-/dev/null}" apt-get update </dev/null
orvo_install_chromium
sudo env DEBIAN_FRONTEND=noninteractive APT_CONFIG="${ORVO_APT_CONFIG:-/dev/null}" apt-get install -y --no-install-recommends python3-xlib </dev/null || echo 'python3-xlib is unavailable; displays keep their full refresh rate.' >&2
sudo env DEBIAN_FRONTEND=noninteractive APT_CONFIG="${ORVO_APT_CONFIG:-/dev/null}" apt-get install -y --no-install-recommends xsettingsd </dev/null || echo 'xsettingsd is unavailable; displays keep their configured density.' >&2
printf 'Orvo runtime packages are ready; applying environment components.\n'
`
}

func (c Config) EnvironmentScript() string {
	env := fmt.Sprintf("ORVO_TZ=%s\nORVO_LOCALE=%s\nexport BROWSER_LANG=%s\n", shellescape.Quote(c.Timezone), shellescape.Quote(c.Locale), shellescape.Quote(c.BrowserLanguage))
	if theme := os.Getenv(GuestThemeEnv); theme == "light" || theme == "dark" {
		env += fmt.Sprintf("GUEST_THEME=%s\n", shellescape.Quote(theme))
	}
	return env + guestEnv
}

func (c Config) StartScript() string {
	body := c.EnvironmentScript() + "\n" + componentStartScript()
	return c.GuestProfile.Linux(markGuestStart(body))
}

func (c Config) SetupScript() string { return c.GuestProfile.Linux(GuestSetup) }

// clearAccountComment empties the work account's comment field. Environments
// created by earlier versions copied the host account's full name into it.
// Only the comment changes; the account, its groups and home stay as they are.
const clearAccountComment = `account_name=$(id -un)
if [ -n "$(getent passwd "$account_name" | cut -d: -f5)" ]; then sudo usermod -c '' "$account_name" || echo 'The account comment could not be cleared.' >&2; fi
unset account_name
`

func componentStartScript() string {
	return clearAccountComment + APTBootstrapScript + "\n" + guestMigrationScript + "\n" + clientRuntimeScript() + browserServices() + "\nsudo tee /etc/workbench/editor-theme.json >/dev/null <<'ORVO_EDITOR_THEME'\n" + editorTheme + "\nORVO_EDITOR_THEME\nif systemctl is-active --quiet code-editor.service; then sudo systemctl stop code-editor.service; fi\n" + guestStart + "\n" + guestLegacyCleanup
}

func markGuestStart(body string) string {
	manifest, _ := json.Marshal(RequiredGuestManifest())
	// Keep the last successful manifest, but invalidate it durably before any
	// component changes. An interrupted start must be replayed, never accepted.
	return `set -euo pipefail
sudo python3 - <<'ORVO_COMPONENT_UPDATE'
from pathlib import Path
import os
p=Path('/etc/workbench/components.updating')
p.parent.mkdir(parents=True,exist_ok=True)
with p.open('w') as f:
 f.flush();os.fsync(f.fileno())
fd=os.open(p.parent,os.O_RDONLY)
try: os.fsync(fd)
finally: os.close(fd)
ORVO_COMPONENT_UPDATE
(
` + body + `
)
sudo python3 - <<'ORVO_COMPONENT_MANIFEST'
from pathlib import Path
import os,tempfile
p=Path('/etc/workbench/components.json')
directory=os.open(p.parent,os.O_RDONLY)
name=None
try:
 fd,name=tempfile.mkstemp(prefix='.components-',dir=p.parent)
 with os.fdopen(fd,'w') as f:
  f.write(` + fmt.Sprintf("%q", string(manifest)) + `)
  os.chmod(name,0o644)
  f.flush();os.fsync(f.fileno())
 os.replace(name,p)
 os.fsync(directory)
 legacy=p.parent.with_name('orvo')/'components.updating'
 try: legacy.unlink()
 except FileNotFoundError: pass
 else:
  legacy_directory=os.open(legacy.parent,os.O_RDONLY)
  try: os.fsync(legacy_directory)
  finally: os.close(legacy_directory)
 p.with_suffix('.updating').unlink(missing_ok=True)
 os.fsync(directory)
finally:
 if name is not None and os.path.exists(name): os.unlink(name)
 os.close(directory)
ORVO_COMPONENT_MANIFEST
`
}

type GuestManifest struct {
	Protocol   int    `json:"protocol"`
	Revision   string `json:"revision"`
	AppVersion string `json:"app_version"`
	Updating   bool   `json:"updating,omitempty"`
}

var guestRevision = sync.OnceValue(func() string {
	payload := strings.Join([]string{"orvo-guest-protocol-1", guestDependencies, guestEnv, componentStartScript(), ToolInstallPrelude()}, "\x00")
	return fmt.Sprintf("%x", sha256.Sum256([]byte(payload)))
})

func RequiredGuestManifest() GuestManifest {
	return GuestManifest{Protocol: 1, Revision: guestRevision(), AppVersion: version.Version}
}

func (m GuestManifest) Current() bool {
	required := RequiredGuestManifest()
	return !m.Updating && m.Protocol == required.Protocol && m.Revision == required.Revision
}

func guestDiagnostics() string {
	return "sudo tee /usr/local/libexec/service-log >/dev/null <<'ORVO_LOG_RUN'\n" + diagnostics.GuestRunner() + "\nORVO_LOG_RUN\nsudo chmod 0755 /usr/local/libexec/service-log\n" + `sudo install -d -m 0755 /etc/systemd/journald@services.conf.d
sudo tee /etc/systemd/journald@services.conf.d/limits.conf >/dev/null <<'ORVO_JOURNAL'
[Journal]
Storage=persistent
SystemMaxUse=10M
SystemMaxFileSize=1M
RuntimeMaxUse=10M
RuntimeMaxFileSize=1M
MaxRetentionSec=14day
MaxFileSec=1day
RateLimitIntervalSec=30s
RateLimitBurst=200
ORVO_JOURNAL
sudo systemctl try-restart systemd-journald@services.service
`
}
