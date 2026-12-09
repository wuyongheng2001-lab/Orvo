package workbench

import (
	_ "embed"
	"fmt"

	"github.com/wuyongheng2001-lab/Orvo/internal/hostbridge"
	"github.com/wuyongheng2001-lab/Orvo/internal/orvo"
)

// This reserved target is separate from the built-in Agent desktops. It
// shares their transport and lifecycle bookkeeping, never their display or unit.
const linuxSystemDesktopPlugin = "orvo-system"
const linuxSystemDesktopApp = "linux-desktop"

//go:embed linux-system-desktop-install.sh
var linuxSystemDesktopInstall string

//go:embed linux-system-desktop.sh
var linuxSystemDesktopSession string

func linuxSystemDesktopTarget(app string) (desktopAppTarget, bool) {
	if app != linuxSystemDesktopApp {
		return desktopAppTarget{}, false
	}
	return desktopAppTarget{
		plugin: linuxSystemDesktopPlugin,
		id:     desktopAppInstance(linuxSystemDesktopPlugin, linuxSystemDesktopApp),
		app: hostbridge.DesktopApp{
			ID: linuxSystemDesktopApp, Title: "Linux 桌面",
			Command: []string{"/usr/bin/xfce4-session"},
		},
	}, true
}

func isLinuxSystemDesktop(t desktopAppTarget) bool {
	return t.plugin == linuxSystemDesktopPlugin && t.app.ID == linuxSystemDesktopApp
}

func linuxSystemDesktopInstallScript() string {
	t, _ := linuxSystemDesktopTarget(linuxSystemDesktopApp)
	return orvo.ToolInstallPrelude() + orvo.DesktopAppSupportScript() +
		"\napp_id=" + t.id + "\napp_dependencies='" + orvo.DesktopAppDependencies + "'\n" + linuxSystemDesktopInstall
}

// Xfce owns XSettings through xfsettingsd rather than xsettingsd. Adjust only
// this session's xfconf channel and then reuse the existing RandR mode handling.
func linuxSystemDesktopResizeScript(id string, width, height int, scale string) string {
	run := "/run/desktop-" + id
	prelude := fmt.Sprintf(`systemctl is-active --quiet desktop-%s.service
export DISPLAY=":$(cat %s/display)" XAUTHORITY=%s/Xauthority
export XDG_RUNTIME_DIR=%s XDG_CONFIG_HOME="$HOME/.local/share/desktop-apps/%s/config"
export DBUS_SESSION_BUS_ADDRESS="$(cat %s/bus-address)"
exec 8>%s/density.lock
flock 8
density=%s
density=${density:-$(cat %s/base-display-scale)}
dpi=$(awk -v scale="$density" 'BEGIN {printf "%%.0f", scale * 96}')
xfconf-query -c xsettings -p /Xft/DPI -s "$dpi" || xfconf-query -c xsettings -p /Xft/DPI -n -t int -s "$dpi"
printf '%%s\n' "$density" > %s/display-scale
`, id, run, run, run, id, run, run, scale, run, run)
	if scale != "" {
		prelude += "printf 'scale %s\\n' \"$density\"\n"
	}
	return displayResizeScript(run, prelude, "", "", width, height, "")
}
