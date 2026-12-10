#!/bin/bash
# One persistent full desktop for the workspace user, beside all Agent displays.
set -euo pipefail
umask 077
id=$1
action=$2
[[ $id =~ ^[0-9a-f]{24}$ ]]
unit="desktop-$id"
runtime="/run/$unit"
base="$HOME/.local/share/desktop-apps/$id"
mkdir -p "$base"
exec 9>"$base/launch.lock"
flock -w 55 9
if [[ $action == stop ]]; then
  if systemctl is-active --quiet "$unit.service"; then
    sudo systemctl stop "$unit.service" 2>/dev/null || if systemctl is-active --quiet "$unit.service"; then
      echo 'Linux 桌面未能停止，请重试。' >&2; exit 1
    fi
  fi
  exit 0
fi
[[ $action == start ]] || exit 2
. /usr/local/lib/desktop-start.sh
desktop_wait_for_stop "$unit.service"
if systemctl is-active --quiet "$unit.service"; then exit 0; fi
python3 -I - "/usr/local/lib/desktop-apps/$id/app.json" <<'CHECK'
import json, os, sys
try:
    r = json.load(open(sys.argv[1]))
    assert r.get("session") == "xfce" and r.get("command") == ["/usr/bin/xfce4-session"]
    assert os.access("/usr/bin/xfce4-session", os.X_OK)
except (OSError, ValueError, AssertionError):
    sys.exit("请先安装或修复 Linux 桌面。")
CHECK
sudo systemctl reset-failed "$unit.service" 2>/dev/null || :
program=$(mktemp "$base/session.XXXXXX")
ok=
trap 'if [[ -z "$ok" ]]; then sudo systemctl stop "$unit.service" >/dev/null 2>&1 || :; fi; rm -f -- "$program"' EXIT
cat > "$program" <<'SESSION'
set -euo pipefail
umask 077
base=$1
export XDG_RUNTIME_DIR="$RUNTIME_DIRECTORY"
unset RUNTIME_DIRECTORY INVOCATION_ID JOURNAL_STREAM SYSTEMD_EXEC_PID MANAGERPID
app=
on_term() {
  if [[ -n "$app" ]]; then kill -TERM "$app" 2>/dev/null || :; fi
  if [[ -f "$XDG_RUNTIME_DIR/stopping" ]]; then exit 0; fi
  trap - TERM
  kill -TERM "$$"
}
trap on_term TERM
export PATH=/usr/local/bin:/usr/bin:/bin
# Xfce's default browser launcher runs sensible-browser without a URL.
# Give it Chromium in this display instead of Orvo's URL handler.
export BROWSER=/usr/bin/chromium
export XDG_CONFIG_HOME="$base/config" XDG_CACHE_HOME="$base/cache"
export XDG_CURRENT_DESKTOP=XFCE XDG_SESSION_DESKTOP=xfce XDG_SESSION_TYPE=x11
mkdir -p "$XDG_CONFIG_HOME" "$XDG_CACHE_HOME"
export XAUTHORITY="$XDG_RUNTIME_DIR/Xauthority"
touch "$XAUTHORITY"
cookie=$(mcookie)
xauth -f "$XAUTHORITY" add :0 . "$cookie"
od -An -N4 -tx1 /dev/urandom | tr -d ' \n' > "$XDG_RUNTIME_DIR/password"
tigervncpasswd -f < "$XDG_RUNTIME_DIR/password" > "$XDG_RUNTIME_DIR/vnc-password"
display_scale=2
if [[ -r /etc/workbench/display-scale && $(< /etc/workbench/display-scale) == 1.5 ]]; then display_scale=1.5; fi
printf '%s\n' "$display_scale" > "$XDG_RUNTIME_DIR/display-scale"
printf '%s\n' "$display_scale" > "$XDG_RUNTIME_DIR/base-display-scale"
geometry=$(awk -v s="$display_scale" 'BEGIN {printf "%dx%d", 1280*s, 800*s}')
Xtigervnc -displayfd 3 3>"$XDG_RUNTIME_DIR/display" -geometry "$geometry" -depth 24 \
  -rfbport -1 -rfbunixpath "$XDG_RUNTIME_DIR/vnc.sock" -rfbunixmode 0600 \
  -auth "$XAUTHORITY" -nolisten tcp -SecurityTypes VncAuth -PasswordFile "$XDG_RUNTIME_DIR/vnc-password" &
