import { brand } from "./branding.mjs";
import React from "react";
import { createRoot } from "react-dom/client";

// The upstream phone chat uses a vendor-specific stream protocol. The generic
// edition does not expose it as a Codex chat or silently send incompatible data.
createRoot(document.getElementById("root")).render(
  <main style={{fontFamily:"system-ui", maxWidth:640, margin:"4rem auto", padding:24}}>
    <h1>{brand.displayName}</h1>
    <p>请在电脑端打开 Agents，选择 Codex、OpenCode、Cursor、Antigravity、Claude、Grok 或 GitHub Copilot。</p>
    <p>手机聊天界面暂未适配。</p>
  </main>,
);
