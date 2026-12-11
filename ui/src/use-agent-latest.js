import { useEffect, useState } from "react";
import { api } from "./api";
import { isNewerAgentVersion } from "./agent-release-state.mjs";
import { getClientContext } from "./client-context.mjs";

export function useAgentLatest(path, installedVersion, enabled, revision) {
  const connection = getClientContext().connection_id;
  const [result, setResult] = useState(null);

  useEffect(() => {
    if (!enabled || !installedVersion) return;
    const controller = new AbortController();
    let timer;
    const refresh = async () => {
      let version = "";
      try {
        ({ version } = await api(path + "/latest", undefined, undefined, {}, { signal: controller.signal }));
      } catch { /* Discovery is optional while the vendor or environment is offline. */ }
      if (controller.signal.aborted) return;
      setResult({ path, connection, installedVersion, revision, version });
      timer = setTimeout(refresh, version ? 15 * 60_000 : 60_000);
    };
    void refresh();
    return () => { controller.abort(); clearTimeout(timer); };
  }, [path, installedVersion, connection, enabled, revision]);

  return result?.path === path && result.connection === connection && result.installedVersion === installedVersion &&
    result.revision === revision && isNewerAgentVersion(installedVersion, result.version) ? result.version : "";
}