for _ in {1..100}; do test -s "$XDG_RUNTIME_DIR/display" && break; sleep .05; done
export DISPLAY=":$(cat "$XDG_RUNTIME_DIR/display")"
xauth -f "$XAUTHORITY" add "$DISPLAY" . "$cookie"
printf '%s' "$DBUS_SESSION_BUS_ADDRESS" > "$XDG_RUNTIME_DIR/bus-address"
dbus-update-activation-environment DISPLAY XAUTHORITY HOME XDG_RUNTIME_DIR XDG_CONFIG_HOME XDG_CACHE_HOME XDG_CURRENT_DESKTOP XDG_SESSION_DESKTOP XDG_SESSION_TYPE BROWSER TZ LANG LC_ALL
# Xfce owns its own settings; do not run the single-app Openbox/maximize loop.
set_xfconf() {
  local channel=$1 property=$2 type=$3 value=$4
  xfconf-query -c "$channel" -p "$property" -s "$value" || xfconf-query -c "$channel" -p "$property" -n -t "$type" -s "$value"
}
dpi=$(awk -v s="$display_scale" 'BEGIN {printf "%.0f", 96*s}')
set_xfconf xsettings /Xft/DPI int "$dpi"
set_xfconf xfwm4 /general/use_compositing bool false
# Disconnecting a viewer keeps live windows. Explicitly stopping the desktop
# must not resurrect a second copy of an app on the next start.
set_xfconf xfce4-session /general/SaveOnExit bool false
if [[ -r "$HOME/.config/workbench/theme-variant" ]]; then
  read -r theme < "$HOME/.config/workbench/theme-variant" || :
  if [[ $theme == dark ]]; then set_xfconf xsettings /Net/ThemeName string Adwaita-dark; fi
fi
touch "$XDG_RUNTIME_DIR/xfce-settings"
if [[ -x /usr/local/libexec/display-governor ]]; then /usr/local/libexec/display-governor & fi
# Keep this desktop's secret service separate from the Agent keyrings.
mkdir -p "$base/keyring"
mkfifo "$XDG_RUNTIME_DIR/unlock"
XDG_DATA_HOME="$base/keyring" gnome-keyring-daemon --unlock --components=secrets < "$XDG_RUNTIME_DIR/unlock" >/dev/null
rm "$XDG_RUNTIME_DIR/unlock"
for _ in {1..60}; do
  gdbus call --session --dest org.freedesktop.secrets --object-path /org/freedesktop/secrets/aliases/default --method org.freedesktop.DBus.Properties.Get org.freedesktop.Secret.Collection Locked 2>/dev/null | grep -q false && break
  sleep .1
done
gdbus call --session --dest org.freedesktop.secrets --object-path /org/freedesktop/secrets/aliases/default --method org.freedesktop.DBus.Properties.Get org.freedesktop.Secret.Collection Locked | grep -q false
touch "$XDG_RUNTIME_DIR/keyring-ready"
notify=$NOTIFY_SOCKET
unset NOTIFY_SOCKET
cd "$HOME"
input_session=()
if [[ -x /usr/local/libexec/input-session ]]; then
  mkdir -p "$base/input"
  input_session=(/usr/bin/env HOME="$base/input" /usr/local/libexec/input-session /usr/bin/env HOME="$HOME")
fi
${input_session[@]+"${input_session[@]}"} /usr/bin/xfce4-session &
app=$!
printf '%s\n' "$app" > "$XDG_RUNTIME_DIR/app-pid"
. /usr/local/lib/desktop-start.sh
desktop_follow "$app" "$notify"
SESSION
user=$(id -un)
desktop_start "$runtime" "$unit.service" sudo systemd-run --quiet --collect --unit="$unit" --service-type=notify \
  --property="User=$user" --property="RuntimeDirectory=$unit" --property=RuntimeDirectoryMode=0700 \
  --property=NotifyAccess=all --property=TimeoutStartSec=60 --property=TimeoutStopSec=8 \
  --property="ExecStop=/bin/bash /usr/local/lib/desktop-finish.sh $runtime $unit.service" \
  --property=KillMode=control-group --property=EnvironmentFile=-/etc/workbench/environment \
  /usr/bin/dbus-run-session -- /bin/bash "$program" "$base"
ok=1
