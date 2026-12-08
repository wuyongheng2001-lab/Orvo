// Cross-runtime packaging contract. Read-only; no application build or install.
import assert from "node:assert/strict";
import {readFile} from "node:fs/promises";
import {fileURLToPath} from "node:url";
import path from "node:path";

const root=path.resolve(path.dirname(fileURLToPath(import.meta.url)),"..");
const read=relative=>readFile(path.join(root,relative),"utf8");
const repository="github.com/wuyongheng2001-lab/Orvo";
const appID="io.github.wuyongheng2001-lab.orvo";
const rules=[
  ["go.mod",`module ${repository}`],
  ["internal/orvo/config.go",'const ConfigEnv = "ORVO_CONFIG"'],
  ["cmd/orvo/main.go",'cli.Command = "orvo"'],
  ["cmd/orvo/main.go",'filepath.Join(home, ".orvo", "config.json")'],
  ["desktop/windows/Orvo.Windows.csproj","<AssemblyName>Orvo</AssemblyName>"],
  ["desktop/windows/Orvo.Windows.csproj","<RootNamespace>Orvo.Windows</RootNamespace>"],
  ["desktop/windows/Branding.Identity.cs",'public const string Name = "Orvo"'],
  ["desktop/windows/Backend.cs",'Environment.GetEnvironmentVariable("ORVO_CONFIG")'],
  ["desktop/windows/Backend.cs",'resources", "orvo.exe"'],
  ["desktop/windows/app.manifest",'name="Orvo.Windows"'],
  ["scripts/build-windows.ps1","'Orvo.install-id'"],
  ["scripts/build-windows.ps1",`'${appID}'`],
  ["scripts/build-windows.ps1","desktop/windows/Orvo.Windows.csproj"],
  ["scripts/build-windows.ps1","'./cmd/orvo'"],
  ["scripts/package-windows.ps1","'Orvo.exe', 'resources/orvo.exe'"],
  ["packaging/windows/Orvo.nsi",`!define APP_ID "${appID}"`],
  ["packaging/windows/Orvo.nsi",'Uninstall\\Orvo"'],
  ["packaging/windows/Orvo.nsi",'InstallDir "$LOCALAPPDATA\\Programs\\Orvo"'],
  ["packaging/windows/Orvo.nsi",'WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayName" "Orvo"'],
  ["packaging/windows/installation-files.ps1","$identityName = 'Orvo.install-id'"],
  ["ui/src/branding.mjs",'name: "Orvo", displayName: "Orvo"'],
  ["ui/src/api.js","window.orvoNativeBridge"],
];
for(const [file,value] of rules)assert((await read(file)).includes(value),`${file}: missing canonical product identity ${value}`);
const npm=JSON.parse(await read("package.json"));
assert.equal(npm.name,"orvo");
assert.deepEqual(npm.bin,{orvo:"packaging/npm/orvo.mjs"});
assert.equal(npm.repository,"github:wuyongheng2001-lab/Orvo");
const ui=JSON.parse(await read("ui/package.json"));
const lock=JSON.parse(await read("ui/package-lock.json"));
assert.equal(ui.name,"orvo-workbench");
assert.equal(lock.name,ui.name);
assert.equal(lock.packages[""].name,ui.name);
console.log(`Verified ${rules.length+6} Orvo source, native bridge, profile, command and installer identity contracts.`);
