export function deviceCommand(action, fields = {}) {
  const message = { action, ...fields };
  if (window.webkit?.messageHandlers?.orvoDevices) {
    window.webkit.messageHandlers.orvoDevices.postMessage(message);
    return true;
  } else if (window.OrvoDevices?.postMessage) {
    window.OrvoDevices.postMessage(JSON.stringify(message));
    return true;
  }
  return false;
}
