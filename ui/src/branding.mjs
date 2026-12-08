export const brand = Object.freeze({ name: "Orvo", chineseName: "序间", displayName: "Orvo · 序间" });

// Render the new product name while retaining upstream translation keys and
// compatibility filenames. Apply this before interpolating user-provided data.
export function brandMessage(message) {
  if (typeof message !== "string") return message;
  return message
    .replace(/(?<![A-Za-z0-9_./\\-])Cage Agents(?![A-Za-z0-9_])/g, brand.name)
    .replace(/(?<![A-Za-z0-9_./\\-])Cage(?![A-Za-z0-9_]|\.[A-Za-z])/g, brand.name);
}
