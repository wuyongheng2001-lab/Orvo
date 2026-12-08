// A fixed system desktop beside the Agent catalog, never an Agent provider.
export const LINUX_DESKTOP_PLUGIN = "orvo-system";
export const linuxDesktopPage = Object.freeze({
  key: `app:${LINUX_DESKTOP_PLUGIN}/linux-desktop`,
  kind: "desktop-app",
  plugin: LINUX_DESKTOP_PLUGIN,
  title: "Linux 桌面",
  app: Object.freeze({ id: "linux-desktop", title: "Linux 桌面" }),
});
