# Orvo

基于 Claude-Cage `336f0855540bbf634d14466ac0459be25ef27a8b` 的独立桌面工作台，Agents 提供 Codex、OpenCode、Cursor、Antigravity、Claude、Grok 和 GitHub Copilot，可自行选择侧栏展示的产品。

源码仓库：[wuyongheng2001-lab/Orvo](https://github.com/wuyongheng2001-lab/Orvo)。保留上游许可证、第三方源码与版权说明。

## 免登录启动

此版本不再要求注册 Orvo 用户名、密码，也没有 Orvo 登录、解锁、改密码或锁定菜单。启动后直接连接本机工作区，首次使用只完成虚拟机与网络环境初始化。

工作区内部保留加密数据存储：自动生成的凭据存放在配置目录的私有 `workspace-credentials` 文件夹，重启后恢复同一数据密钥。请把整个配置目录一起保留。后台接口仍要求启动器/SSH 的私有会话凭据，并保留来源校验；免去的是额外的 Orvo 密码界面。

旧的密码保护配置不会被覆盖，也不会被强行解密；如果手动指定了这样的配置目录，应用会提示使用新的独立配置路径。原版应用的配置不自动导入。

Codex、OpenCode、Cursor、Antigravity 自身的服务授权仍按各产品要求完成。

## 最小环境与按需安装

首次设置只准备 Debian 基础系统、SSH 与挂载、代理与网络检查，以及内置浏览器所需的 Chromium、Node.js、Python、输入法、字体和显示传输组件。Chromium 是当前工作台浏览器与联网检查的组成部分，仍随基础环境安装。

默认不安装 code-server、Agent CLI、GitHub CLI、mise、Docker、编译器或 Python 开发套件。每个 Agent 页面并排提供桌面应用和命令行工具的安装入口，无需复制安装命令。CLI 安装成功后，可直接点击“运行 CLI”，在当前项目的 Orvo 终端里使用。两种安装相互独立，不要求同时安装。

环境工具更新只维护内置浏览器与基础运行组件，不会补装、升级或卸载用户自己的应用。已存在环境里安装过的软件保持原样。若要使用项目的网页编辑器，可自行安装官方 code-server Debian 包（提供 `/usr/bin/code-server`），再点击编辑器入口；未安装时会显示明确提示，不影响环境启动。手动安装的应用在虚拟机磁盘上持续保存。

CLI 安装使用固定官方来源：Codex 的 `@openai/codex`、OpenCode 当前官方 `@opencode/cli` npm 包，以及 Cursor 和 Antigravity 的官方 Linux 安装器（`cursor-agent`、`agy`）。安装下载沿用受限维护通道，结果经命令版本探测后才报告成功；不会自动登录或改变应用的权限配置。状态读取不下载软件，安装与其他维护任务串行；失败后可查看操作详情并重试。

来源核对：[Codex CLI](https://learn.chatgpt.com/docs/codex/cli.md)、[OpenCode](https://opencode.ai/docs/)、[Cursor 官方安装器](https://cursor.com/install)、[Antigravity CLI](https://antigravity.google/docs/getting-started/?tab=cli)。

此改动目前仅修改源码并做针对性检查，未重新构建或发布；已发布的 `v0.2.5-orvo.1` 安装包和正在运行的环境仍使用原有初始化逻辑。

## 品牌资源

名称：**Orvo**。图标母版为 `assets/brand/orvo.svg`，蓝灰双面板用于应用内、标题栏与任务栏；托盘提供相同轮廓的深浅色版本。`scripts/generate-brand-assets.mjs` 只导出图标资源，不编译应用；`--check` 核对母版与全部导出资源的一致性。

用户界面和 Windows 安装显示名称更新为 Orvo。程序为 `Orvo.exe`，后端命令为 `orvo`，默认配置为 `%USERPROFILE%\.orvo\config.json`，覆盖变量为 `ORVO_CONFIG`。安装、卸载、协议、进程通信、日志和 Linux 服务均使用 Orvo 标识。此前版本的 Windows 本地编译与打包已通过；本轮七个 Agent 与展示设置的源码变更尚未打包。每次产物与校验记录放在同级 `agent1/out/orvo-*` 的独立目录。

## 使用

1. 启动 Windows 程序，完成独立 Linux 环境与网络初始化。
2. 点击 Agents 右侧设置按钮，选择要显示的产品；点击产品名称直接进入对应页面。
3. 首次使用在桌面页点击“下载并安装”；安装完成后启动应用，按各产品要求登录。
4. 在应用内选择项目并开始工作。桌面页继续提供原有的显示、输入、剪贴板和文件选择能力。

Agents 以产品名提供直接入口；点击 Agents 右侧的设置按钮，勾选需要在侧栏显示的产品。每个页面均可安装应用或 CLI。项目区的终端按钮单击打开普通 shell，仍可用于通用工作与环境维护。各 agent 自身的登录流程保持原样。

此版使用独立的 Orvo 内部接口与 `ORVO_*` 环境变量。旧宿主的第三方插件需要适配并声明 `engines.orvo` 后才能运行；读取第三方插件的旧版本元数据不代表运行接口兼容。

## 独立安装和数据

- 最近已构建版本：`0.2.5-orvo.1`（其后的源码变更尚未打包）；Windows x64，无代码签名。
- 程序安装位置默认 `D:\Orvo`，或 `%LOCALAPPDATA%\Programs\Orvo`；独立快捷方式与卸载注册项。
- 默认配置 `%USERPROFILE%\.orvo\config.json`，覆盖变量 `ORVO_CONFIG`。
- 虚拟机数据位于新程序自己的 `OrvoData` 或初始化时选择的独立目录。请选一个新目录。
- 使用独立的 Orvo 配置和虚拟机，不自动修改或迁移其他版本的数据。原版程序更新源关闭，避免独立版被替换成上游发行版。

## Agent 应用

| 入口 | 桌面来源 |
|---|---|
| Codex | OpenAI 官方 Linux 预览版，签名 APT 源 |
| OpenCode | 官方 Debian 包，校验 GitHub 发布的 SHA256 |
| Cursor | 官方 Debian 包 |
| Antigravity | Google 官方 Linux 归档包 |
| Claude | 官方签名 APT 源 |
| Grok | 官方页面指向的 Linux 包，独立解包，不替换 Cursor |
| GitHub Copilot | GitHub 官方应用仓库的 Debian 包及 SHA-256 校验 |

首次默认显示全部七个产品；点击 Agents 右侧的设置按钮后可以保存展示偏好，也可全部隐藏。隐藏只影响导航，不卸载应用或停止后台任务。设置独立保存在当前主机配置目录的 `agent-display.json`，历史 `agents.json` 保持原样。选择入口只切换页面，点击“下载并安装”后才在 Linux 客机中下载。软件按客机 amd64/arm64 架构选取；外层安装包仍为 Windows x64。

官方平台说明：[Codex Linux](https://learn.chatgpt.com/docs/linux/linux-app)、[OpenCode](https://opencode.ai/desktop)、[Cursor](https://cursor.com/download)、[Antigravity](https://antigravity.google/download?os=linux)。

## 已移除的运行功能

旧版 Claude Code 自动预装、受管权限配置、编辑器扩展与 MCP 配置；Claude 账号管理和用量轮询；旧版专用结构化会话/手机聊天 API；命名 Claude 账号的命令行路由。新加入的 Claude 使用通用 Agent 应用和 CLI 安装流程，不恢复旧账号管理功能。

为保持通用组件的类型和存储结构兼容，源码仍包含部分旧类型、内部函数和上游测试。它们不是多 agent 接口，旧 HTTP 入口没有注册，并在认证边界被拒绝。Go 模块路径、上游版权和历史文档保留其原始名称；本次不声称仓库中不存在任何 Claude 字符串。已移出的文件保存在同级 `review/removed-upstream` 供核对。

此版 Agents 提供电脑端的七个产品入口。手机专用聊天界面暂未适配，手机页面明确说明该限制。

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

本项目源码：https://github.com/wuyongheng2001-lab/Orvo 。原项目版本见本文开头及 NOTICE。保留上游 LICENSE 以及 Windows 包中的 QEMU、Mihomo 和其他第三方许可证、对应源代码材料。此版本不代表上游项目或 OpenAI 官方发行。

旧版语言文档保留供追溯，新入口说明以本文件为准。新增界面文字提供简体/繁体中文，其他现有语言使用英文后备文本。

[简体中文](README.md) | [繁體中文](README.zh-TW.md) | [Русский](README.ru.md) | [العربية](README.ar.md) | [فارسی](README.fa.md) | [한국어](README.ko.md) | [Español](README.es.md) | [မြန်မာဘာသာ](README.my.md) | [Беларуская](README.be.md) | [پښتو](README.ps.md) | [دری](README.prs.md) | [አማርኛ](README.am.md) | [Soomaali](README.so.md) | [ትግርኛ](README.ti.md) | [Français](README.fr.md)

新增产品的官方来源：

- [Claude](https://code.claude.com/docs/en/desktop-linux)：官方签名 APT 源安装 `claude-desktop`；CLI 使用 `@anthropic-ai/claude-code`。
- [Grok](https://grok.com/product/download)：从官方页面解析 Linux 包，独立解包到应用目录。当前厂商包名沿用 `cursor`，Orvo 不将该包注册到系统，以便与 Cursor 共存；CLI 使用 x.ai 的官方安装器。
- Grok CLI 安装器的额外命令别名在临时 HOME 中生成，工作环境只发布 `grok`，避免把 Grok 注册成 `cursor-agent` 或替换其他产品的入口。
- [GitHub Copilot](https://github.com/github/app)：从官方仓库的最新 Release 选择对应架构的 `.deb`，使用发布的 SHA-256 校验；CLI 使用 `@github/copilot`。

Grok 与 Cursor 当前共用 `cursor:` 登录协议。回调只交给对应协议唯一运行的应用；若两者同时运行，需先关闭另一应用再重试登录链接，避免登录令牌送错。产品实际登录和使用仍需在 Linux 客机中验证。
