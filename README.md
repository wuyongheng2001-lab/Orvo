# Orvo · 序间

基于 Claude-Cage `336f0855540bbf634d14466ac0459be25ef27a8b` 的独立桌面工作台，Agents 固定提供 Codex、OpenCode、Cursor 和 Antigravity 四个 Linux 桌面入口。

源码仓库：[wuyongheng2001-lab/Orvo](https://github.com/wuyongheng2001-lab/Orvo)。保留上游许可证、第三方源码与版权说明。

## 免登录启动

此版本不再要求注册 Cage 用户名、密码，也没有 Cage 登录、解锁、改密码或锁定菜单。启动后直接连接本机工作区，首次使用只完成虚拟机与网络环境初始化。

工作区内部保留加密数据存储：自动生成的凭据存放在配置目录的私有 `workspace-credentials` 文件夹，重启后恢复同一数据密钥。请把整个配置目录一起保留。后台接口仍要求启动器/SSH 的私有会话凭据，并保留来源校验；免去的是额外的 Cage 密码界面。

旧的密码保护配置不会被覆盖，也不会被强行解密；如果手动指定了这样的配置目录，应用会提示使用新的独立配置路径。原版 Cage 配置不自动导入。

Codex、OpenCode、Cursor、Antigravity 自身的服务授权仍按各产品要求完成。

## 品牌资源

名称：**Orvo · 序间**。图标母版为 `assets/brand/orvo.svg`，蓝灰双面板用于应用内、标题栏与任务栏；托盘提供相同轮廓的深浅色版本。`scripts/generate-brand-assets.mjs` 只导出图标资源，不编译应用；`--check` 核对母版与全部导出资源的一致性。

用户界面和 Windows 安装显示名称更新为 Orvo。为兼容已有独立版，暂时保留 `Cage.exe`、`cage` CLI、`CAGE_AGENTS_CONFIG`、`.cage-agents`、安装标识和协议名称。Windows 本地编译与打包已通过，构建不会执行安装包或更新已安装程序。每次产物与校验记录放在同级 `agent1/out/orvo-*` 的独立目录。

## 使用

1. 启动 Windows 程序，完成独立 Linux 环境与网络初始化。
2. 左侧 Agents 下固定显示 Codex、OpenCode、Cursor、Antigravity，点击名称直接进入对应桌面页。
3. 首次使用在桌面页点击“下载并安装”；安装完成后启动应用，按各产品要求登录。
4. 在应用内选择项目并开始工作。桌面页继续提供原有的显示、输入、剪贴板和文件选择能力。

Agents 没有展开层级、分支勾选、CLI 快捷启动或设备码登录入口。项目区的终端按钮单击打开普通 shell，仍可用于通用工作与环境维护。各 agent 自身的桌面应用登录流程保持原样。

## Linux 系统桌面

左侧“Linux 桌面”是同一虚拟机中的独立完整 Xfce 会话，与 Agents 下的四个应用桌面并列。首次点击只读取状态；点击“安装桌面”才通过现有维护通道安装 Debian 签名源中的桌面组件，不安装额外登录管理器。安装后可点击“进入桌面”，后续访问会连接已有会话或打开已安装的桌面。

桌面可用于浏览 Linux 文件、打开终端和系统设置，以及访问已经挂载的项目目录。页面支持重新连接、全屏和窗口尺寸/像素密度适配。切换页面只断开查看连接，桌面中的程序继续运行；“停止桌面”需确认，只停止这个会话及其程序。文件仍保留在原虚拟机中。停止整个环境仍会结束所有图形会话。

四个 Agent 继续使用各自的显示、启动方式和密钥环，已有窗口不会自动合并到 Linux 桌面。系统桌面以现有工作区用户运行，桌面配置、缓存、密钥环、输入会话与其他桌面分开；代理出口和共享项目权限沿用当前环境。画面通过已有认证、SSH 与私有 VNC socket 传输，不增加公网 VNC 监听。

此功能已通过 Windows 编译与打包。新增桌面的 Go 测试、本轮选取的工作台测试、前端单元测试和生产前端模拟交互检查通过；两次 Windows 原生工作台/桥接自检通过。上述检查不代表真实 Xfce 安装、中文输入、代理出口或 Linux 桌面运行验收。本轮未执行安装包，也没有修改运行中的虚拟机。

## 独立安装和数据

- 版本：`0.2.5-orvo.1`（Windows 本地编译、打包与自检通过）；Windows x64，无代码签名。
- 程序安装位置默认 `D:\CageAgents`，或 `%LOCALAPPDATA%\Programs\CageAgents`；独立快捷方式与卸载注册项。
- 默认配置 `%USERPROFILE%\.cage-agents\config.json`，覆盖变量 `CAGE_AGENTS_CONFIG`。
- 虚拟机数据位于新程序自己的 `CageData` 或初始化时选择的独立目录。请选一个新目录。
- 不导入原版 Cage 的配置、虚拟机或 Claude 账号。原版程序更新源关闭，避免独立版被替换成上游发行版。

## 四个 Linux 桌面入口

| 入口 | 桌面来源 |
|---|---|
| Codex | OpenAI 官方 Linux 预览版，签名 APT 源 |
| OpenCode | 官方 Debian 包，校验 GitHub 发布的 SHA256 |
| Cursor | 官方 Debian 包 |
| Antigravity | Google 官方 Linux 归档包 |

四个入口固定显示，不读取旧的分支显示偏好，也不覆盖历史 `agents.json`。选择入口只切换页面，点击“下载并安装”后才在 Linux 客机中下载。软件按客机 amd64/arm64 架构选取；外层安装包仍为 Windows x64。

官方平台说明：[Codex Linux](https://learn.chatgpt.com/docs/linux/linux-app)、[OpenCode](https://opencode.ai/desktop)、[Cursor](https://cursor.com/download)、[Antigravity](https://antigravity.google/download?os=linux)。

## 已移除的运行功能

Claude Code 的自动安装、受管权限配置、编辑器扩展与 MCP 配置；Claude 账号管理和用量轮询；Claude Desktop 和 claude.ai 快捷入口；旧版专用结构化会话/手机聊天 API；命名 Claude 账号的命令行路由。

为保持通用组件的类型和存储结构兼容，源码仍包含部分旧类型、内部函数和上游测试。它们不是多 agent 接口，旧 HTTP 入口没有注册，并在认证边界被拒绝。Go 模块路径、上游版权和历史文档保留其原始名称；本次不声称仓库中不存在任何 Claude 字符串。已移出的文件保存在同级 `review/removed-upstream` 供核对。

此版 Agents 提供电脑端的四个桌面入口。手机专用聊天界面暂未适配，手机页面明确说明该限制。

## 构建与验证

从此仓库克隆后，先按照 [Windows 构建说明](docs/windows.md#windows-源码构建) 准备工具，再在源码根目录执行：

```powershell
pwsh -NoProfile -File scripts/build-windows.ps1
pwsh -NoProfile -File scripts/package-windows.ps1 -SkipBuild
```

这两条仓库内脚本可独立使用，不依赖开发机上的 `agent1` 目录。本仓库不包含运行配置、代理凭据、虚拟机磁盘、依赖缓存或已编译安装包。下文的 `agent1/build.ps1` 是本机开发环境额外的包装器，不在本仓库内。

首次源码导入不触发自动 CI。保留的 `.github/workflows` 来自上游，尚未作为 Orvo 的多平台验收或发布流水线适配；本轮确认的是 Windows 本地构建、相关测试与工作台自检，未声称全部上游测试或其他平台通过。

在同级 `agent1` 目录运行 `pwsh -NoProfile -File .\build.ps1` 可复用本机已有的只读构建工具；每次重新生成生产前端，运行相关测试，并在 `out/orvo-版本-时间/` 新建独立产物目录。依赖、缓存、临时文件、日志和输出均写入 `agent1`，保留已有构建包。需要 Node.js 24、仓库指定 Go 和 .NET SDK，以及 Windows 打包工具。QEMU 构建指纹未改变，复用已验证的同指纹运行库。构建不会执行安装包或更新已安装程序。

验证记录位于 `../logs`：前端单元测试、静态检查、Edge 交互测试、HTTP 认证/跨域/无效 agent 测试、真实本机 PTY 重连和关闭回归、初始化脚本语法及假安装测试。浏览器测试使用接口夹具，假安装测试不代表真实客机安装验收。真实新虚拟机首次启动、Codex 下载后运行以及真实账号登录尚待实际使用验证。新桌面入口已验证官方 x64/ARM64 下载地址及 OpenAI APT 签名密钥指纹；没有在真实客机里下载、安装并运行这些 GUI 应用。完整上游 CLI/Claude 历史测试不能作为此版验收：其中部分要求 Windows 上不可用的符号链接权限或完整 VM 工具环境，另有测试针对已经移除的功能。

源代码压缩包包含上游构建脚本；在源码根目录运行 `scripts/build-windows.ps1`，然后运行 `scripts/package-windows.ps1 -SkipBuild`。这些完整脚本会构建前端，需要先准备脚本要求的工具和依赖。上文的 `agent1/build.ps1` 是本机已配置工具的包装器，在显式重建并验证前端后才复用生成资源进行原生编译，最后校验安装包、版本和测试记录。

## 来源与许可

上游：https://github.com/Lee-xeo/Claude-Cage 。保留上游 LICENSE 以及 Windows 包中的 QEMU、Mihomo 和其他第三方许可证、对应源代码材料。此版本不代表上游项目或 OpenAI 官方发行。

旧版语言文档保留供追溯，新入口说明以本文件为准。新增界面文字提供简体/繁体中文，其他现有语言使用英文后备文本。

[简体中文](README.md) | [繁體中文](README.zh-TW.md) | [Русский](README.ru.md) | [العربية](README.ar.md) | [فارسی](README.fa.md) | [한국어](README.ko.md) | [Español](README.es.md) | [မြန်မာဘာသာ](README.my.md) | [Беларуская](README.be.md) | [پښتو](README.ps.md) | [دری](README.prs.md) | [አማርኛ](README.am.md) | [Soomaali](README.so.md) | [ትግርኛ](README.ti.md) | [Français](README.fr.md)
