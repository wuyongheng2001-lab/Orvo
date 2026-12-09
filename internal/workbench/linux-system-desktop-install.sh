#!/bin/bash
# Invoked only by an explicit desktop install/repair job in the existing VM.
set -euo pipefail
[[ $app_id =~ ^[0-9a-f]{24}$ ]]
printf '正在安装 Linux 桌面组件…\n'
orvo_desktop_apt update
# Use the environment's signed Debian sources, without a display/login manager
# or additional vendor repository. Existing app packages are not removed.
orvo_desktop_apt install -y --no-install-recommends $app_dependencies \
  xfce4-session xfwm4 xfdesktop4 xfce4-panel xfce4-settings \
  thunar xfce4-terminal xfce4-taskmanager adwaita-icon-theme fonts-noto-cjk
for tool in xfce4-session xfwm4 xfdesktop xfce4-panel xfsettingsd xfconf-query Thunar xfce4-terminal; do
  command -v "$tool" >/dev/null || { printf '桌面组件缺失：%s\n' "$tool" >&2; exit 1; }
done
version=$(dpkg-query -W -f='${Version}' xfce4-session)
record_dir="/usr/local/lib/desktop-apps/$app_id"
sudo install -d -m 0755 "$record_dir"
temporary=$(mktemp)
trap 'rm -f -- "$temporary"' EXIT
python3 -I - "$version" > "$temporary" <<'RECORD'
import json, sys
print(json.dumps({"command": ["/usr/bin/xfce4-session"], "version": sys.argv[1], "session": "xfce"}))
RECORD
sudo install -m 0644 "$temporary" "$record_dir/app.json.new"
sudo mv "$record_dir/app.json.new" "$record_dir/app.json"
printf 'Linux 桌面组件已就绪。\n'
