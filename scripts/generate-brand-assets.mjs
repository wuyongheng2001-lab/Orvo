// Render the SVG source into checked-in assets only. No application compilation,
// frontend build, installation, or runtime-profile access is performed here.
import { createHash } from "node:crypto";
import { mkdir, readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const repository = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const argument = (name) => process.argv.find(value => value.startsWith(`--${name}=`))?.slice(name.length + 3);
const master = await readFile(path.join(repository, "assets/brand/orvo.svg"), "utf8");
const sha256 = bytes => createHash("sha256").update(bytes).digest("hex");
const manifestPath = path.join(repository, "assets/brand/assets.json");
if (process.argv.includes("--check")) {
  const manifest = JSON.parse(await readFile(manifestPath, "utf8"));
  if (manifest.masterSha256 !== sha256(master)) throw new Error("Orvo SVG changed; regenerate the icon assets.");
  for (const file of manifest.outputs) {
    if (sha256(await readFile(path.join(repository, file.path))) !== file.sha256) throw new Error(`Orvo asset is out of sync: ${file.path}`);
  }
  console.log(`Verified ${manifest.outputs.length} Orvo assets from one SVG master.`);
  process.exit(0);
}
let playwright;
try { playwright = await import("playwright"); }
catch {
  const modulePath = argument("playwright") || path.resolve(repository, "../qa/node_modules/playwright/index.mjs");
  playwright = await import(pathToFileURL(modulePath).href);
}
const executablePath = argument("browser") || process.env.ORVO_ASSET_BROWSER || "C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe";
const browser = await playwright.chromium.launch({ executablePath, headless: true });
const outputs = [];
async function save(relative, bytes) {
  const target = path.resolve(repository, relative);
  if (!target.startsWith(repository + path.sep)) throw new Error("Asset target escaped the source directory.");
  await mkdir(path.dirname(target), { recursive: true });
  await writeFile(target, bytes);
  outputs.push({ path: relative, sha256: sha256(bytes) });
}
function dib(size, rgba) {
  const maskStride = Math.ceil(size / 32) * 4;
  const bytes = Buffer.alloc(40 + size * size * 4 + maskStride * size);
  bytes.writeUInt32LE(40, 0); bytes.writeInt32LE(size, 4); bytes.writeInt32LE(size * 2, 8);
  bytes.writeUInt16LE(1, 12); bytes.writeUInt16LE(32, 14); bytes.writeUInt32LE(size * size * 4, 20);
  for (let y = 0; y < size; y++) for (let x = 0; x < size; x++) {
    const source = (y * size + x) * 4, target = 40 + ((size - y - 1) * size + x) * 4;
    bytes[target] = rgba[source + 2]; bytes[target + 1] = rgba[source + 1]; bytes[target + 2] = rgba[source]; bytes[target + 3] = rgba[source + 3];
    if (!rgba[source + 3]) bytes[40 + size * size * 4 + (size - y - 1) * maskStride + (x >> 3)] |= 0x80 >> (x & 7);
  }
  return bytes;
}
function ico(frames) {
  const header = Buffer.alloc(6 + frames.length * 16);
  header.writeUInt16LE(1, 2); header.writeUInt16LE(frames.length, 4);
  let offset = header.length;
  for (const [index, frame] of frames.entries()) {
    const entry = 6 + index * 16;
    header[entry] = header[entry + 1] = frame.size === 256 ? 0 : frame.size;
    header.writeUInt16LE(1, entry + 4); header.writeUInt16LE(32, entry + 6);
    header.writeUInt32LE(frame.bytes.length, entry + 8); header.writeUInt32LE(offset, entry + 12);
    offset += frame.bytes.length;
  }
  return Buffer.concat([header, ...frames.map(frame => frame.bytes)]);
}
try {
  const page = await browser.newPage();
  await page.setContent("<!doctype html><title>Orvo asset renderer</title>");
  async function render(size, variant) {
    return page.evaluate(async ({ master, size, variant }) => {
      const document = new DOMParser().parseFromString(master, "image/svg+xml");
      const svg = document.documentElement;
      if (variant !== "app") {
        document.getElementById("tile").remove();
        svg.setAttribute("viewBox", svg.getAttribute("data-tray-viewbox"));
        if (variant === "dark") for (const id of ["left-plane", "right-plane"]) document.getElementById(id).setAttribute("fill", "#F7F7F5");
      }
      svg.setAttribute("width", size); svg.setAttribute("height", size);
      const url = URL.createObjectURL(new Blob([new XMLSerializer().serializeToString(svg)], { type: "image/svg+xml" }));
      try {
        const image = new Image(); image.src = url; await image.decode();
        const canvas = window.document.createElement("canvas"); canvas.width = canvas.height = size;
        const context = canvas.getContext("2d"); context.drawImage(image, 0, 0);
        const rgba = context.getImageData(0, 0, size, size).data;
        let binary = ""; for (const byte of rgba) binary += String.fromCharCode(byte);
        return { png: canvas.toDataURL("image/png").split(",")[1], rgba: btoa(binary) };
      } finally { URL.revokeObjectURL(url); }
    }, { master, size, variant });
  }
  for (const [variant, filename] of [["app", "Orvo"], ["light", "OrvoTrayLight"], ["dark", "OrvoTrayDark"]]) {
    const frames = [];
    for (const size of [16, 24, 32, 48, 64, 128, 256]) {
      const data = await render(size, variant);
      frames.push({ size, bytes: size === 256 ? Buffer.from(data.png, "base64") : dib(size, Buffer.from(data.rgba, "base64")) });
    }
    await save(`packaging/windows/${filename}.ico`, ico(frames));
    if (variant === "app") {
      const { png } = await render(512, variant);
      const bytes = Buffer.from(png, "base64");
      for (const target of ["assets/brand/orvo.png", "ui/src/logo.png", "ui/public/orvo.png", "logo.png"]) await save(target, bytes);
    } else {
      const { png } = await render(64, variant);
      await save(`assets/brand/orvo-tray-${variant}.png`, Buffer.from(png, "base64"));
    }
  }
  await writeFile(manifestPath, JSON.stringify({ master: "assets/brand/orvo.svg", masterSha256: sha256(master), outputs }, null, 2) + "\n");
  console.log(`Generated ${outputs.length} Orvo source assets. Application build was not run.`);
} finally { await browser.close(); }
