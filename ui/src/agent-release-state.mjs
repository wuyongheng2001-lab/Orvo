function parseVersion(value) {
  const match = String(value || "").match(/(?:^|\s|v)((?:\d+:)?\d+(?:\.\d+){1,3})([-~+][A-Za-z0-9.+~_-]+)?(?=$|\s|\))/i);
  if (!match) return null;
  const [epoch, release] = match[1].includes(":") ? match[1].split(":") : ["0", match[1]];
  const suffix = match[2] || "";
  const preview = suffix.match(/^(?:-|~)(alpha|a|beta|b|preview|pre|rc|dev|nightly)(?:[.-]?(\d+))?(?=$|[.+-])/i);
  const order = { dev: 0, nightly: 0, alpha: 1, a: 1, beta: 2, b: 2, preview: 3, pre: 3, rc: 4 };
  const stage = suffix.startsWith("~") ? -1 : 5;
  return {
    release: [Number(epoch), ...release.split(".").map(Number)],
    rank: preview ? order[preview[1].toLowerCase()] : stage,
    build: preview ? Number(preview[2] || 0) : Number(suffix.match(/^-(\d+)$/)?.[1] || 0),
  };
}

export function isNewerAgentVersion(installed, latest) {
  const current = parseVersion(installed);
  const official = parseVersion(latest);
  if (!current || !official) return false;
  for (let index = 0; index < Math.max(current.release.length, official.release.length); index++) {
    const difference = (official.release[index] || 0) - (current.release[index] || 0);
    if (difference) return difference > 0;
  }
  return (official.rank - current.rank || official.build - current.build) > 0;
}
