import { useSyncExternalStore } from "react";

const visible = () =>
  document.visibilityState !== "hidden" && window.orvoWindowVisible !== false;

export const isWindowFocused = () => {
  if (!visible()) return false;
  if (typeof window.orvoWindowFocused === "boolean") return window.orvoWindowFocused;
  return document.hasFocus();
};

function subscribe(notify) {
  document.addEventListener("visibilitychange", notify);
  window.addEventListener("orvo-window-visibility", notify);
  return () => {
    document.removeEventListener("visibilitychange", notify);
    window.removeEventListener("orvo-window-visibility", notify);
  };
}

function subscribeFocus(notify) {
  document.addEventListener("visibilitychange", notify);
  window.addEventListener("orvo-window-visibility", notify);
  window.addEventListener("orvo-window-focus", notify);
  window.addEventListener("focus", notify);
  window.addEventListener("blur", notify);
  return () => {
    document.removeEventListener("visibilitychange", notify);
    window.removeEventListener("orvo-window-visibility", notify);
    window.removeEventListener("orvo-window-focus", notify);
    window.removeEventListener("focus", notify);
    window.removeEventListener("blur", notify);
  };
}

export function useWindowVisibility() {
  return useSyncExternalStore(subscribe, visible);
}

export function useWindowFocus() {
  return useSyncExternalStore(subscribeFocus, isWindowFocused);
}
