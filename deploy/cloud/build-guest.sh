#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."

# The Debian base is a multi-platform manifest and the shared tool installer
# supports both architectures, so a native arm64 server can build its own image.
case "$(uname -s)/$(uname -m)" in
  Linux/x86_64|Linux/aarch64) ;;
  *) echo 'Build the guest image on x86_64 or aarch64 Linux.' >&2; exit 1 ;;
esac
orvo_binary="${ORVO_SERVER_BINARY:-$PWD/_output/bin/orvo}"
orvo_engine="${ORVO_CONTAINER_ENGINE:-$HOME/.orvo/container-engine/tools/docker}"
orvo_socket="${DOCKER_HOST:-unix:///run/user/$(id -u)/orvo-container-engine/docker.sock}"
orvo_tag="${ORVO_GUEST_IMAGE_TAG:-orvo-guest:development}"
[[ "$orvo_binary" == /* && -x "$orvo_binary" && "$orvo_engine" == /* && -x "$orvo_engine" ]] || {
  echo 'ORVO_SERVER_BINARY and ORVO_CONTAINER_ENGINE must name executable absolute paths.' >&2; exit 1;
}
[[ "$orvo_socket" == unix:///* && "$orvo_socket" != *$'\n'* ]] || {
  echo 'Use a local rootless Docker Unix socket.' >&2; exit 1;
}
[[ "$orvo_tag" =~ ^[a-z0-9][a-z0-9./:_-]*$ ]] || { echo 'Invalid local image tag.' >&2; exit 1; }

orvo_evidence=${ORVO_IMAGE_BUILD_DIR:-"$PWD/_output/cloud-images"}
mkdir -p "$orvo_evidence"
orvo_stage=$(mktemp -d "$orvo_evidence/build.XXXXXX")
chmod 0700 "$orvo_stage"
mkdir -m 700 "$orvo_stage/client"
engine() {
  env -u DOCKER_CONTEXT -u DOCKER_TLS_VERIFY -u DOCKER_CERT_PATH \
    "$orvo_engine" --host "$orvo_socket" --config "$orvo_stage/client" "$@"
}
[[ "$(engine info --format '{{json .SecurityOptions}}')" == *'"name=rootless"'* ]] || {
  echo 'The selected Docker daemon is not rootless.' >&2; exit 1;
}
[[ "$(engine info --format '{{.CgroupDriver}} {{.CgroupVersion}}')" == 'systemd 2' ]] || {
  echo 'Rootless Docker must use systemd and cgroup v2.' >&2; exit 1;
}

orvo_build_id="$(date +%Y%m%d%H%M%S)$$"
orvo_slice="orvoimage${orvo_build_id}.slice"
orvo_anchor="orvoimage${orvo_build_id}.service"
orvo_network="orvo-image-$orvo_build_id"
orvo_builder="orvo-image-$orvo_build_id"
orvo_base="orvo-base:build-$orvo_build_id"
orvo_base_args=()
if [[ -n "${ORVO_GUEST_BASE_IMAGE:-}" ]]; then
  [[ "$ORVO_GUEST_BASE_IMAGE" =~ ^(sha256:|[a-zA-Z0-9][a-zA-Z0-9./:_-]*@sha256:)[a-f0-9]{64}$ ]] || {
    echo 'ORVO_GUEST_BASE_IMAGE must use a fixed image ID or registry digest.' >&2; exit 1;
  }
  orvo_base_args+=(--build-arg "BASE_IMAGE=$ORVO_GUEST_BASE_IMAGE")
fi
if [[ -n "${ORVO_DEBIAN_MIRROR:-}" ]]; then
  [[ "$ORVO_DEBIAN_MIRROR" =~ ^https?://[a-zA-Z0-9.-]+(:[0-9]+)?$ ]] || {
    echo 'ORVO_DEBIAN_MIRROR must be an HTTP(S) mirror origin.' >&2; exit 1;
  }
  orvo_base_args+=(--build-arg "DEBIAN_MIRROR=$ORVO_DEBIAN_MIRROR")
fi
orvo_container_id=''
orvo_network_id=''
orvo_completed=false
finish() {
  local result=$?
  if [[ "$orvo_completed" == true || -n "${ORVO_IMAGE_ID_OUTPUT:-}" ]]; then
    # These IDs were created by this invocation and contain build data only.
    [[ -z "$orvo_container_id" ]] || engine rm -f "$orvo_container_id" >/dev/null || true
    [[ -z "$orvo_network_id" ]] || engine network rm "$orvo_network_id" >/dev/null || true
    systemctl --user stop "$orvo_anchor" || true
  else
    printf 'Build incomplete. Retained its container %s and evidence in %s.\n' "$orvo_container_id" "$orvo_stage" >&2
  fi
  exit "$result"
}
trap finish EXIT

systemd-run --user --unit "$orvo_anchor" --slice "$orvo_slice" /usr/bin/sleep infinity
systemctl --user set-property --runtime "$orvo_slice" MemoryMax=4G CPUQuota=200% TasksMax=512
orvo_parent=$(systemctl --user show "$orvo_slice" -p ControlGroup --value)
[[ "$(cat "/sys/fs/cgroup$orvo_parent/memory.max")" == 4294967296 &&
   "$(cat "/sys/fs/cgroup$orvo_parent/pids.max")" == 512 ]] || {
  echo 'The build parent cgroup limits were not applied.' >&2; exit 1;
}
[[ -r "/sys/fs/cgroup$orvo_parent/cpu.max" ]] || {
  echo 'The build parent cgroup has no cpu.max. Delegate cpu memory pids to user@'"$(id -u)"'.service and log in again.' >&2; exit 1;
}
read -r orvo_cpu_quota orvo_cpu_period < "/sys/fs/cgroup$orvo_parent/cpu.max"
[[ "$orvo_cpu_quota" =~ ^[0-9]+$ && "$orvo_cpu_period" =~ ^[0-9]+$ &&
   "$orvo_cpu_quota" -eq $((2 * orvo_cpu_period)) ]] || {
  echo 'The build parent CPU limit was not applied.' >&2; exit 1;
}
orvo_network_id=$(engine network create --label "cn.orvo.image-build=$orvo_build_id" "$orvo_network")
mkdir "$orvo_stage/context"
cp deploy/cloud/Dockerfile.guest deploy/cloud/restore-apt-sources.sh internal/orvo/apt-bootstrap.sh "$orvo_stage/context/"
DOCKER_BUILDKIT=0 engine build --cgroup-parent "$orvo_slice" --network "$orvo_network" \
  "${orvo_base_args[@]}" --file "$orvo_stage/context/Dockerfile.guest" --tag "$orvo_base" "$orvo_stage/context" > "$orvo_stage/base-build.log" 2>&1
orvo_container_id=$(engine create --name "$orvo_builder" --label "cn.orvo.image-build=$orvo_build_id" \
  --hostname orvo --add-host orvo:127.0.1.1 \
  --network "$orvo_network" --cgroupns private --cgroup-parent "$orvo_slice" --ipc private \
  --cpus 2 --memory 4g --memory-swap 4g --pids-limit 512 \
  --cap-add SYS_ADMIN --cap-add NET_ADMIN --device /dev/fuse --device /dev/net/tun \
  --tmpfs /run --tmpfs /tmp --stop-signal SIGRTMIN+3 --stop-timeout 30 \
  --entrypoint /bin/sh "$orvo_base" \
  -ec 'umount /sys/fs/cgroup; mount -t cgroup2 none /sys/fs/cgroup; exec /sbin/init')
engine start "$orvo_container_id" >/dev/null
for ((attempt=0; attempt<50; attempt++)); do
  if engine exec "$orvo_container_id" sh -c 'systemctl is-active --quiet ssh && systemctl is-active --quiet dbus' >/dev/null 2>&1; then break; fi
  sleep .2
done
engine exec "$orvo_container_id" sh -c 'systemctl is-active --quiet ssh && systemctl is-active --quiet dbus'
if [[ -n "${ORVO_DEBIAN_MIRROR:-}" ]]; then
  engine exec "$orvo_container_id" python3 -c \
    'from pathlib import Path; import sys; p=Path("/etc/apt/sources.list.d/debian.sources"); p.write_text(p.read_text().replace("http://deb.debian.org", sys.argv[1]))' \
    "$ORVO_DEBIAN_MIRROR"
fi
ORVO_CONFIG="$orvo_stage/profile/config.json" "$orvo_binary" container-install-script tools > "$orvo_stage/install-tools.sh"
ORVO_CONFIG="$orvo_stage/profile/config.json" "$orvo_binary" container-install-script services > "$orvo_stage/install-services.sh"
engine exec --interactive --user orvo --workdir /home/orvo "$orvo_container_id" bash -l \
  < "$orvo_stage/install-tools.sh" > "$orvo_stage/tools.log" 2>&1
engine exec --interactive --user orvo --workdir /home/orvo "$orvo_container_id" zsh -l \
  < "$orvo_stage/install-services.sh" > "$orvo_stage/services.log" 2>&1
engine cp "$orvo_binary" "$orvo_container_id:/usr/local/lib/orvo-runtime"

# No StartScript or account login is run while constructing this image.
engine exec --interactive "$orvo_container_id" sh -s > "$orvo_stage/identity-cleanup.log" 2>&1 <<'GUEST'
set -eu
test ! -e /etc/orvo/browser-control.json
test ! -e /home/orvo/.config/orvo/browser-password
test ! -e /home/orvo/.claude/.credentials.json
test ! -e /home/orvo/.claude.json
test ! -e /home/orvo/.orvo/account.json
sh /usr/local/lib/orvo-image-restore-sources
systemctl stop ssh orvo-audio.socket orvo-audio.service
systemctl stop systemd-journald@orvo.service systemd-journald@orvo.socket systemd-journald-dev-log@orvo.socket 2>/dev/null || true
systemctl stop systemd-journald.service systemd-journald.socket systemd-journald-dev-log.socket systemd-journald-audit.socket 2>/dev/null || true
if systemctl is-active --quiet ssh orvo-audio.socket orvo-audio.service systemd-journald@orvo.service; then exit 1; fi
rm -f /etc/ssh/ssh_host_* /etc/ssh/orvo_authorized_keys
rm -rf /home/orvo/.cache/orvo/downloads /home/orvo/.cache/mise /home/orvo/.npm /home/orvo/.config/code-server /home/orvo/.config/pulse
rm -rf /var/lib/apt/lists/* /var/cache/apt/archives/* /var/log/journal/* /run/log/journal/*
find /var/log -type f -exec truncate -s 0 {} +
rm -f /var/lib/dbus/machine-id
: > /etc/machine-id
chmod 0755 /usr/local/lib/orvo-runtime
GUEST
engine stop "$orvo_container_id" >/dev/null
engine commit --change 'ENTRYPOINT []' --change 'CMD ["/sbin/init"]' --change 'STOPSIGNAL SIGRTMIN+3' \
  "$orvo_container_id" "$orvo_tag" > "$orvo_stage/image-id"
orvo_image_id=$(cat "$orvo_stage/image-id")
[[ "$orvo_image_id" =~ ^sha256:[a-f0-9]{64}$ ]] || { echo 'Invalid committed image identity.' >&2; exit 1; }
engine run --rm --network none --read-only --cap-drop ALL --security-opt no-new-privileges \
  --cgroup-parent "$orvo_slice" --cpus 1 --memory 256m --pids-limit 64 --entrypoint /bin/sh "$orvo_image_id" -ec \
  'test ! -s /etc/machine-id; test ! -e /var/lib/dbus/machine-id; test ! -L /var/lib/dbus/machine-id; test -z "$(find /etc/ssh -maxdepth 1 -name "ssh_host_*" -print -quit)"; test ! -e /etc/ssh/orvo_authorized_keys; test ! -e /etc/orvo/browser-control.json; test ! -e /home/orvo/.config/orvo/browser-password; test ! -e /home/orvo/.claude/.credentials.json; test ! -e /home/orvo/.orvo; test ! -e /home/orvo/.config/code-server/config.yaml; test ! -e /home/orvo/.config/pulse/cookie; test ! -e /etc/systemd/system/orvo-memory.service; test -x /usr/local/lib/orvo-runtime; test -s /usr/local/lib/orvo-browser-agent.mjs; grep -qx "URIs: http://deb.debian.org/debian" /etc/apt/sources.list.d/debian.sources; grep -qx "URIs: http://deb.debian.org/debian-security" /etc/apt/sources.list.d/debian.sources; test "$(grep -c "^URIs:" /etc/apt/sources.list.d/debian.sources)" = 2; printf "image identity and software source checks passed\n"' \
  > "$orvo_stage/image-check.log"
if [[ -n "${ORVO_IMAGE_ID_OUTPUT:-}" ]]; then
  cp "$orvo_stage/image-id" "$ORVO_IMAGE_ID_OUTPUT"
else
  engine save --output "$orvo_stage/orvo-guest.tar" "$orvo_image_id"
  (cd "$orvo_stage" && sha256sum orvo-guest.tar > SHA256SUMS)
fi
orvo_completed=true
printf 'Built %s\nImage ID: %s\nArtifacts: %s\n' "$orvo_tag" "$(cat "$orvo_stage/image-id")" "$orvo_stage"
