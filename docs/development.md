# Ramos · 工程开发与验证

2026-10-18，0.1.0-dev。五种协议都属于首版范围；当前交付是公共桌面骨架，不是已完成的远程客户端。

## 已实现

- Go / Wails 桌面入口与类型绑定；Vue / TypeScript / Naive UI 工作台，Pinia 管理低频状态。
- 五种协议的配置表单、默认端口、分组、搜索、新建、编辑、多标签与明暗主题。
- Go 校验连接字段，SQLite 初始迁移、事务、新建和更新；不含密码、私钥或令牌字段。
- xterm.js 实例的创建、尺寸适配与销毁；未连接时不接受命令输入。终端组件单独打包，按需加载。
- SFTP 双栏和 SSH 文件面板的未连接界面；RDP / VNC 的未连接视图。
- 本地终端入口、Shell/目录/环境变量配置、独立进程会话、有界输入输出、尺寸同步与关闭清理。Windows 进程层已实测，Unix 实机与原生输入法/剪贴板尚待验收。

未实现：所有远程协议链路、远程会话管理、凭据库、服务器信任确认、桌面高频数据通道、桌面画布、实际文件操作和传输。远程标签仍是配置视图；本地终端已使用独立的进程会话 ID。主题与标签布局尚未跨重启保存。

## 工具链

| 项目 | 固定版本 |
| --- | --- |
| Go | 1.27.2 |
| Wails | v3.0.0 |
| Vue / Naive UI | 3.5.44 / 2.45.3 |
| Vite / TypeScript / vue-tsc | 8.3.4 / 5.9.3 / 3.3.13 |
| Pinia | 4.1.0 |
| xterm.js / addon-fit | 6.0.0 / 0.11.0 |
| modernc.org/sqlite | v1.60.1 |

TypeScript 7.0.2 与当前 vue-tsc 的编译器加载方式不兼容，因此固定为已通过检查的 5.9.3。不要仅依据 latest 标签升级整组工具。

本机 Node.js 为 22.14.0。平台依赖参见 [Wails 安装文档](https://wails.io/docs/gettingstarted/installation/)；Windows 需要 WebView2，macOS/Linux 使用各自的原生 WebView 和构建依赖，不能以 Windows 构建替代其他系统验证。

## 运行

根目录：

```sh
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0
wails3 doctor
wails3 dev
```

构建入口为根目录 `Taskfile.yml`（含 `build/` 下公共与平台任务）和 `build/config.yml`；前端安装与构建由 Taskfile 调用 npm 完成，生产构建先进行 Vue/TypeScript 检查。`wails3 build`（或 `task build`）生成平台程序至 `build/bin/`，`wails3 package` 走平台打包任务。CLI 版本应与 go.mod 保持一致。

仅预览界面：

```sh
cd frontend
npm ci
npm run dev
```

浏览器仅使用内存示例，不调用本地配置库、不打开远程连接。生成的 `frontend/bindings` 绑定纳入源码；修改 Go 绑定方法后在根目录执行 `wails3 generate bindings -ts -i -d frontend/bindings .`（或 `task common:generate:bindings`）更新，不手工编辑生成文件。桌面模式通过运行时注入的 `window._wails` 判定。

检查：

```sh
cd frontend
npm run build
cd ..
go test ./...
go vet ./...
```

`main.go` 嵌入前端构建产物；新检出项目应先构建前端，再直接运行 Go 检查。正常 Wails 开发/构建流程负责生成前端资源。

配置默认位于 `os.UserConfigDir()/xterm-deck/connections.db`。可设置 `XTERM_DECK_DATA_DIR` 指向测试目录。配置包含主机与用户名，但没有密码或私钥；当前没有配置导入/删除入口。

本次使用项目 `work/bin/wails.exe` 和 `work/` 下的 Go/npm 缓存，未要求全局安装 CLI。`work/go.mod` 将临时模块缓存与主项目隔离，防止 `go test ./...` 扫描缓存源码；这些临时文件不纳入版本管理。

## 已验证与缺口

| 检查 | 实际结果 |
| --- | --- |
| Windows 环境 | Wails doctor 通过；Go 1.27.2、Node 22.14.0、WebView2 155.0.4283.60 |
| Go 单元测试 | `go test ./...` 通过：字段校验、IPv6、SQLite 保存/更新/重开、参数化输入、失败不写入 |
| Go 静态检查 | `go vet ./...` 通过 |
| 前端 | `npm run build` 通过，含 Vue/TypeScript 检查 |
| Windows 程序 | `wails build -s -trimpath -webview2 error` 通过；此前已单独构建前端，产物 15,146,496 字节 |
| Windows 启动 | 测试进程与窗口出现，独立数据目录创建 connections.db；尚未验证桥接表单交互 |
| 原生 UI 检查 | 自动化截图出现 `FrameArrived timed out`；重新选择并激活窗口后仍为 `window capture timed out`。不记为原生交互通过 |
| 浏览器交互 | 五协议视图、SSH 文件面板、新建空表单校验、IPv6 配置、新建/编辑、SSH 改 RDP 默认端口与域字段、搜索、明暗主题、刷新清除预览数据通过；所读控制台无警告/错误 |
| macOS / Linux | 未构建、未运行 |
| 协议与性能 | 未进行真实连接、吞吐、延迟、DPI、输入法或混合会话验收 |

初次工程验证的前端构建体积：主 JS 489.13 kB（gzip 147.99 kB），终端 JS 分块 333.44 kB（gzip 84.19 kB）。这些是资源体积，不代表运行内存或渲染性能。应用图标已在后续原生窗口标识调整中替换为项目终端图标，见下方记录。

下一步沿首版五协议共同里程碑推进：原生界面验收、会话生命周期与数据通道验证、受控协议服务端测试，以及三个系统的构建与运行证据。

## 2026-10-18 · 紧凑布局复核

按用户反馈去掉“个人工作区 / 连接工作台”顶栏和“本地工作区”卡片，品牌移至左栏顶部，主题入口并入标签行，存储／预览状态统一到底部。旧静态原型作为早期设计保留，当前界面以 `frontend/src/` 为准。

本次 `npm run build`（含类型检查）和 Windows `wails build -s -trimpath -webview2 error` 均通过。浏览器实际测量品牌与标签行均为 45 px 高并从顶部对齐，状态栏 29 px，页面无横向溢出；三个冗余文案均已移除。复核新建标签入口、弹窗取消、明暗主题和 SSH / SFTP 视图切换正常，所读控制台无警告或错误。开发预览曾缓存空样式，重启本机预览服务并刷新后恢复，最终按实际显示验收。

新主 JS 489.02 kB（gzip 147.91 kB），主 CSS 9.44 kB（gzip 2.51 kB）。本次没有改变后端或协议能力，也未补做原生 UI、macOS 或 Linux 验收。

## 2026-10-18 · 顶部工具栏

按用户提供的 WindTerm 布局参考，新增紧凑顶部工具栏，集中新建、编辑、连接、关闭当前标签、连接库显隐、SSH 文件面板显隐和主题切换；侧栏的大新建按钮移除。用户随后要求移除专注模式，相关按钮、事件、状态和图标已删除。

工具栏 43 px、标签行 35 px、地址状态条 32 px。浏览器复核新建与编辑弹窗、独立面板开关、主题切换、关闭标签、无标签时按钮禁用，以及工具栏方向键跳过不可用按钮；刷新后没有新增控制台警告，页面没有横向溢出。专注模式入口数量为零。

前端类型检查与生产构建、Windows 打包均通过。主 JS 493.18 kB（gzip 149.21 kB），主 CSS 11.07 kB（gzip 2.75 kB）。真实协议与原生 UI 的既有验证缺口不变。

## 2026-10-18 · 原生窗口标识

移除工具栏里的应用图标与名称，保留原生窗口边框，标题为 Xterm Deck。Windows 明确启用窗口图标；Linux 配置窗口图标和 ProgramName，保持 Wails v2.16.0 默认的 WebView GPU 策略。macOS 应用包通过 Wails 打包流程使用 appicon.png，图标显示遵循系统规则。浏览器不模拟原生标题栏。

图标源文件为 `build/appicon.svg`，生成的 `build/appicon.png`（1024 px）与 `build/windows/icon.ico`（16–256 px 多尺寸）一并保存。需要修改图标时，可在提供 sharp 0.35.5 的 Node 环境执行 `node scripts/build-icons.cjs`；正常构建直接使用现有资产，无需安装 sharp。Linux 提供 `build/linux/xterm-deck.desktop` 打包模板，发行时需把可执行文件、该桌面入口和名为 xterm-deck 的图标安装到标准路径；本次没有修改系统应用注册。

前端类型检查与构建、Windows 打包通过，EXE 为 15,177,216 字节。已从生成的 EXE 提取应用图标核对资源；浏览器刷新后确认工具栏直接以新建连接开始，重复品牌区已移除。主 JS 492.98 kB（gzip 149.16 kB）、主 CSS 10.65 kB（gzip 2.69 kB）。原生标题栏的视觉验收、macOS/Linux 构建与运行仍待完成。

## 2026-10-18 · 本地终端与会话基础

工具栏增加“本地终端”，标签加号提供远程连接与本地终端两个入口。桌面版选择已检测的 Shell、绝对启动目录（默认用户主目录）和本次环境变量。可把 Shell 与目录记在 WebView 本地存储，环境变量不保存。Windows 支持 PowerShell 7、Windows PowerShell、CMD，使用 ConPTY；macOS/Linux 使用登录 Shell 与 creack/pty v1.1.24。Windows PowerShell 启动时不加载 Profile，CMD 禁用 AutoRun。

终端实例与远程配置分离，切换标签保留进程及滚动内容；关闭标签或退出应用清理会话。正常退出保留输出与退出码，关闭标签后释放资源。最多 16 个本地会话；每会话输出队列上限 8 × 32 KiB，输入等待上限 256 KiB。拉取由 xterm 渲染完成回调驱动，前后台标签均持续读取，避免隐藏标签造成协议阻塞。实际吞吐、CPU、内存和输入延迟仍需测量，不能把有界缓冲当作性能跑分。

验证记录：

- `go test ./...` 与 `go vet ./...` 通过。额外测试有界队列、关闭解阻塞、跨块 UTF-8 字节保留、无效参数和关闭幂等。
- 设置 `XTERM_DECK_PTY_TEST=1` 后运行 `go test ./internal/terminal -run TestReal -v -count=1 -timeout=90s`：PowerShell 7 / Windows PowerShell / CMD 的真实输入输出、环境变量、启动目录、尺寸调整和退出码通过；PowerShell 中文输出通过。持续输出时关闭、多会话隔离、5000 行末尾输出和关闭后的子进程退出通过。
- `npm --prefix frontend test`：3 项真实 Pinia store 测试通过，覆盖切换保活、关闭失败保留标签、远程配置与本地会话隔离。测试以 Node VM 模块替换后端，不启动 Shell；Node 的实验性 VM 模块提示仅涉及测试工具。
- Vue/TypeScript 检查和生产构建通过，Windows Wails 打包通过。主 JS 约 516 kB，Vite 提示超过默认 500 kB 分块建议阈值；终端与配置弹窗已按需加载，后续结合启动指标优化。
- 终端包分别按 linux/amd64 与 darwin/arm64 交叉编译成功；这不是两个平台的 Wails 应用构建或运行验收。
- Windows 程序启动后只读控件检查确认本地终端按钮、菜单和工作台加载；浏览器验证两个入口和“请在桌面版中打开”提示。开发服务曾缓存旧生成绑定，重启后恢复，之后未出现新的控制台错误。

尚未完成：原生 WebView 内完整输入回显、中文输入法组合、剪贴板快捷键、多标签保留画面的端到端人工验收；macOS/Linux 运行、Unix 后台进程行为及三平台性能基准。浏览器预览不会执行本机命令，原生终端未通过 UI 自动化输入命令验收，不能把进程层测试写成完整 GUI 验收。

## 2026-10-18 · 主机树和可调面板

左栏改称“主机”，工具栏中的连接库开关移到分隔线中央。左右面板均可在分隔线上折叠/展开并拖动调宽；折叠后保留恢复入口。SFTP 本地/远端双栏可拖动调整比例。宽度和比例保存在 WebView 本地存储，窗口缩小时动态限制面板尺寸，显隐状态仍仅在本次运行中保留。终端沿用 ResizeObserver 随布局变化调整。

浏览器实测左栏从 246 拖至 326 px、右栏从 270 拖至 350 px，折叠/展开、刷新后宽度恢复通过；SFTP 双栏从 545 拖至 445 px。方向键 10 px、Shift+方向键 40 px 与 Home/End 边界通过；最终页面无横向溢出，拖动结束鼠标样式恢复正常。前端类型检查和构建通过。Windows 构建另存为 `build/bin/xterm-deck-layout.exe`，没有终止正在运行的旧版程序或其终端会话。窄窗口的实机拖动和 macOS/Linux GUI 验收仍待完成。


## 2026-10-18 · 五协议基础连接

详细端点和逐项结果以 `execution-plan.md` 为准。SSH、SFTP、Telnet、RDP、VNC 的适配层和界面入口已接入；Windows 另存构建为 `build/bin/xterm-deck-protocols.exe`。Go 单元测试/静态检查与前端类型构建通过；前端 store 共 5 项测试覆盖配置快照、多个实例、迟到取消和凭据不进入 Pinia。远程协议包完成 Linux amd64 / macOS arm64 交叉编译，不等同完整 Wails 应用运行。

真实测试默认跳过。按需在本地临时环境提供凭据，避免写进脚本或命令历史：

- `XTERM_DECK_REMOTE_TEST=1`：`go test ./internal/remote -run TestRealSSHAndSFTP -v -count=1`，密码来自 `XTERM_DECK_TEST_PASSWORD`。
- `XTERM_DECK_DESKTOP_TEST=1`：`go test ./internal/remote -run TestRealDesktops/RDP -v -count=1` 或 `/VNC`，各自密码来自同一临时变量；两台机器密码不同，分别运行。
- `XTERM_DECK_TELNET_TEST=1`：欢迎信息检查，无凭据；`XTERM_DECK_TELNET_LOGIN_TEST=1`：账号来自 `XTERM_DECK_TELNET_USER`，密码来自上述变量，运行 `TestRealTelnetLogin`。
- `XTERM_DECK_MIXED_TEST=1`：`TestRealMixedRemoteSessions`；额外读取 `XTERM_DECK_VNC_PASSWORD`。同时建立五种协议，再检查独立会话和统一清理。

这些集成测试使用用户指定的私网机器；SSH/SFTP 测试仅在新建独立目录中传输并清理。RDP/VNC 只验证首帧和鼠标发送，没有执行系统管理操作。测试中的首次指纹属于观察后固定，不代表经过独立可信渠道核验。GUI 首次连接仍要求用户确认。

浏览器刷新后验证“连接”弹窗提示桌面版执行，不提供输入凭据或发起连接的入口。预览服务曾缓存旧生成绑定，重启后恢复。新的隐藏 Windows 测试进程创建了独立配置库，未获取可见窗口，所以不记为原生画面或键鼠验收。

并发检查：`go test -race ./internal/remote` 通过。该记录覆盖单元/受控网络测试，不把未启用的真实测试计入。

真实混合会话的竞态检测复测未完成：VNC 5901 端口在该轮主动拒绝连接。先前普通混合测试通过；两条结果分别保留。

最终 Windows 产物：19,742,720 字节，SHA-256 `8A13A22471866AD7CE4FC99323008F1F6B0A272DB87F269BDCCD2FD7760D2E95`。本次新启动的隐藏测试进程已关闭，原有进程未终止。界面预览截图：`outputs/xterm-deck-protocol-entry.jpg`。

## 2026-10-18 · SSH rz / sz

新增 `internal/zmodem`，无新增运行时第三方依赖。Wails 生成绑定包含 `GetZmodemStatus`、`ChooseZmodemFiles`、`CancelZmodem`；SSH 关闭时同时释放协议状态。文件在 Go 层分块处理，界面只显示进度；传输期间暂缓终端 resize，结束后应用最新尺寸。

验证入口：

- `go test -race ./internal/zmodem ./internal/remote`：控制字节、分片、CRC 校验与损坏帧、非法文件名、超限包、同名保护、残留清理、普通终端透传、选择中关闭、取消后输入恢复。
- 临时环境设置 `XTERM_DECK_ZMODEM_TEST=1` 和 `XTERM_DECK_TEST_PASSWORD`，执行 `go test -race ./internal/remote -run TestRealZmodem -count=1 -v -timeout=120s`。地址为用户指定的 SSH 测试机，固定此前观察的主机指纹；凭据不入库和测试源码。服务器需有 `rz`、`sz`，测试不安装软件、不修改服务。
- 开发服务的 `/tests/zmodem-preview.html` 是明确标注的 UI 夹具：替换后端为内存状态，不连接服务器、不读本地文件、不进入生产构建。已检查进度/失败提示、一次自动选择、后台标签不抢占窗口、输入禁用/恢复、深浅主题及 460 px 窄面板。

实机双向传输及取消测试通过（含竞态检测）；Go 全量测试、静态检查和前端回归通过。原生系统文件窗口的完整端到端操作未验收，不能用浏览器夹具替代。新测试版单独输出 `build/bin/xterm-deck-zmodem.exe`，不停止或覆盖旧版运行进程。

最终前端类型/生产构建与 Windows 打包通过。ZMODEM 包的 linux/amd64、darwin/arm64 交叉编译通过（非平台运行验收）。Windows 产物 19,866,112 字节，SHA-256 `90185F007BC724716214EA967248C5D1810B352B4D62539D2860F8AA305602B4`。隔离 UI 验证截图为 `outputs/xterm-deck-zmodem-ui.jpg`，截图中的进度为夹具数据，真实传输结果以上述集成测试为准。预览服务因旧生成绑定缓存重启过一次，重启后验证未出现新的错误。

## 2026-10-18 · 连接凭据、错误库与协议图标

新建/编辑连接加入密码、SSH/SFTP 私钥与可选私钥口令；默认 Go 会话内记住，可主动勾选安全持久保存。编辑时只读取凭据方法/范围，不返回秘密。连接对话框默认复用配置，也支持本次手动输入；服务器身份核对保持独立。Telnet 仍在终端中登录。浏览器预览禁用秘密输入，不连接网络。

`internal/credential` 使用 `go-keyring v0.2.8` 的系统凭据库保护随机加密密钥，SQLite v2 保存 AES-256-GCM 密文及目标绑定。新密钥写入后，配置与密文在同一事务中提交；失败不改原配置。更新、清除、目标改变后淘汰旧凭据。完整算法与断电限制见架构文档。

验证记录：

- Go 全量测试、竞态检测、静态检查通过；覆盖会话内不持久化、数据库无秘密明文、重启读取、超过 Windows 凭据条目大小的私钥、篡改/跨配置复制拒绝、SSH/SFTP 复用、修改目标失效、系统库锁定、保存回滚、替换/移除、并发查询和 v1 数据迁移。
- 受控本地 SSH 服务通过完整 App 入口认证：错误指纹时认证次数为零，正确指纹时使用后端保存凭据；更换账号后禁止复用。本轮没有用真实账号做新的远程登录。
- Windows 系统凭据库独立测试通过：只创建随机测试密钥，读回并清理，不保存用户真实密码。入口：临时设置 `XTERM_DECK_KEYRING_TEST=1`，执行 `go test ./internal/credential -run TestNativeKeyringRoundTrip -count=1 -v`。
- 凭据包通过 linux/amd64、darwin/arm64 交叉编译；macOS Keychain / Linux Secret Service 原生操作仍需对应实机验证。
- 前端 6 项 store 回归、类型检查与生产构建通过。`/tests/credentials-preview.html` 是独立模拟后端夹具，已验证默认 session、主动 system、编辑不回填、目标变更提示、移除及复用请求不携带秘密；不代表原生完整 GUI 验收。
- 浏览器验证主机树和五协议标签、协议选择图标、深浅主题太阳/月亮切换，以及 1280×720 下新建窗口滚动区域和固定保存按钮的真实提交。旧生成绑定缓存通过重启开发服务恢复，后续无新页面错误。

应用生产代码统一使用 `github.com/cockroachdb/errors v1.14.0`，已固定依赖版本。用 `errors.New/Errorf` 创建错误，在 SSH、存储和终端边界用 `errors.Wrap` 添加上下文；保留 `errors.Is/As` 的错误链匹配。用户提示使用 `Error()`，不把 `%+v` 调用栈直接放到界面；不得把密码、私钥或完整连接请求写进错误消息。未启用远程错误上报。参考：[官方库说明](https://github.com/cockroachdb/errors)。

协议图标扩展现有 SVG 图标组件，覆盖 SSH、RDP、VNC、Telnet、SFTP 和本地终端；保留协议文字和可访问标签。深色主题的太阳按钮表示切换浅色，浅色主题的月亮按钮表示切换深色。截图：`outputs/xterm-deck-protocol-icons.png`。

Windows 新版单独输出 `build/bin/xterm-deck-credentials.exe`，保留正在运行的旧进程。新版启动后会将旧配置库升级到 v2，回退旧程序需使用升级前的备份。

最终 Windows 产物 21,907,968 字节，SHA-256 `CAD2D68871CF9B634FEB477620C44608D4B87D8E653C34CA34AD51FC7262ADCB`。桌面程序与图标截图已复制到此会话的交付目录，现有桌面窗口未被关闭或替换。

## 2026-10-18 · 会话菜单、上下文操作与协议标识

按用户反馈重新划分全局与会话操作：顶部只保留会话/查看菜单以及面板、主题快捷开关；连接/重新连接、属性、SSH 文件传输移至对应会话地址栏，起始页没有无效的灰色命令。查看菜单使用固定名称和勾选状态，文件传输项只在 SSH 下出现；不再重复列出起始页。会话菜单直接选择 SSH/RDP/VNC/Telnet/SFTP 或本地终端，选择协议会预设正确端口。

起始页标签仅显示主页图标，保留提示与可访问名称。协议标识统一为包含可读协议名称的 SVG 徽标，覆盖主机树、标签、列表、配置摘要和新建窗口；SSH 绿、RDP 蓝、VNC 紫、SFTP 青、Telnet 黄，本地为 LOCAL，不依赖颜色猜测协议。起始页实际列出保存的配置；连接成功后用运行标签替换该配置的预览，返回起始页不会停止会话。

验证：前端 8 项状态回归、类型检查、生产构建以及 Windows Wails 打包通过。浏览器实测菜单左右切换、上下选择、Enter 执行、Escape/Tab 退出，RDP 入口默认端口 3389、本地终端入口、纯图标主页、SSH 上下文操作、查看菜单勾选、深浅主题。左右侧栏拉到边界后，中央配置区域 320 px，无横向溢出；页面控制台无错误。浏览器中的示例数据仅用于界面检查，本轮未重新验收真实协议连接。截图为 outputs/xterm-deck-protocol-menu.png 和 outputs/xterm-deck-session-menu-review.png。

Windows 程序 build/bin/xterm-deck-menus-20261018-152527.exe，21,919,232 字节，SHA-256 60377F6F78FE298357C8FA79A269C55E10F1E019F0D676AEF47B3F8214D9C560。已复制交付目录并打开，确认进程存活及 Xterm Deck 窗口建立。此前运行中的客户端保持原状；原生窗口内完整操作验收仍由后续平台验证覆盖。

## 2026-10-18 · 线性协议图标

按用户选定的预览，使用 Lucide 1.17.0 的六个原始 SVG 图形替换文字徽标：SSH square-terminal、RDP monitor、VNC screen-share、Telnet ethernet-port、SFTP folder-sync、本地 terminal。主机树和列表使用 20 px，菜单和标签使用 16 px，摘要使用 30 px；笔画统一 1.7。主机树右侧、协议列、会话地址栏和新建选择器保留协议文字，深浅主题沿用同一组语义颜色。

仅取官方 npm 包中的六个 SVG 图形，不增加运行时图标依赖。完整上游 ISC 与 Feather MIT 许可保存在 frontend/public/third-party-notices.txt，生产构建复制并随 Wails 前端资源嵌入，也随交付程序附带。没有使用操作系统标志或竞争产品资源。

验证：前端类型检查、生产构建、8 项现有会话状态测试、Windows Wails 打包均通过。浏览器检查主机树、菜单六类图标、新建协议选择器、RDP 默认端口、会话标签和摘要的深浅主题；控制台无错误。浏览器展示示例配置，本轮没有重新测试远程协议连接。截图 outputs/xterm-deck-linear-icons.png。

Windows 程序 build/bin/xterm-deck-linear-icons-20261018-155316.exe，21,926,912 字节，SHA-256 07DFE99B3B095FD87535C895A1564D75DAFFC6D27DF5DE95416A06AFAB82B77C。已复制交付目录并打开，确认进程存活和 Xterm Deck 窗口建立；本轮未操作原生窗口中的远程连接。

### SSH 图标细化

根据用户对比图反馈，SSH 改为 Lucide terminal 的开放式 >_，去掉 square-terminal 方框，线宽 1.5；保留 20 px 主机树、16 px 标签及协议文字。同步更新图标来源清单与随包许可。前端类型检查、生产构建和 Windows Wails 打包通过；浏览器验证主机树、标签、会话地址栏和摘要，控制台无错误。本轮为纯图标修改，未重复协议实机测试。

新版 build/bin/xterm-deck-ssh-icon-20261018-155720.exe 已启动并确认 Xterm Deck 窗口建立。SHA-256 0739CC16AA64A0B6F0DB8F762FEC1036D56ABAF6E6832E326BC4961D48458547。界面截图 outputs/xterm-deck-ssh-icon.png 为示例数据。

根据后续反馈，SSH 命令符加入淡色圆角方框和主题背景，内部图形等比缩放并保留留白；其他协议不变。类型检查、生产构建、Windows 打包及深浅主题显示检查通过。新版 build/bin/xterm-deck-ssh-frame-20261018-155951.exe 已启动并确认窗口建立，SHA-256 3A882FF01227B56AEC953553E438C49D66B37870EF6B83ADFAB9CD00EDB21BC9。截图 outputs/xterm-deck-ssh-frame.png 为示例配置。


### 移除主机标题栏

按用户要求移除侧栏顶部的主机图标、标题及总数，删除对应样式，搜索框直接位于侧栏顶部。主机树可访问名称、分组、侧栏折叠与调宽保留。类型检查、前端生产构建和 Windows Wails 打包通过；浏览器确认标题栏已消失、搜索及列表布局正常，控制台无错误。仅为布局删除，未重复协议测试。新版 build/bin/xterm-deck-sidebar-20261018-160532.exe 已启动并确认窗口建立，SHA-256 93608D47195476CE23DE4578E689FB6BBD2D72A5E99DC274FD809C90719830C3。截图 outputs/xterm-deck-sidebar.png 为示例配置。


### 分组层级与搜索折叠修复

移除主机标题栏后，继续完成此前审查项：分组数量紧跟名称，文字展开箭头改为 SVG 旋转箭头；子项固定缩进并增加细层级线。整库仅有“未分组”时隐藏冗余分组行，直接显示会话；是否平铺依据完整配置库，不受搜索只匹配到一个分组影响。搜索计数显示匹配数/分组总数并提供可访问说明。

搜索与普通浏览使用独立折叠状态；每次新查询默认展开结果，用户仍可立即折叠/展开；清空搜索恢复普通浏览状态，空白查询视为未搜索。保存会话后展开其实际保存分组。

新增 6 项逻辑回归，连同现有 8 项共 14 项全部通过；前端类型检查、生产构建、Windows Wails 打包通过。独立浏览器夹具验证搜索前折叠、搜索中立即折叠/展开、清空恢复、分组/平铺切换、180 px 侧栏与浅色主题，控制台无错误。夹具仅内存示例，不进入生产构建，也未改动用户真实配置；本轮未重复协议连接测试。正式界面示例截图 outputs/xterm-deck-groups.png；平铺场景截图 outputs/xterm-deck-ungrouped-review.png。

新版 build/bin/xterm-deck-groups-20261018-161137.exe 已复制交付目录并启动，确认 Xterm Deck 窗口建立。SHA-256 A14CFC5FDEF0571A262074E514C2C907CF2D19BD539C9A1139DE122EB6F4D22E。

## 2026-10-18 · 远程桌面工具栏与显示模式

RDP/VNC 改用一个工具栏，统一地址、分辨率/显示比例、连接状态、适应窗口/原始大小、发送文本及属性。窄面板优先保留显示模式与操作，详细地址可通过协议提示查看。发送文本按需弹出，打开聚焦输入框，Escape 返回触发按钮，发送成功后返回画面。

默认适应窗口，ResizeObserver 根据会话实际视口等比例放大或缩小画面；原始大小保持远端 framebuffer 对应的 CSS 像素尺寸，超出部分用滚动条查看，小画面居中。后台会话切回时重新测量，各标签的模式独立保留。缩放不重建 framebuffer，不发起连接或修改远端分辨率，鼠标根据画面实际边界映射到远端坐标。

断开只显示一个提示，提供重新连接及默认收起的错误详情；不把 EOF 推断为服务器崩溃。收到过首帧时保留并调暗最后画面，明确标记停止更新，禁用键鼠及文本发送；首帧前失败同样可重连。已有服务器身份与凭据流程继续由连接对话框处理。

验证：新增 7 项缩放、坐标映射及错误解释回归，连同已有测试共 21 项通过；最终前端类型检查、生产构建及 Windows Wails 打包通过。隔离 `/tests/desktop-preview.html` 使用真实 App/DesktopPane 与模拟 PNG 帧，验证两协议、缩小/放大、原始大小滚动至底部、鼠标中心坐标、中文发送、Escape 焦点恢复、侧栏调宽、隐藏标签恢复、深浅主题、窄面板、首帧前失败、单一断开提示、详情展开和重连对话框；控制台无错误。此项为模拟传输 UI 检查，不代表本轮重新验收真实 RDP/VNC 键鼠链路，也不修复远端 Linux 桌面会话故障。

新版 `build/bin/xterm-deck-desktop-view-20261018-163911.exe` 已复制交付目录并启动，确认 PID 59636 存活及 Xterm Deck 窗口建立。文件 21,940,736 字节，SHA-256 `5A692D5D15EE8023EAFE477B492E9C817F4B019622DA679738385311072FED8E`。预览截图 `outputs/xterm-deck-desktop-fit-preview.png` 和 `outputs/xterm-deck-desktop-disconnect-preview.png` 明确标注模拟画面。


## 2026-10-18 · 产品交互修复与桌面尺寸

本轮统一保存配置与运行实例的行为：选择只激活已有实例，显式新开实例使用编号区分，重连原位替换；保存属性不切走运行页。标签支持自动滚入（包含关闭按钮）、溢出列表与拖动排序。起始页改为最近使用及选中摘要，移除重复的全量列表。新建表单按字段验证和聚焦，固定操作区，保护未保存修改，支持保存并连接；已有凭据且身份验证通过时直接连接。

增加关闭活动标签/退出应用确认、保留输出的主动断开；保存配置可复制、移动分组或删除，删除同步清理对应凭据。SSH 文件侧栏使用已有 SSH 认证通道，收起后继续传输。文件列表提供多选、排序、过滤、导航、新建目录、重命名、文件/空目录删除、同名跳过/保留两份及至多四项并行队列。文件子系统关闭和建立传输取消不再关闭共享 SSH 连接。目录失败、连接失败和空目录使用不同状态。终端新增搜索、字体缩放、快捷键帮助；保留 Ctrl+C 交给 Shell。

RDP 配置新增 desktopWidth/desktopHeight，SQLite schema 升为 v3，旧配置默认 0 表示按连接时窗口请求；可选择 720p、1080p、1440p、4K。服务端最终协商尺寸仍以实际事件为准。VNC 使用 ServerInit/DesktopSize 事件提供的服务端桌面尺寸。连接后的适应窗口仅缩放显示；没有新增 RDP 动态改分辨率或读取物理显示器尺寸的能力。

验证：前端 24 项状态/显示/分组回归及类型检查、生产构建通过；Go 全包测试通过；remote/credential/storage/terminal 的 race 检测通过。新增 v2→v3 迁移与分辨率持久化、凭据清理、本地文件原件保护、受控内存 SFTP 文件操作/通道复用/取消隔离测试。

隔离 UI 夹具 frontend/tests/product-preview.html 使用模拟连接与内存文件，未操作真实主机或用户文件。验收了单击复用、自动认证、错误聚焦、放弃修改、分辨率选项、12 个标签溢出选择、1000 px 布局、关闭传输提示、侧栏收起保活、同名保留、重命名、目录错误/重试、断开状态和重连原位替换、终端搜索及深浅主题。搜索组件的事件类型警告已修复；修复后未出现新警告。窗口分割线键盘调整后恢复原宽度。

本轮 Windows 构建：build/bin/xterm-deck-product-20261018-175228.exe。原生 WebView 下的完整键鼠/输入法/系统缩放及 macOS/Linux GUI 实测仍待进行，浏览器夹具不代替这些验证；VNC 测试机的 GNOME/systemd 故障未在本轮修改。
最终 Windows 预览已启动，进程 54528，窗口标题 Xterm Deck，检测到有效窗口句柄及 WebView2 子进程。产物 SHA-256：E785EF822DA0235054CB214C9E34D8C00A6E5EB8A733FCB7A918BF678D0012DF。此启动检查不等同于原生窗口的完整交互验收。
## 2026-10-18 · 成熟桌面交互优化版

应用菜单分为会话、编辑、查看、工具、帮助；常用工具栏承载新建、连接/断开、重连、属性、SSH 文件面板与终端查找。地址与状态集中到工具栏右侧，移除终端/SFTP 的重复信息条，桌面栏只保留协议专属操作。菜单随当前协议、连接状态与终端选择状态启用；会话属性分为连接、身份验证、远程显示、会话信息，保留错误聚焦、未保存保护及固定操作区。

标签新增上下文菜单，操作始终针对右键的标签；支持新开实例、原位重连、断开，以及关闭其他、右侧、已结束和全部会话。批量操作会先汇总确认，关闭失败时停止处理后续标签。本地终端重新启动也使用原位替换，并清理目标已关闭后的迟到进程。

终端默认右键显示复制、粘贴、全选、查找及字体操作；工具菜单可启用右键直接粘贴，Ctrl/Shift/Meta + 右键仍显示菜单。多行文本先展示内容和目标会话，确认后才进入终端；切换标签或结束连接会取消待确认内容。原生粘贴事件和快捷键共用此流程，Ctrl+C 继续传递给 Shell。修复浅色终端底部未填满的区域残留黑色背景。

验证：30 项前端回归、类型检查、生产构建及 Windows Wails 编译通过。本轮无 Go 后端修改，未重复上一轮的 Go 全包/race 测试。隔离 product-preview 夹具验证分区切换、错误分区与字段聚焦、取消编辑、后台标签关闭其他的目标/取消/确认、终端右键全选与菜单启用、查找、多行粘贴取消和发送、SSH 文件面板、1000 px 工作区与深浅主题；确认多行发送使用预期换行。隔离 desktop-preview 复核 RDP/VNC 的工具栏、原始大小/适应窗口、EOF 后的单一提示与禁用输入。控制台无错误或警告。全部使用模拟连接和内存文件，不操作真实主机或凭据。

产物：build/bin/xterm-deck-interactions-20261018-182016.exe，22,048,768 字节，SHA-256 CA21CA10C1CFB80F0989357B7539ED925E7DB733654B0446303B7066038B82AB。已复制交付目录并启动 PID 59680，窗口标题 Xterm Deck、有效窗口句柄及 WebView2 子进程已确认。此启动检查不代表原生窗口的完整交互验收；macOS/Linux、本机系统缩放和输入法仍待实机验证。输出截图 xterm-deck-interactions-workbench.png 与 xterm-deck-interactions-editor.png 明确标注模拟环境。

## 2026-10-18 · 移除重复工具栏

按用户反馈移除整排“新建会话 / 连接 / 重连 / 属性 / 文件 / 查找”常驻工具栏，以及起始页重复的新建按钮。保留应用菜单、标签上下文菜单及快捷键；标签“＋”紧跟最后一个标签，不再远置右端。当前会话地址/本地目录移入底部已有状态栏，不新增信息条。SSH 文件仍可经“查看 → SSH 文件面板”或分隔线展开；查找仍可经编辑菜单、终端右键或快捷键打开。RDP/VNC 的显示模式和发送文本保留。

验证：前端类型检查、生产构建与 Windows Wails 打包通过。隔离 UI 夹具验证主页唯一新建快捷按钮、加号菜单包含五协议和本地终端、SSH 文件与终端查找的菜单入口、13 个标签下的滚动/加号/溢出导航、底部地址显示；控制台无错误或警告。本轮为布局与入口整理，无新增协议行为，不新增实现镜像测试，也未重复真实协议连接测试。截图 outputs/xterm-deck-compact-home.png 使用模拟数据。

产物 build/bin/xterm-deck-compact-20261018-182851.exe，22,046,208 字节，SHA-256 DD559C198A71B666769962D7A933C59B91F9F5F52C5AF32B4673AD4C24202C71。已复制交付目录并启动预览；原生完整交互及跨平台验收范围保持不变。

## 2026-10-18 · 复制打开的会话

将标签右键和会话菜单中的新实例操作明确命名为“复制会话”。操作使用被点击运行实例保存的连接参数快照，避免已保存配置被修改后复制到不同主机；副本在原标签右侧插入并激活，用编号区分，不新增保存配置、不关闭原连接。若原标签在连接期间被关闭，成功的独立副本正常追加；取消或连接失败保留原标签。仍通过既有服务器身份及凭据流程认证，不从终端缓存提取凭据。

本地终端复制复用 Shell、原启动目录和本次环境变量，独立复制参数对象、启动新进程并编号；重新启动仍保留原编号。复制的是连接/启动参数，不克隆终端历史输出、已执行命令或远程 Shell 当前工作目录。

验证：新增 4 项生命周期回归，覆盖五协议副本邻接与关闭隔离、本地环境参数独立、失败/取消、源标签消失后的行为；合计 34 项测试通过。前端类型检查、生产构建和 Windows Wails 打包通过。隔离模拟 UI 验证从后台 SSH 标签复制、修改保存主机后仍使用原地址、关闭副本保留源会话、本地终端复制与启动目录/编号；控制台无错误。未连接真实测试机，本轮无 Go 后端修改。预览截图 outputs/xterm-deck-duplicate-session.png 使用模拟数据。

产物 build/bin/xterm-deck-duplicate-20261018-183523.exe，22,046,208 字节，SHA-256 EBD16CDADA648C92D6A5EDDC7F55C582619859ADFB81189B73B4F7651D46D623。已复制交付目录并启动供用户预览。

## 2026-10-18 · SSH / SFTP 双栏文件布局

参考 Xshell 配套 Xftp 的本地/远程并列文件管理习惯（https://www.xshell.com/docs/Xftp7_manual.pdf），SSH 文件侧栏与独立 SFTP 会话统一使用左本地、右远端的双栏。移除原 SSH 侧栏中互斥的本地/远程页签；不使用竞品图标或素材。

移除文件侧栏的固定 520 px 上限，按可用窗口空间计算最大宽度，保留终端可用区域。将旧窄侧栏偏好迁移为适合双栏的默认宽度；外侧宽度和内部两栏比例继续持久化。窗口缩小时临时约束显示，放大后恢复偏好；空间不足时在文件区内横向滚动，不挤出整个工作台。每栏提供主目录、上级、路径前往、刷新、独立筛选和点击表头排序，宽度不足时隐藏修改时间，文件详情仍可从提示查看。

上传指向右侧当前目录，下载指向左侧当前目录；传输队列保留在底部，收起后继续传输。切换目录清空选择和筛选，筛选移除隐藏选择；加载中和目录失败时禁止传输，错误重试继续访问失败路径，不误用旧目录。远端断开后仍可浏览本地，并提供直接重连入口。未增加递归目录传输或拖放上传。

验证：38 项前端回归（新增 4 项排序/过滤隔离与宽度边界测试）、类型检查、生产构建及 Windows Wails 打包通过。隔离 product-preview 夹具验证 SSH 面板 764 px 展开、1000 px 工作区收缩及宽度恢复、内部比例、独立双栏、深浅主题、独立筛选排序、同名保留上传、指定本地目录下载、收起传输保活、目录失败/恢复、断开后本地浏览及 SFTP 原位重连，控制台无错误或警告。修正模拟桥返回传输数组的引用共享，使其与真实 JSON 桥的快照语义一致。上述使用模拟连接与内存文件，本轮未操作真实服务器或用户文件，未重复 Go 协议回归；macOS/Linux 和原生完整交互验收仍待进行。

最终产物 build/bin/xterm-deck-sftp-layout-20261018-185943.exe，SHA-256 32E7546083C4CC216B9329BBF9E2E53930C997E3C7DFBC8E2F3A9C550C7DFAF4。预览截图 outputs/xterm-deck-ssh-sftp-dual-pane.png、outputs/xterm-deck-sftp-dual-pane.png 均为模拟数据。
最终交付版本已启动（PID 60092），窗口标题、有效窗口句柄和 WebView2 子进程已确认。启动检查不代替原生完整交互验收。

## 2026-10-18 · SSH 会话工具栏

按确认的方案，在 SSH 标签下方加入 32 px 高的会话工具栏，包含“文件传输（SFTP）”“查找”“更多”。SFTP 使用自有线性图标和文字，展开高亮，显示当前标签的 SFTP 进行中/排队数量；与现有查看菜单、分隔线共用 filesOpen 状态，收起后继续传输。每个 SSH 标签保留独立状态，切换标签关闭更多菜单；不把其他会话或 rz/sz 的传输误计入此按钮。

查找复用已有终端搜索并聚焦输入框。更多菜单提供增大字体、减小字体、恢复字号及清屏；清屏仅清理 xterm 显示缓冲区并保留提示行，不向远端发送 clear 命令，不改变 Shell 进程。字体/清屏操作后恢复终端焦点。工具栏支持方向键、Home/End 移动焦点，更多菜单支持键盘展开选择；终端未就绪或会话正在关闭时禁用相关操作。

验证：现有 38 项前端回归、类型检查、生产构建和 Windows Wails 打包通过。使用隔离 product-preview 模拟连接/内存文件验证工具栏与分隔线同步、搜索与 Escape 焦点、字体调整/恢复、清屏、模拟上传下载的当前标签计数、收起传输保活、两个 SSH 标签间状态隔离、菜单切换关闭、键盘选择、1000 px 工作区与深浅主题，以及独立 SFTP 标签无 SSH 工具栏。控制台无错误或警告。未进行真实主机传输回归，本轮无 Go 后端变更，也不代表三平台原生 GUI 验收完成。

产物 build/bin/xterm-deck-ssh-toolbar-20261018-192432.exe，22,056,448 字节，SHA-256 F127184EFCC7ECC1F4D961F0A18E4F4DEB0270981BE23085C69BE55BD0D69CE5。预览截图 outputs/xterm-deck-ssh-toolbar.png 使用模拟数据。
新版已复制交付目录并启动，PID 55928，已确认 Xterm Deck 窗口、有效窗口句柄及 WebView2 子进程。

## 2026-10-18 · 私钥选择、递归文件传输与桌面剪贴板

SSH / SFTP 的会话属性和连接认证窗口统一使用 PrivateKeyField。默认通过 Wails 原生文件选择器选择 OpenSSH / PEM 私钥，也保留粘贴入口；不依赖扩展名。后端限制为普通文件和 1 MiB，验证私钥格式、提示公钥/PPK 错选和加密口令需求。文件内容不进入配置明文、日志或浏览器预览，继续使用已有会话内凭据/主动勾选的加密保存。取消选择不更改原值；关闭表单后丢弃迟到结果。PPK 转换未实现。

SFTP 新增目录计划和递归传输，包括空目录、中文/空格名称；计划阶段拒绝链接、特殊文件及无法安全保存到本机的名称，上限 10000 项 / 64 层。目标独占创建，不覆盖或合并现存目录。每个任务使用独立子系统；取消/失败按创建清单反向清理，仅移除本次创建的条目，清理通道超时不再关闭整个共享 SSH。任务显示文件数与字节进度，路径可从提示查看。已失败/取消且清理成功的任务可从头重试；未清理完整时禁止直接重试并显示原因。尚不支持暂停、断点续传或递归删除。

RDP 使用 openrdp 的 CLIPRDR 与静态通道分片重组，发布等待服务端确认，读取等待文本响应，超时保留协议挂起状态并排空迟到响应，防止串到另一请求。VNC 标准 ClientCutText / ServerCutText 按 RFC 6143 Latin-1 转换；不支持的中文明确提示使用发送文本。两者通过现有桌面工具栏的剪贴板菜单显式发送/复制，不监视系统剪贴板、不自动粘贴执行。后台标签收到复制结果时不写入本地剪贴板，断开后禁用并收起菜单。

验证：Go 全包 race 检查通过；新增私钥格式/加密/大小/错误文件、目录往返/冲突/链接拒绝、上传及下载取消清理与重试隔离、RDP 剪贴板分片/拒绝/超时迟到响应、VNC 编码边界测试。前端 42 项回归通过，其中 4 项直接运行私钥组件脚本覆盖取消、替换、关闭迟到结果和错误恢复。类型检查、生产构建、Windows Wails 构建通过。Linux amd64 与 macOS arm64 的远程协议测试包交叉编译通过，不代表原生 GUI 运行验收。

真实测试机：SSH/SFTP TEST_SSH_HOST 的 PTY/UTF-8/resize/退出、普通文件不覆盖、目录递归往返通过；仅使用本轮隔离文件并清理。RDP TEST_RDP_HOST 首帧 1280×720、VNC TEST_LINUX_DESKTOP_HOST:5901 首帧 1920×1080 和鼠标移动通过；没有修改服务端桌面配置。剪贴板双向协议以受控消息测试验证，本轮未完成远端应用与本机系统剪贴板的端到端验收。

UI 使用明确标注模拟环境的 credentials/product/desktop 夹具，验证两处文件选择入口、加密提示、切换粘贴清空原值、文件夹入队、取消与重试、剪贴板双向反馈、VNC 限制提示与 EOF 禁用。未读取用户私钥或改变系统剪贴板。初次复用旧 5173 服务时生成绑定缓存未更新，改用隔离服务验证；最终重启 5173，已确认返回新 ChoosePrivateKey 绑定。验证服务曾报告一次 ResizeObserver 通知循环警告，未阻断上述操作，原生 DPI/尺寸矩阵需继续检查。

打包时 npm ci 遇到旧验证运行时加载的 rolldown DLL 占用；清理验证运行时、恢复锁定依赖后，分别执行前端构建和 wails build -s -m 完成。已恢复后台 5173 服务，未停止用户的旧客户端会话。

产物 build/bin/xterm-deck-key-files-20261018.exe，22,159,872 字节，SHA-256 60893E40A86C0DB675DEE061C6DE59F3591CF8BCD496F8CA99FB16042ECF7BDC。已复制交付目录并启动 PID 64024。截图 outputs/xterm-deck-private-key-preview.png、xterm-deck-folder-transfer-preview.png、xterm-deck-clipboard-preview.png 均使用模拟数据。
启动复核：PID 64024 响应正常，窗口标题 Xterm Deck、窗口句柄 15335620、WebView2 子进程 65308 均已确认。

## 2026-10-18 · 稳定性与诊断批次

远程 Service 增加统一终端所有权与 pending 操作等待。Telnet 现在与 SSH 一起在 Service.CloseAll 中回收，不依赖外层 TerminalManager.CloseAll 兜底；应用外层原先已有该兜底，因此不把本次发现描述为已证明的正常退出进程泄漏。连接取消/退出时避免迟到登记，取消结果统一返回 context cancellation。SSH wire 写入 10 秒期限，连接每 30 秒探测、10 秒等待响应；拒绝 keepalive 扩展视为有响应，不自动重连。

SFTP 由 NewClient 的不可见 session 生命周期改为拥有明确 SSH channel 的 NewClientPipe。取消可关闭正在等待 subsystem/version/Getwd 的通道；同一会话文件面板打开纳入 pending 和退出等待。正常服务器确认 channel-close 后不会影响 SSH 终端；若无法确认 channel-open 则取消时关闭整个 transport，若 channel-close 3 秒未确认也关闭 transport，避免一直挂起，保留明确的共享连接影响说明。SSH 文件面板清理不再持有 Service.mu。

新增 internal/diagnostic 有界内存 Journal。操作/协议为允许列表；错误只映射固定代码和文案，永不保留原始 error 字符串。关联编号采用每次运行随机 HMAC 盐，未保存地址/账户/路径/凭据/输出/剪贴板。保存最近 500 条且有轮换计数，线程安全快照独立复制；无自动落盘和上传。App.GetDiagnostics 包含版本、平台、Go 运行时、当前资源计数和事件；ExportDiagnostics 只在原生保存对话框选定后导出后端生成的 JSON，不接受前端任意内容或路径。错误提示不包含保存路径。

界面入口“帮助 → 诊断与排障”：手动刷新、只看未完成、匿名时间线、资源说明和报告导出。浏览器预览不会读本机诊断，加载/导出防重复、关闭后忽略迟到返回，刷新失败保留上一快照。报告中的 Go heap 和 goroutine 数不包含 WebView，也不是性能评级；同一时刻多个资源计数为分别加锁采样，不是事务快照。

验证：全包 Go race 通过；新增有界并发/脱敏/快照隔离分类测试、SSH/SFTP/VNC/RDP 握手取消、退出等待、25 次 Telnet 连接关闭与服务器 socket 结束、健康 SSH 拒绝探测/不回应探测、SFTP subsystem/version 停滞取消隔离。关键生命周期测试重复 5 次通过。前端新增 4 项诊断组件回归，合计 46 项通过，类型检查与生产构建通过。

真实测试：已授权 Linux SSH/SFTP 的 PTY/UTF-8/resize/退出、普通文件不覆盖、目录往返与隔离测试文件清理通过；五协议同时连接、桌面首帧、关闭 SSH 后独立 SFTP 继续工作、统一退出通过，启用 race。未改变远端服务配置或系统网络状态。Linux amd64 / macOS arm64 后端协议包交叉编译通过，不代表完整 GUI 验收。

UI 验证使用 product-preview 显式模拟数据：真实浏览器预览禁用读取/导出，夹具的诊断列表、异常筛选、资源展开、模拟导出反馈通过。截图 outputs/xterm-deck-diagnostics-preview.png 为模拟数据，资源数字不是实测性能。Wails 绑定生成后旧 Vite 模块缓存导致临时空白，重启本任务先前启动的 5173 服务恢复；当前预览进程 PID 61900。生产打包分别构建前端后使用 wails build -s -m -trimpath，避免 npm ci 与已加载的依赖 DLL 冲突。

尚未验收：原生 JSON 保存对话框、完整系统剪贴板和私钥选择链路、三平台 GUI、睡眠/唤醒和操作系统层断网恢复、持续混合负载。日志仅本次运行，崩溃恢复/跨重启留存不在本批次完成范围。

最终产物 build/bin/xterm-deck-stability-20261018.exe，22,232,064 字节，SHA-256 9F6B6F3B46FD6B13D281C907A2FA7EDE768319E2326D210508BCDAF6489B6CED。复制至本会话交付目录并启动 PID 68436；保留旧客户端。增强后的真实五协议测试确认 Service.CloseAll 返回时 TerminalManager 的保留/活动终端均为 0。

## 2026-10-18 · 统一设置首批

新增 preference.Values / Snapshot 及 App.GetPreferences / SavePreferences。设置与会话分开，存入同一 SQLite 的 app_preferences 表，结构版本仍为 3，以保持既有客户端读取连接和凭据的兼容性；偏好载荷有独立 version。INSERT / UPDATE 按预期 revision 比较，两个客户端并发写只有一个成功；无效参数、损坏内容、未知版本不静默恢复或覆盖。单次 API 有 6 秒上下文期限；未引入依赖。

Pinia preferences 为主题和终端偏好的唯一运行时来源，取代 workspace.dark 与独立右键粘贴 localStorage 写入。桌面首次 revision=0 时迁移已有深浅主题和右键粘贴；迁移竞争时读回已保存版本。浏览器预览仅内存保存。加载失败提示重试，保存成功前不更新生效状态。设置窗保存自己的基准 revision 和草稿，取消 / Escape / 关闭保护未保存修改，恢复默认只影响草稿，失败保留内容，可显式放弃后重新加载。

支持三种主题、六种字体候选（使用本机字体并回退，不安装）、10–28 px 字号、1–2 行高、500–50000 行缓冲、三种光标及闪烁、右键粘贴、多行粘贴确认。系统主题使用 matchMedia 变化监听并在卸载时清理。终端应用显示选项不重建 xterm，不设置已有终端的 scrollback；字号临时缩放保留每标签偏移，恢复命令返回全局保存字号。设置变化不会自动提交已等待确认的粘贴，断开终端仍可重新排布保留输出但不向后端 resize。

验证：全包 Go race 通过，存储新增四组测试覆盖重新打开持久化、保存时会话不变、参数边界 / NaN / Inf、旧 revision 和两个独立数据库连接竞争、损坏配置拒绝。前端 55 项测试通过，新增 9 项覆盖保存失败、首次迁移和迁移竞争、无效数据、并发串行、草稿取消 / 冲突、实际终端组件选项更新不重建 / 缓冲保留 / 临时字号、待确认粘贴不被设置变更自动发送。

浏览器 product-preview 使用模拟后端，验证工具菜单、终端 Ctrl+,、保存值重新读取、终端保留欢迎输出并从 16 调到 19 px、浅色主题联动、模拟写失败保持当前主题和草稿、放弃失败修改、主题快捷按钮共用配置。验收发现 Naive UI 实际内容类名为 n-card-content，修正设置窗滚动容器，720 px 高窗口保存按钮保持可见。绑定生成后旧 Vite 缓存曾报缺少 GetPreferences，重启本会话的旧预览进程后恢复；之后未观察到新增运行错误。当前 5173 进程为 PID 62768。截图 outputs/xterm-deck-settings-preview.png 为隔离模拟环境。

未进行真实协议网络回归（本批次未改协议层），也未模拟系统外观或操作原生窗口；Windows 原生完整交互、macOS / Linux 系统主题及字体 / DPI / 输入法仍需实机验收。主机树布局、最近会话和本地 Shell 偏好仍使用原存储；网络参数、配置备份与导入导出不属于本批次。前端构建后用 wails build -s -m -trimpath 打包，避免在运行中的 Vite 旁重新安装依赖。

最终产物 build/bin/xterm-deck-settings-20261018.exe，22,263,296 字节，SHA-256 11A02C5FF025F8B65D2833AA685ACC869EA14EDC32DB2D88E78D0A2514E5EE86。已复制本会话交付目录并启动 PID 40372，窗口标题 Xterm Deck、句柄 9834706、响应状态及 WebView2 子进程 67748 已确认；未关闭用户已有客户端。该启动检查不替代原生设置交互验收。

## 2026-11-18 · Wails v3 迁移

go.mod 升级 github.com/wailsapp/wails/v3 v3.0.0；rdp-go 仍走本地 replace ../rdp-go。main.go 改用 v3 application.Options / Services / AssetFileServerFS，退出确认改挂 events.Common.WindowClosing 钩子，行为与 v2 一致。前端绑定用 wails3 generate bindings -ts -i -d frontend/bindings . 重新生成；v3 绑定为普通接口，api.ts 在边界统一补默认值；浏览器预览仍不打开任何真实会话。

构建口径：生产包必须 wails3 task windows:build PRODUCTION=true（裸 wails3 build 走 DEV 分支，产物依赖 vite）；开发用 wails3 dev -config ./build/config.yml -port 9245。新增两个测试钩子：XTERM_DECK_WEBVIEW_ARGS 透传 AdditionalBrowserArgs（如 --remote-debugging-port=9222），XTERM_DECK_WEBVIEW_DATA_DIR 设置 WindowsOptions.WebviewUserDataPath，使隔离实例与在用实例并行时不再因共享 WebView2 用户目录报 8007139f。

验证：go test ./... 与 go vet 通过，前端 79/79、vue-tsc 与 vite 生产构建通过；生产 exe 实机启动供用户手动测试，隔离实例经 CDP 做端到端验收。macOS / Linux GUI 与 v3 下长稳运行尚未验收。

## 2026-11-18 · 服务器身份变更三档决策

起因：RDP 目标服务器证书轮换（notBefore 2026-11-17）命中既有指纹钉扎阻止；独立 TLS 探针证实为服务端换证。对照 mstsc（警告加 CertHash 落盘）、FreeRDP（/cert tofu/ignore）、MobaXterm（三按钮）、PuTTY（Accept/Once/Cancel）的恢复路径后，采用三档：阻止连接（默认）、仅本次接受不修改信任记录、信任新身份并更新记录；不引入 MobaXterm 式新旧密钥共存，避免削弱钉扎语义。

后端：Trust.Replace 仅在显式决策后覆盖并返回旧指纹供审计展示，Remember 与 Replace 共用原子落盘（临时文件 0600、Sync、Rename）；ConnectRequest.IdentityDecision 只接受空 / once / replace；SSH、SFTP、RDP 在身份 changed 时进入决策分支，once 与 replace 均强制 Remember=false，防止顺带覆盖。真实握手仍按用户审核过的指纹钉扎（SSH HostKeyCallback 常量时间比较、RDP CertificateSHA256），审核后服务器若再次变化依旧失败关闭。RDP 探针补充证书主体与有效期（notBefore/notAfter）；SSH 主机密钥无证书，字段留空。留痕收敛：journal 允许列表新增 identity-once / identity-replace，只记决策事件，不记指纹与地址，遵守 journal 脱敏契约（原方案曾设想记录指纹，已按契约收敛）。

前端：RemoteConnectDialog 在 changed 时展示三档单选，默认阻止并禁用连接按钮；同屏展示新旧指纹、证书主体与有效期，以及"先通过独立渠道核对"的警告；首次信任复选框仅在非 changed 时出现；identityDecision 经 types/api 传至后端。

验证：identity_decision_test.go 覆盖 Replace 仅显式覆盖、四档决策矩阵（阻止/once/replace/非法值）、信任文件状态与 journal 事件。隔离实例（独立数据目录、独立 WebView2 profile、CDP 9222）端到端 17 项 ALL PASS：真实服务器探针 changed/previous/证书元数据；闭端口 127.0.0.1:1 决策矩阵（不发送任何凭据）；信任文件 once 不变、replace 覆盖；journal 决策事件；弹窗三档单选、证书有效期、默认禁用与选 once 后启用；截图 Temp/xterm-deck-v3-identity-ui.png。全量 go test ./...、go vet、前端 79/79 与生产构建通过。

交付：build/bin/xterm-deck.exe，23,264,768 字节，SHA-256 03D8C2225D0199126F042445507E5711ABFD0549F1E59CA507C9B4100453A628；重启用户实例为 PID 6520（旧 PID 12204 为身份功能前代码）。真实配置目录的旧 RDP pin 此前经用户同意删除，备份 Temp/server-identities.backup-20261118.json，首次连接走首次信任流程。尚未验收：用户对真实 RDP 服务器手动复测三档决策；e2e 矩阵在闭端口验证决策与钉扎落盘，真实握手钉扎复核由单元测试与既有真实 SSH 测试覆盖。

## 2026-11-19 · FleetDeck 改名与项目迁移

改名：Xterm Deck → **FleetDeck**（舰队指挥台）。命名经定位契合／撞名／中文友好／品牌／易用五维打分与 GitHub/域名实测：FleetDeck 85.5 分居首（Flybridge 84、Wheelhouse 80 次之）；Wharf/SessionDeck/Flotilla/OpsDeck/Remora 等因同名活跃项目或正面撞车落选（OpsDeck 同名项目即同定位产品）。仓库与命令名 `fleetdeck`，Go module `fleetdeck`，productIdentifier `com.hq0101.fleetdeck`。

迁移：新项目 C:/Users/admin/GolandProjects/FleetDeck（origin hq0101/FleetDeck）。xterm-deck 全部提交历史以 `xterm-deck-legacy` 分支保存于新仓库（scaffold main 未合并、未 force push；提交迁移时可合并该分支接续历史）；工作树含全部未提交 WIP 完整拷贝（robocopy 校验树等价）。旧目录改名退役，保留 v2 对照 exe 与原始 git。

兼容：数据目录 `UserConfigDir()/xterm-deck` 首启迁移为 `fleetdeck`（迁移失败回退旧目录），实机确认 connections.db/信任库/备份已接管；keyring service 与 vault AAD 保留改名前常量（改动会孤儿化系统凭据／使旧密文不可解）；配置导出发 `fleetdeck-config`、导入兼容 `xterm-deck-config`；localStorage 键保留 `xterm-deck.*`；WebView2 旧 profile 未能在磁盘定位，界面偏好可能重置。环境变量族 `XTERM_DECK_*` → `FLEET_DECK_*`（含测试门控，见 testing.md）。wire：RDP ClientName `FleetDeck`、SSH `SSH-2.0-FleetDeck`、FTP 临时前缀 `.fleetdeck-upload-`。

清理与许可：移除临时 RDP trace 代码（壁纸调查结论为服务器会话状态；rdp-go 已钉扎发布版 v0.2.0，含 MCS Disconnect Provider Ultimatum，循环复测待用户执行）；LICENSE 附录填 Copyright 2026 hq0101；README 增双语 License 节（Apache-2.0）。历史条目与 v0.1.0 版本说明保留旧名不改写。

验证：go build/vet/test 全绿（module fleetdeck）；前端 79/79 + build；identity e2e 隔离实例 17/17 ALL PASS；生产 exe build/bin/fleetdeck.exe 23,267,328 字节；启动实机确认数据目录迁移（PID 2324）。

## 2026-11-19 · 界面国际化（zh-CN / zh-TW / en）与后端错误英文化

决策：界面全量国际化，首期简体中文、繁体中文、英文，设置中可切换，默认跟随系统（navigator.language，zh+tw/hk/mo/hant 归 zh-TW）。后端用户可见字符串统一英文；高频业务错误携带稳定码，长尾/库错误英文透传。对照社区实践（RustDesk 语言映射、electerm-locales、VS Code 语言包、Roo Code 显式约定）：UI 全翻译、应用业务错误按稳定 key 翻译、协议/库错误保留原文，避免猜测性翻译误导诊断。

后端：新增 internal/apperror（Error{Code,Detail}，Error() 输出 `code: detail`）——Wails v3 运行时只传输错误字符串（HTTP 422 {message,cause,kind}），稳定码以前缀形式过桥，前端解析。固定词表：authentication_failed / connection_refused / connection_timeout / connection_closed / identity_rejected / fingerprint_required / key_invalid / permission_denied / credential_unavailable；remote/service.go transportError 按 net.Error 超时与文本判定归类，context 哨兵透传；journal classify 先 errors.As(*apperror.Error)，移除中文模式匹配，脱敏契约不变。preferences 增加 Language（system/zh-CN/zh-TW/en，默认 system），存储解码覆于 Defaults() 之上并以 Version=0 哨兵保持 null/{} 拒收语义，旧 payload 缺字段自动补默认。profile 默认分组 `未分组` 为持久化数据契约，保留不改。

前端：vue-i18n@11（legacy:false），语言包按域拆分（sessions/connect/sessionView/dialogs 四 fragment × 三语，核心包含 common/errors/preferences/protocol 等），三语 key 树一致性、非空、占位符对齐由 i18n-locales 测试守护。错误分层：localizedError(raw,t,te) 纯函数剥 Error:/RuntimeError: 前缀，已知码 → errors.{code}（带 {detail}），i18n key → t()，其余英文透传；错误 ref 一律存原始值或 key，渲染时才翻译（语言切换即时生效）。内部哨兵英文化且永不翻译：UNGROUPED='未分组'（数据契约）、LOCAL_PROTOCOL='Local'、DISCONNECTED_BY_USER='disconnected-by-user'，显示经 t()。naive-ui locale/dateLocale 随语言联动。设置对话框外观区新增语言下拉（语言名用本族语原文，不翻译），走既有 draft/save/冲突流程。诊断对话框保持"不暴露原始错误"约定：失败存稳定 key，渲染翻译。

验证：go build/vet/test 全绿；前端 86/86（新增 i18n-errors 4 项、i18n-locales 3 项）、vue-tsc、vite build 通过；wails3 task windows:build PRODUCTION=true 产出 build/bin/fleetdeck.exe 23,458,816 字节。隔离实例 CDP 实测：设置 UI 完成 zh-CN → English → zh-TW → zh-CN 全循环，工具栏与保存按钮文案（Tools/Save、工具/儲存、工具/保存）逐档断言通过，语言偏好持久化于 app_preferences（"language":"zh-CN"）。测试脚本 Temp/i18n-cdp.mjs。

遗留：SessionActions.vue 无任何引用（历史残留死代码，未纳入翻译，待确认后删除）；浏览器预览示例连接的分组名为示例数据（非 UI 文案），保留中文；诊断时间格式仍 zh-CN（按时区/习惯待定）。

## 2026-11-19 · 交互审查与选中即复制开关

审查：对照 Xshell/MobaXterm/WindTerm/SecureCRT/Tabby 的操作习惯审查现有交互。已对齐：双击/Enter 连接、凭据与指纹齐全时自动直连、中键关标签、拖拽排序、标签右键菜单、Ctrl+Tab 循环、关闭运行中会话确认。差异清单（待用户逐项拍板）：选中不自动复制、右键默认菜单（rightClickPaste 默认 false）、无 Ctrl+滚轮缩放、侧栏单击未连接会话会打断当前终端回首页、无 Alt+1..9 切标签、无快速连接（须先保存）、分组单层无拖拽/组头菜单、桌面剪贴板手动收发（rdp-go CLIPRDR 待调研）、无 Ctrl+Alt+Del 入口、无终端分屏/自动重连。另发现死代码 TerminalPane.vue、SessionOverview.vue（与 SessionActions.vue 一并待确认删除）。

已实施（用户拍板：做成开关、默认关闭）：preferences 增加 CopyOnSelect/copyOnSelect（默认 false，旧 payload 解码自动补默认）；设置 → 交互区新增"选中即复制"开关（三语文案）；LocalTerminalPane onSelectionChange 在开关开启且选区非空时写入系统剪贴板（静默失败，不弹反馈），关闭时行为不变；右键粘贴默认值未动。

验证：go build/vet/test 全绿（storage 遗留 payload 测试断言 CopyOnSelect 补默认 false）；前端 87/87（新增 copy-on-select 开关行为测试：开启复制、关闭不复制、空选区不复制）、vue-tsc、vite build 通过；绑定再生成含 copyOnSelect；生产构建通过。隔离实例 CDP：旧 payload 首启默认 off → 开关置 on 保存 → 重开对话框读到 on → 还原 off，app_preferences 落盘核对一致。脚本 Temp/copy-select-cdp.mjs。

## 2026-11-19 · Xshell 交互与布局对齐（地址栏 / 嵌套会话树 / 习惯默认）

范围（用户拍板"按xshell改"，本期不含分屏；右键粘贴与选中即复制默认保持关闭）：快速连接地址栏、嵌套会话树+拖拽+组管理、单击不打断、Alt+1..9 切标签、Ctrl+滚轮缩放。

地址栏：ui/quickConnect.ts 纯解析器（`[scheme://][user@]host[:port]`，scheme 大小写不敏感映射 SSH/RDP/VNC/Telnet/SFTP/FTP/FTPS，裸地址用下拉默认协议；方括号 IPv6 与后端一致去括号存储、connectionAddress 回补；端口 1–65535；错误返回 i18n key）。QuickConnectBar.vue 置于工具栏下方通栏（协议下拉+地址输入+连接按钮），回车/按钮提交产生瞬态 profile（id `quick-*`）走既有 RemoteConnectDialog 身份/凭据流程，不自动保存；查看菜单可开关，localStorage `xterm-deck.quickbar` 持久化。Serial 不入地址栏（需设备参数）。

会话树：useSessionGroups 重写为树（group 按 '/' 拆段，数据模型不变；Map 首现序；递归 total；搜索保留匹配叶+祖先文件夹，双 collapsed/searchCollapsed Set 语义保留）；纯函数 groupMembers/renamedGroup 导出供测试与组件。SessionTree.vue 封装侧栏：role=tree/treeitem、aria-level/expanded、roving tabindex 方向键/Home/End/Enter/ContextMenu/Shift+F10；会话行 draggable 拖至组头（含未分组桶）→ store.save 改组；组头右键菜单＝组内新建/重命名/删除（未分组桶仅新建）；重命名＝单段校验（非空、不含 '/'、非保留名）后批量 save 前缀替换含子孙；删除＝确认后成员移未分组，绝不删会话；watch(selectedID) 自动展开祖先；defineExpose(expandAll/collapseAll/reveal) 供查看菜单与保存/移动后定位。树高亮跟随 selectedID（与活动标签解耦，本地终端活动时单击仍高亮）。旧侧栏样式自 styles.css 迁入组件 scoped。

习惯默认：workspace.selectProfile 仅选中（双击/Enter 经 connect 激活既有实例或发起连接）；App.shortcuts 增加 Alt+Digit/Numpad1..9 切标签（canvas 守卫之后，与 Ctrl+Tab 一致；无对应标签时不拦截）；LocalTerminalPane wheelZoom（Ctrl+滚轮复用 zoom 偏移逻辑，普通滚轮不动）；帮助弹窗增 Alt+1…9 与 Ctrl+滚轮条目；查看菜单增快速连接栏/全部展开/全部折叠（三语）。

修复与守卫：地址栏 placeholder 含字面 `@` 触发 vue-i18n 消息编译 SyntaxError 致组件整体不渲染——三语 placeholder 改 `{'@'}` 字面插值；i18n-locales 测试新增"真实 vue-i18n 编译器逐条编译全部文案"回归守卫（此前 118 项测试与 vue-tsc 均未能捕获此类错误）。SessionTree renaming/deleting ref 类型统一 undefined；renameError 存 key 渲染时翻译。

验证：go build/vet/test 全绿（后端零改动）；前端 119/119、vue-tsc、vite build 通过；生产 exe 23,474,688 字节。隔离实例（Temp/seed 播种 prod/web、prod/db、dev、未分组共 5 会话）CDP 27 项断言全过：嵌套层级与缩进、搜索保留祖先、单击不打断且高亮、双击开连接对话框取消后无新标签、Alt+1/2 切换、Ctrl+滚轮 13px→14px、非法 scheme 行内报错、ssh://fixture@127.0.0.1:1 走对话框（闭端口仅探测无真实认证）、组右键重命名 dev→staging 保留成员、拖拽 loose→staging、全部折叠/展开、地址栏开关；重命名与拖拽经 seed dump 核对落库（dev-box/loose 均 staging）。脚本 Temp/xshell-cdp.mjs、Temp/seed/main.go。

## 2026-11-19 · 修复会话编辑器关闭确认逻辑

问题：新建/属性编辑器在有未保存修改时点 X/取消/Esc，确认态以行内提示替换整个页脚（保存按钮被隐藏），且此后 X、Esc、遮罩全部无响应——标准关闭操作变成死控件，只能靠页脚小按钮退出，用户报"关闭弹窗的功能逻辑有问题"。

修复：行内 discard-prompt 移除，改为分层确认对话框（NModal preset=dialog，warning 图标，标题"放弃未保存的修改？"，继续编辑/放弃修改，放弃为 warning 按钮），与 Xshell 及本应用关闭运行中会话的确认模式一致。页脚永不劫持（取消/保存/保存并连接常驻）；编辑器 Esc 在确认态禁用（close-on-esc=!saving&&!discard），Esc 逐层退出：确认态 Esc/对话框 X/继续编辑＝回到编辑器，放弃修改＝关闭编辑器；无修改时 X/取消/Esc 仍直接关闭。三语新增 sessionEditor.discardTitle。

验证：前端 120/120（protocol-options 新增"脏关闭先确认、dismiss 留编辑、confirm 才 close"用例）、vue-tsc、vite build 通过；生产 exe 重建。隔离实例 CDP 33 项断言全过：无修改三通道直关、脏 X 开确认且页脚保存按钮仍在、Esc 逐层退出与重开、继续编辑/对话框 X 回编辑器、放弃修改关编辑器；截图核对确认对话框叠层与文案。脚本 Temp/editor-close-cdp.mjs、Temp/editor-shot.mjs。

## 2026-11-19 · 连接状态进入会话标签（tab-first 连接生命周期）

背景：原流程双击会话先弹 RemoteConnectDialog 模态，探测/连接/失败/重试全部发生在模态里，标签要等后端握手成功才出现；用户对照 Xshell/MobaXterm/Tabby/WindTerm/SecureCRT 等社区工具（一致为标签先行、状态在会话窗内、模态仅用于决策）后拍板"按这个方向出详细方案→按这个顺序开工"。

store（workspace.ts）：RemoteSession 增 pending?:boolean，state 复用 starting/running/exited/failed。beginConnect(profile,{afterID,replaceID}) 立即建标签：id 为前端 crypto.randomUUID() 兼作 requestID；replaceID 命中既有标签则原地转 pending（重连/重试不换槽），清传输计数。setStage/failConnect 仅作用于 pending 或失败态；abortPending＝cancelRemoteConnect(requestID)+drop（无确认）。disconnect/close 开头拦截 pending 走 abortPending；connect() 换接时前任为 pending 则跳过后端 close。后端零改动：requestID 本就只键控 pending cancel map，probe 与 connect 串行复用同一 requestID 合法。

pipeline（composables/useConnectPipeline.ts）：start＝beginConnect→探测身份+凭据状态并行（SSH/SFTP/RDP 才探测；usesCredentials 才查凭据）→已知身份且凭据齐备自动连，否则 stageDecision 并抛出 decision（模态数据）；decide(payload) 续连；retry 用最新保存 profile 原地重跑；abort/cancelDecision 清理。pending 期间 detail 存 i18n stage key（stageIdentity/stageConnecting/stageDecision），失败存原始错误串渲染时 localizedError。

模态与覆盖层：RemoteConnectDialog 重写为纯决策（身份三档 block/once/replace、凭据表单、useSaved），不再探测/连接/取消/busy；ConnectStatePane 新组件在 pending 期间替换真实会话面板（App 按 remote.pending 分支，:key=remote.id 保证换接后重挂载），connecting 显示 spin+阶段+取消，failed 显示错误 alert+重新连接/会话属性…/关闭。App 接线：双击/快速连接/重连/复制统一走 startConnect；运行中实例双击仅激活；关闭/重连守卫用 live()（pending 与 failed 不弹确认）；SSH 工具栏与文件侧栏 pending 期间隐藏。三语 connect 片段增 stageDecision/connectingTitle/failedTitle，删 credentialLoading/cancelConnect/recheck。

验证：前端 133/133（新增 connect-pipeline 11 项 vm 状态机用例：pending 先于后端、探测失败落 failed、同槽重试、未知/变更身份决策、取消决策、in-flight 取消清理迟到会话、close pending 无后端调用、exited 重连原地转换、VNC 跳探测；workspace 增 2 项 pending 守卫用例）、vue-tsc、vite build、go build/vet/test 全绿（后端零改动）；生产 exe 23,480,832 字节。隔离实例 CDP 48 项断言全过：双击立即出标签+窗内 connecting 无模态、闭端口失败落窗内 alert（本地化错误+三按钮）、重试同槽重跑、属性开编辑器绑定该 profile、failed/pending 关闭无确认、快速连接同路径、Alt+1 可达 pending 标签、本地终端回归（运行中关闭仍确认）。截图 Temp/connect-state.png 核对窗内失败态。脚本 Temp/connect-state-cdp.mjs、Temp/connect-shot.mjs。决策模态路径（真实身份/凭据交互）由 vm 用例覆盖，CDP 不做真实认证。

## 2026-11-20 · 清理死代码组件

用户批准后删除三个已确认无引用的组件：TerminalPane.vue（旧终端面板，被 LocalTerminalPane/SSH 面板取代）、SessionOverview.vue（旧首页概览卡）、SessionActions.vue（旧会话操作条，含硬编码中文，i18n 前遗留）。连带删除仅被 SessionOverview 使用的三语 sessions.overview 文案块；sessionView.terminal 命名空间经复核仍被 LocalTerminalPane 使用，保留。其余 import（vue/xterm/naive-ui/ProtocolIcon/AppIcon/types）均为共享模块，不动。

验证：前端 133/133（含 i18n 真实编译器逐条守卫，覆盖文案删除）、vue-tsc、vite build 通过；生产 exe 23,479,808 字节重建。隔离实例 CDP 回归两套全过：connect-state 48 项（tab-first 连接生命周期）与 editor-close 33 项（编辑器脏关闭确认）。期间 workspace.test.mjs 两次并行 worker 0xC0000005 崩溃、单跑 26/26 与复跑全绿，按既有 flake 处置。

## 2026-11-20 · 移除快速连接地址栏（用户决定）

用户看到地址栏截图后明确"这个功能不要了"。整体移除：QuickConnectBar.vue、ui/quickConnect.ts 解析器、tests/quick-connect.test.mjs（13 用例）、App.vue 接线（import/quickBarVisible/quickbar 命令/localStorage xterm-deck.quickbar/挂载）、AppToolbar 的 quickBarVisible prop 与查看菜单"快速连接栏"开关、三语 connect.quickConnect 文案块与 sessions.toolbar.quickBar 标签。会话树双击/Enter、首页连接按钮等入口不受影响；tab-first 连接生命周期保留。

验证：前端 120/120、vue-tsc、vite build 全绿；生产 exe 23,474,688 字节重建。隔离实例 CDP 三套全过：xshell（去快速栏段、dblclick 段更新为 tab-first 断言）24 项、connect-state（去快速连接 F 段）41 项、editor-close 33 项。Temp/xshell-cdp.mjs 端口统一 9223。CDP 套件顺序约定：connect-state → editor-close → xshell 最后且需重新播种（xshell 会重命名 dev→staging、拖拽 loose 并遗留本地标签）；workspace.test.mjs 并行 worker 0xC0000005 仍按 flake 复跑处置。

## 2026-11-20 · ZMODEM 协议拆分独立库 zmodem-go

用户要求协议层独立成库、他人 go get 即用。新仓库 github.com/hq0101/zmodem-go（本地 C:/Users/admin/GolandProjects/zmodem-go，Apache-2.0 由用户建仓时放置）：根包 zmodem，go 1.24（os.OpenRoot 下限），零第三方依赖（cockroachdb/errors 换标准库 errors/fmt）。wire.go/transfer.go 原样搬移；process.go→session.go：上游契约抽象为 Stream=io.ReadWriteCloser，Resize 用类型断言探测（含传输后恢复），Wait 移出库；哨兵导出 ErrTimeout/ErrCRC/ErrCancelled（文案不变）；导出符号补 doc 注释。安全边界（safeName/os.Root/O_EXCL/4GiB/128 文件）与全部超时硬编码保持行为不变。

测试自足：wire_test 搬移 + 新增 loopback_test（net.Pipe 双端回环：上传/下载全成功路径、内容含控制字符、终端恢复）、example_test（外部包名 zmodem_test 导入模块路径，证明对外可用）。独立性实证：干净临时目录（无 .git、无 FleetDeck 相邻）go list -m all 仅自身、go test 全过、-race 全过、全仓库零 fleetdeck 引用。

FleetDeck 侧：internal/zmodem 删除；internal/remote/zmodem_adapter.go 薄适配器（zmodemProcess 嵌 *zmodem.Process 补 Wait 透传 terminal.Process 契约）；service.go/app.go/真机测试改 import 库包；go.mod 开发期 require v0.0.0 + replace ../zmodem-go；v0.1.0 推送后（2026-11-20，commit a39d092，经用户授权提交推送）已去 replace 改 require v0.1.0，FleetDeck 侧改动保持未提交（用户明确本次只提交推送 zmodem-go）；bindings 重生成（common:generate:bindings），Status 模型移至 frontend/bindings/github.com/hq0101/zmodem-go/models，ZmodemTransfer.vue 同步。真机 lrzsz 互通测试仍留 FleetDeck（FLEET_DECK_ZMODEM_TEST=1 门禁）。

验证：库 build/vet/test/-race 全绿；FleetDeck go build/vet/test、前端 120/120、vue-tsc、vite build 全绿；生产 exe 23,481,856 字节；CDP 三套全过（connect-state 41、editor-close 33、xshell 24）。README 草稿（一句简介 en/zh + features + quickstart）待用户审；两仓库 commit/push/tag 均归用户。

## 2026-11-20 · 仓库与目录切换 fleet-deck

用户新建 GitHub 仓库 github.com/hq0101/fleet-deck（未走改名路径，旧 hq0101/FleetDeck 仓库仍在）与本地目录 C:/Users/admin/GolandProjects/fleet-deck（新仓库干净克隆，Initial commit 仅 LICENSE/README/.gitignore）。按 xterm-deck→FleetDeck 迁移先例复制工作树：排除 .git、frontend/node_modules、frontend/dist、build/bin、.task、Temp 各数据/webview 目录；其余源码/bindings/docs/Temp 脚本与截图全量落入新目录。Go module 保持裸 `fleetdeck`（仓库名与 module/品牌解耦的既定决策），二进制仍 fleetdeck.exe，品牌文案仍 FleetDeck。

验证（全部在新目录）：npm ci、vue-tsc、前端 120/120（期间两次并行 worker 0xC0000005 按 flake 复跑）、vite build、go build/vet/test 全绿；wails3 生产 exe 23,481,856 字节；隔离实例 CDP 三套全过（connect-state 41、editor-close 33、xshell 24）；真实数据实例改从 fleet-deck 启动。

待用户门禁：fleet-deck 首次 commit/push；旧 FleetDeck 目录退役标记与旧 GitHub 仓库处置（归档/删除）未执行。此后一切改动以 fleet-deck 为准。

### 旧目录退役保全（2026-11-20 补充）

用户已删除旧远端 hq0101/FleetDeck；本地 FleetDeck 与 xterm-deck 目录由用户在关闭会话/IDE 后自行删除（避开开放句柄与当前会话扰动）。删除前保全已落入 fleet-deck：Temp/history/xterm-deck-legacy.bundle（xterm-deck-legacy 完整历史，bundle verify 通过；是否 push 远端待用户）；Temp/legacy-exe/xterm-deck-v2-final-20261119.exe（最终 v2 exe，壁纸 A/B 基线）；10 月中间版 exe 约 600MB 经用户选择随旧目录丢弃（v2 源码可由 bundle 复编译）。用户 WIP（app_preferences.go、docs/execution-plan.md 等）确认已在新树。项目记忆已复制至 fleet-deck 键供未来会话继承。

## 2026-11-20 · SSH 连接/断开终端原生化（对齐 Xshell）

用户对照 MobaXterm/Xshell 截图要求连接过程进终端；明确不做 Return/R/S 键位。落地：store RemoteSession 增 slot（beginConnect 生成、换接不变），App pane section :key 改 slot → 换接不重挂载；LocalTerminalPane 生命周期重构：pending 即建 xterm（disableStdin 直到 running）、readTerminal 轮询门禁（仅 running 且非 pending）、pump 代际号防换接后旧轮询误伤、id 换接重绑保留缓冲、input/drain/resize 全门禁；终端行写入：挂载写"正在连接 {address}…"＋阶段行，state→starting(pending) 重试再写连接行，state→failed(pending) 写红色 localizedError 行，运行中退出/错误写红行或进程退出行，主动断开写灰行；notice 条对 pending-failed 提供 重新连接/会话属性…/关闭 三鼠标按钮（pane 新增 edit/close emits）。ConnectStatePane 收窄为非终端协议（RDP/VNC/SFTP 等）。三语 localTerminal 增 connectingLine/establishedLine；顺带删除已死 terminal.* 文案块（TerminalPane 删除后遗留，此前 grep 被 localTerminal 子串误配）。

验证：前端 125/125（新增 terminal-pane vm 4 项：pending 不输入不轮询、running 写入当前 id 且换接重绑、local starting 即 live、主动断开终结；workspace 增 slot 换接保持 1 项）、vue-tsc、vite build、go build/vet 全绿；生产 exe 23,482,880 字节；CDP 三套全过（connect-state 重写为终端行断言 33 项、editor-close 33、xshell 24）；截图 Temp/connect-state.png 核对终端内灰阶段行+红错误行+notice 按钮。调试中发现并修两处时序：闭端口拒绝快于 pane 挂载→挂载时补 failed 快照红行；retry 不重挂载→连接行改由 state→starting 转换触发（pending 标志在 failed 期保持 true，watch pending 不触发）。

边界：换接无缝（不重挂载）由 slot key 结构保证，闭端口 CDP 无法触发成功换接，真机验证待用户择机；S 保存滚回未做（用户明确不做键位）。

## 2026-11-20 · 项目改名 Ramos（fleet-deck → ramos，零提交）

用户拍板 Ramos（LoL 拉莫斯灵感轮最终选择；短期 GitHub-only，无域名计划；中文界面/文档直接用 "Ramos" 原文不译"拉莫斯"，避 Riot 中文译名撞车）。新仓库 hq0101/ramos + 本地 C:/Users/admin/GolandProjects/ramos（干净克隆），工作树自 fleet-deck 复制（排除 artifacts）。改名面：module ramos + 全量 import；RAMOS_* 环境钩子；Taskfile APP_NAME/build/config.yml productName/com.hq0101.ramos/windows info.json；exe ramos.exe；Wails Name/Title、index.html、三语关于/帮助、README 双语、docs 品牌文档（execution-plan.md 用户 WIP 与 development.md 历史不动）；拖拽 MIME application/x-ramos-profile；配置导出 ramos-config、导入兼容 ramos/fleetdeck/xterm-deck 三标签；诊断文件名 ramos-diagnostics-。不动项核验：keyring service "Xterm Deck / credential keys v1" 与 AAD "xterm-deck-credential-v1"、localStorage xterm-deck.*、UNGROUPED/DISCONNECTED_BY_USER 哨兵、zmodem-go/rdp-go 依赖。

数据目录迁移：UserConfigDir()/ramos，链式回退 fleetdeck→xterm-deck。实测发现真实 Roaming 目录被外部进程（索引/同步类）持有句柄致 os.Rename 恒 Access denied → 迁移增加拷贝回退：Rename 失败则 copyTree 到新目录、旧目录保留作备份不删除；拷贝也失败才回退旧目录。隔离副本核验 rename 路径（4 会话+pin+backups 随迁）；真实路径核验拷贝路径（ramos 目录 4 会话+server-identities.json+backups 齐全，fleetdeck 留备份）。调试教训：Git-Bash 混合大小写 AppData 与系统 APPDATA 共存时 Go 大小写不敏感取值命中系统项，env 重定向须用大写 APPDATA；go run 会去重 env 故探针与直launch exe 行为不同；占位 dist 解 embed 与 bindings 互前置。

验证：go build/vet/test 7 包全绿、前端 125/125（session-tree MIME 断言同步）、vue-tsc、vite build、bindings 重生成（bindings/ramos）、生产 ramos.exe 重建、CDP 三套全过（connect-state 33/editor 33/xshell 24）。真实数据实例自 ramos 启动。全程零提交；fleet-deck/FleetDeck/xterm-deck 旧目录与 Roaming/fleetdeck 备份待用户处置。

## 2026-11-20 · 交互/布局三批对齐（T 终端 Xshell / R RDP mstsc / V VNC 社区）

用户指示三方向：终端对齐 Xshell 等、RDP 对齐 mstsc、VNC 对齐社区客户端；分屏维持本期不含（用户复确认）。

T 批（终端）：URL 识别（xterm registerLinkProvider，设置 urlLinks 默认开，Ctrl/⌘ 点击经 Browser.OpenURL 开系统浏览器）；compose 撰写栏（Ctrl/⌘+Shift+E 或工具栏按钮，Enter 发送、Shift+Enter 换行、空态 ArrowUp/Down 翻历史 20 条）；Alt+拖拽矩形选择（pointer 捕获+overlay+按行 slice 复制）；滚动锁定（xterm onScroll viewportY<baseY 指示 chip＋回底按钮；xterm 原生不强制跟随）；Shift+Insert 粘贴；按会话日志（manager StartLog/StopLog tee raw 输出、Close 自动停、原生 SaveFile 选路径、pane 记录中 chip＋上下文菜单开关）。偏好加载 accept() 合并默认值后再校验——修复旧快照缺新字段致偏好加载失败/新开关失效的真缺陷。

R 批（RDP/mstsc）：全屏（Ctrl+Alt+Enter 或工具栏）＋自动隐藏连接栏（顶部移入显示 3s、可固定；含会话名/分辨率/SAS/特殊键/仅查看/退出）；Windows 组合键策略 desktopKeys=local/remote/fullscreen 默认 fullscreen（mstsc 同款），isSystemCombo/comboAllowed 纯函数；特殊键菜单 Ctrl+Alt+Del/Alt+Tab/Win/Ctrl+Esc（desktopCombo 按协议给 RDP set-1 scancode＋extended / VNC keysym 序列，rdp-go SubmitKey 已支持无需改库）；连接分辨率策略 desktopResolution=session/window/screen 默认 session（保持原行为）。

V 批（VNC 社区）：仅查看开关（inputAllowed 门禁 point/key/text/combo，canvas tabindex/aria 同步，工具栏＋连接栏＋红字指示）；截图保存 PNG（canvas.toDataURL→新增 app.SaveImage 原生 SaveFile＋base64 落盘 0600）；VNC server cut text→本机剪贴板自动同步（vncAutoClipboard 默认开，2s 轮询静默读取去重）；shared=1 握手现状即社区默认不动；Tight/ZRLE/压缩/画质/本地光标属后端另批门禁未动。

验证：vm 128/128（新增 desktopKeys 组合键/策略 2 项、URL provider scan/range/activate 1 项、日志 tee Go 测试 1 项；harness 补 @wailsio/runtime、Terminal registerLinkProvider/onScroll/buffer、element pointer stub、preferences stub）；go build/vet/test 全绿；vue-tsc/vite build；生产 exe 重建；CDP 四套全过（connect-state 33/editor 33/xshell 24/terminal-ux 16）。桌面态 UI（全屏栏/特殊键/仅查看/截图/自动剪贴板）依约定不做真实认证 e2e，待用户 LAN 真机目验；vm 覆盖策略与键序。vm worker 0xC0000005 flake 今日高发，复跑至全绿为准。

## 2026-11-20 · 握手 EOF 友好文案（connection_eof）

用户真机 SSH 到已关机的 LAN guest 报 raw `ssh: handshake failed: EOF`。零认证探针定性：TCP connect 成功但对端 accept 后零 banner 即关闭 → 属"握手期对端断连"，**非 timeout 类**（timeout=等不到回应；refused=TCP RST；EOF=连上但对方不说话就挂断；成因：关机 guest  behind NAT/转发代 accept、sshd 未起/崩溃、wrappers/MaxStartups 拒绝）。

落地：transportError（仅连接/探测期调用，全会话协议共用）新增 EOF 分支 → apperror 稳定码 connection_eof（errors.Is(io.EOF) 或错误文本 eof 结尾）；三语 errors.connection_eof 友好文案（"远端接受连接后未响应即断开：主机可能已关机、服务未运行或拒绝接入。{detail}"），红行与详细信息经 localizedError 受益；journal 固定词汇补 connection_eof 英文条目。

验证：Go transport_test（EOF 三形态归类、refused 不变、DeadlineExceeded 保持不包裹）；vm i18n-errors 新增映射用例（129/129）；CDP 新套件 Temp/ssh-eof-cdp.mjs：本地 accept-即-close 监听模拟关机 guest，断言友好文案出现、不误标超时、notice 在位；refused 夹具回归仍"连接被拒绝"不误标 EOF；connect-state 复跑全过。生产 exe 重建、真实实例重启。

### 终端阶段行配色修正（2026-11-20 补充）

用户反馈灰字（ANSI 90）阶段行在深色底上过暗不显眼。writeLine 调色：info=青 36（连接/阶段/主动断开行，深浅主题均可读）、ok=绿 32（连接建立行）、red 31 保持；截图 Temp/connect-state.png 核对青色行清晰。vm 129/129、vue-tsc、vite build、生产 exe 重建、真实实例重启。

## 2026-11-20 · 首页启动台（Moba 派，社区调研后用户拍板）

调研结论：主流两派——启动台派（MobaXterm 首页=快捷按钮+最近 session+恢复上次会话按钮、Termius/Royal TS 主机 dashboard）与管理器即首页派（Xshell 默认会话管理器/可选启动会话对话框、SecureCRT 连接对话框、WT/Tabby 直开本地）。原首页为被动空态（两不靠）。按启动台派落地：

SessionStart 重写：快速开始行（本地终端/新建会话/SSH/RDP/VNC/Telnet 协议预设一点开预填编辑器，App create(protocol) 复用）；最近使用真列表（store recentEntries 带 at 时间戳，localStorage xterm-deck.recent 兼容旧纯 id 数组；单击直连、悬停属性、上次连接时间）；恢复上次会话按钮（store lastTabs 持久化 xterm-deck.lasttabs，watch remotes profileID 序列；restoreLast 逐个重连、运行中跳过）；全部会话可搜索分组列表上首页（单击直连、悬停属性；与侧栏单击仅选中刻意区分：首页=发射面）；宽屏双栏窄屏堆叠（container query 860px）；空态与快捷键芯片保留（补 Alt 1…9）。

语义边界：失败连接不入最近（remember 仅成功时，与社区一致）；lastTabs 含失败标签故恢复按钮仍可用。

验证：vm 131/131（新增 session-start 2 项：recent 映射/删除过滤/时间格式、搜索过滤/分组桶）；CDP 新套件 Temp/home-cdp.mjs 12 项（动作行/预设/全量列表/搜索/单击直连/失败不入最近/注入 recent 渲染时间/预设编辑器/VNC 选中/恢复重连/重载后恢复按钮存续）；回归四套全过；生产 exe 重建；首页截图 Temp/home-launchpad.png。CDP 教训：svg <title> 计入 textContent（按钮匹配用 includes）；同 webview profile 的 localStorage 跨套件存留需开头清空；runtime 调用 body 为 {object,method,args} 且 objectID 不易得——测试注入存储改走 seed dump argv。

## 2026-11-20 · Xshell 式分组管理（空分组一等对象）

用户问"分组从哪里创建"暴露缺口：分组原为会话 group 字段派生，空分组无处挂、无"先建结构再放会话"路径。按 Xshell 会话管理器方案补齐：

后端 groups.json（data dir，0600）＋ListGroups/SaveGroups bindings（SaveGroups 校验路径段/保留名/去重）；store emptyGroups＋createGroup/renameEmptyGroups/pruneEmptyGroups；useSessionGroups 第三参 emptyGroups 合并空节点（含祖先链）、搜索 selfMatch 保留空组且组名匹配保留该组直接成员（原语义回归测试锁定）；SessionTree 树根"新建分组"按钮＋组头菜单"新建子分组"＋新建对话框（父路径 placeholder、重名校验 groupMenu.exists）；重命名/删除联动空组列表（删除仍保"成员移未分组、绝不删会话"安全语义）；编辑器 groupOptions 合并空组；拖拽可落入空组。

验证：vm 132/132（新增空组树/搜索/flat 用例；session-tree 菜单期望含 newsub；harness 补 composable/store/api stub）；Go 7 包；CDP 新套件 Temp/groups-cdp.mjs 12 项（建根组/子组/零计数/拖入空组/重命名传播/编辑器选项含空组/删空组/删非空组成员存活）＋connect-state/editor/terminal-ux/xshell 回归全过（xshell 需独立新种子实例 9224，避免 groups 套件移走会话的状态串扰）。

教训：插入式脚本锚点在插入后仍存会导致重复插入（需幂等 sub＋去重）；bash/python 双层转义用脚本文件规避；进程清理只杀本次启动跟踪的 PID 或另起端口实例，分类器拦截按名/按最新 CreationDate 的批量 kill（正确）。

## 2026-11-20 · RDP 剪贴板自动同步（ramos-only，不改 rdp-go）

核实 rdp-go 能力已齐：cliprdr.Client.Handle 已发 RemoteFormats announce；cliphost.Host（Windows）已有 Changes()/Current()/Read()/Offer() 本地监听，host_other.go 为非 Windows stub。缺口全在 ramos：clipboard.go handle() 只喂手动等待请求、无本地监听接线、无自动开关。

落地：远端→本机复用 VNC 同款 2s 静默轮询 read＋去重（shouldAutoClipboard 纯函数按协议/偏好/活跃态门禁，desktopView.ts＋vm 8 断言）；本机→远端 Service.watchLocalClipboard：cliphost.Open→Changes()→Current/Read(CF_UNICODETEXT=13)→utf16 解码→exchange publish，策略回调 SetAutoClipboard 接 app 偏好（RDPAutoClipboard），非 Windows Open 失败优雅退手动；设置 rdpAutoClipboard 默认开（mstsc  parity）＋三语。

顺带修真缺陷：后端 preference.Values 缺 urlLinks/desktopKeys/desktopResolution/vncAutoClipboard 字段 → Save 丢弃新偏好、重启静默回默认。补字段＋Defaults＋Validate 枚举；storage Load 本就按 Defaults 解码（缺键保默认）✓。Go preferences_test 2 项；CDP clipboard-policy 9 项实证开关默认/切换/重载存续（持久化修复证明）。

验证：vm 133/133、Go 8 包、vue-tsc/vite build、生产 exe 重建；CDP 七套全过（clipboard-policy/connect-state/editor/terminal-ux/home/groups 于 9225，xshell 于全新种子 9226 避免状态串扰）。真机剪贴板互拷待用户 LAN 目验（Windows→Windows 双向；mac/Linux 本机→远端降级手动）。

## 2026-11-21 · VNC Tight/ZRLE + 压缩画质 + 本地光标（ramos 自研客户端，无库改动）

规范核对（TigerVNC rfbproto / vncdotool 镜像）：Tight 控制字节低 4 位=复位 zlib 流 0-3、bit7=0 基本压缩（bits5-4 流号、bit6=read-filter-id）、bit7=1 时 0x80 fill/0x90 jpeg/0xA0 png；filters 0 copy/1 palette/2 gradient；伪编码 RichCursor=-239、quality=-32+level、compress=-256+level。

落地 vnc_encodings.go：ZRLE 64x64 tile 五子编码（raw/solid/packed palette 1-2-4 bit/128 plain RLE/129 palette RLE，255 延续长度）；Tight fill/jpeg/png/basic(copy/palette/gradient 预测器 mod256)；RichCursor 像素+掩码→PNG 缓存。关键修复：compress/flate 默认 bufio 预读会吞掉未压缩前缀 → vncWire 实现 io.ByteReader（共享 bufio 单字节供 inflate）消除越读；长度前缀为压缩段长度，解码按已知解压尺寸流式解析（ZRLE tile 循环/Tight palette/gradient 尺寸可算）。

协商：SetEncodings [Tight7, ZRLE16, Hextile5, CopyRect1, Raw0, DesktopSize-223, quality, compress, RichCursor(可选)]；VNCOptions{Compression2, Quality8, LocalCursor true} 经 Service.SetVNCOptions 接 app 偏好（后端 Values 同步补 vncCompression/vncQuality/vncLocalCursor 防 Save 丢弃）。光标传输：XD01 帧头后加 u32 cursorLen＋XC01 块（visible/hot/PNG），前端覆盖 canvas 本地绘制＋cursor:none；关闭本地光标则不广告 -239、远端画面自带光标。

设置：压缩/画质 0-9 数字输入＋本地光标开关＋三语。验证：Go 解码单测（ZRLE 五子编码/Tight 五形态/光标掩码透明）＋7 包全绿；vm 133/133；CDP vnc-policy 10 项（默认值/修改/重载存续/恢复）＋六套回归全过（xshell 9228 新种子）。真机 Tight/ZRLE 协商与光标目验待用户 LAN .135。

## 2026-11-21 · 会话表单首屏化（Xshell/PuTTY 首屏即连接屏对齐）

用户体感反馈"会话表单很难用"。社区对照：Xshell 连接 tab＝名称+协议+主机+端口一屏；PuTTY Session 单屏含 Saved Sessions 名称+Open；Moba SSH tab 含 username；Tabby/WT name 置顶单页。我们原把名称/分组拆到第四节"会话信息"，首屏空白、建会话需跳节。

改造（方案 1-5 全落）：① "会话信息"节撤销，名称(可选,留空默认主机地址)+分组下拉并入"连接"首节（名称置顶），左导航剩 连接/身份验证/跳板与隧道(+RDP/VNC 远程显示)；② 新建自动聚焦主机输入（Serial 聚焦设备）、编辑聚焦名称；③ Enter=保存并连接（form submit，桌面端；预览端=保存），Esc 脏确认保留；④ 凭据独立节+首屏"设置凭据→"链接保留；协议切换保留 host/username、port 仅未手改时随协议默认（原语义已满足）；⑤ 编辑同布局。三语 headingConnection/hintConnection 更新、organize 三键删除。

验证：vm 134/134（新增首屏合并断言）；CDP 新套件 editor-first 12 项（聚焦/首屏名称/分组/导航无会话信息/Enter 建 pending 标签/仅保存不连/脏 Esc 分层）＋editor-close 33＋connect-state 33 于新种子实例全过。CDP 教训：合成 KeyboardEvent Enter 不触发浏览器默认表单提交，须派 submit 事件；modal 过渡期聚焦需轮询等待。

## 2026-11-21 · 逐会话终端外观覆盖＋备注字段（Xshell 逐会话覆盖对齐）

Xshell 属性对话框提供逐会话终端/键盘/外观覆盖（全局默认＋会话例外两层）；我们原仅全局偏好。补齐：connection.Input/Options 增 Note＋TermOptions{FontSize,FontFamily,LineHeight,CursorStyle,CursorBlink(*bool),Scrollback}（omitempty/零值=继承），options_json additive 无需迁移；前端 TermOverride 类型＋preferences.effectiveTerminalSettings 纯合并函数；LocalTerminalPane 以 effective 设置渲染（scrollback 保持仅挂载时生效的既有语义——回归测试锁定，全局改 scrollback 不影响已开终端）；编辑器新增"终端外观"节（SSH/Telnet/Serial）六字段留空继承＋placeholder 显示全局值，首屏增备注 textarea（≤500 字）；保存 payload 携带 note/term（空 term 省略）；三语 20 键。

验证：Go term 往返回归单测＋8 包全绿；vm 136/136（merge 继承/保存 payload/空 term 省略）；CDP editor-term 10 项（节存在/覆盖持久化/备注持久化/RDP 隐藏节）＋editor-first 12＋editor-close 33＋connect-state 33 全过。CDP 教训：n-input-number 合成 input/blur/Enter 均不提交模型（真实可信事件才提交），持久化断言改用 n-select 点击路径；数字输入覆盖由 vm setTerm 用例覆盖。

## 2026-11-22 · SSH keyboard-interactive（OTP / MFA）认证

用户问"支持 mfa 认证吗"。盘点：SSH 原仅 password/publickey 单因子；Telnet/Serial 登录即终端交互天然支持文本 OTP；RDP NLA 仅 NTLMv2/Kerberos（智能卡/AD FS 前置 MFA 不支持，会话内 Windows 登录 MFA 可在桌面里交互）；VNC 仅标准密码。缺口＝SSH keyboard-interactive（Xshell/Tabby 的 MFA 主路径）。

后端：interactive.go 新增 interactiveBroker——SSH 回调阻塞期间把挑战"停放"，前端轮询 PendingRemoteChallenge 取题、RespondRemoteChallenge 回填（沿用全拉取架构，不引入 Wails 事件）；多轮挑战逐轮停放；零问题 banner 按 RFC 4256 3.3 自动应答不弹窗；应答数校验；90s 挑战超时（challenge_timeout 稳定码）＋ctx 取消。handshakeSSH 方法链：interactive 方式=[KI]；key=[PublicKeys,KI]；password=[Password,KI]——x/crypto auth loop 只试服务器允许的方法，故 PAM-only、key+OTP partial-success 自动到达弹窗而纯密码服务器永不弹窗；交互请求握手 ctx 改 cancel-only，传输 deadline 由回调按挑战窗口外推（初始 12s 仍兜底 pre-auth 停滞）；SSH/SFTP connect/probe 操作背压超时 20s→300s（跳板在 probe 阶段真实认证，同样挂 broker）。Credentials 增 Interactive(bool)＋Challenge(func, json:"-")；SSH banner FleetDeck→Ramos。

前端：useConnectPipeline 增 challenge 轮询（250ms，probe 与 connect 全程覆盖、跨标签单对话框、取消/关标签自清理）＋answerChallenge/cancelChallenge；新组件 InteractiveChallengeDialog（多问题、echo=false 掩码、autofocus、Enter 提交、90s 提示）；RemoteConnectDialog 增"键盘交互（OTP / MFA）"单选项（仅 SSH/SFTP，不保存任何秘密）；三语 challenge.*＋connect.interactive*＋errors.challenge_timeout。OTP 永不落盘：vault 不新增 method。

验证：Go 新增 9 项（纯 KI/key partial-success 后 OTP/多轮 echo 标志/零问题 banner/ctx 取消/超时码/纯密码不弹窗/错密码回落 KI/应答数校验）＋8 包全绿；vm 143/143（pipeline 新增 7 项：interactive 标志/停放弹窗/多轮/取消中止/关标签自清理/非 SSH 不轮询；--test-concurrency=1 串行避开已知 worker segfault flake）；vue-tsc 通过；生产 exe 重建。CDP 新套件 mfa-9234 26 项全过：本地 Temp/ki-server（仅 KI、码 123456、echo shell）实证 错码→认证未通过失败关闭、重试正确码→终端收到 shell banner、取消挑战→pending 标签中止；服务器日志 rejected/accepted/EOF 与截图 Temp/mfa-challenge.png 留证。

顺带修两处陈旧测试（非本批引入）：desktop_test PNG 偏移未跟上光标批的 cursorLen 字段（改按 32+cursorLen 解析）；vnc_encodings_test jpeg 长度用单字节而解码器按协议读 compact length（改 compactLen）。CDP 教训：seed 工具第二参是数据库文件路径（dir/connections.db）而非目录；vue reactive 代理使跨 vm 对象引用不等，断言用 deepEqual；身份记住后决策弹窗不再渲染确认勾选框，套件须自适应。

## 2026-11-22 · 旧项目名收尾清理（FleetDeck / Xterm Deck 残留）

全仓审计（排除依赖/产物/归档）后分两类处置。**故意保留的兼容面不动**：凭据库 service 常量与 AAD 前缀（vault.go，改名已存凭据解不开）、配置导入标签 fleetdeck-config/xterm-deck-config（configuration.go）、数据目录迁移链 fleetdeck→xterm-deck（app.go）、前端 localStorage 键 xterm-deck.*（8 处）、编年史文档与 v0.1.0 发布记录/prototype。

**真残留已清**：① 用户可见面——configuration.go 导入报错文案改 Ramos、ftp.go 远端上传临时目录前缀 .fleetdeck-upload-→.ramos-upload-（ftp_test 清理前缀同步）、preview.cjs 横幅、third-party-notices.txt 标题、product.md 仓库/命令名、configuration-backup.md 当前导出标签与备份目录、development.md 标题；② 平台打包 metadata——windows exe.manifest assemblyIdentity com.hq0101.ramos、NSIS INFO_PROJECTNAME/PRODUCTNAME、linux desktop 合并为单个 ramos.desktop（nfpm 原引用的那份＋补 StartupWMClass，删除无引用的重复件 desktop）＋nfpm 全路径、darwin/ios Info*.plist bundle id 与名称、ios pbxproj 产品名/Ramos.app/ramos.a（.a 对齐 APP_NAME=ramos 小写）/LaunchScreen 文案；③ 测试 fixture——remote_test/transfer_tree_test/zmodem_real_test 远端目录名与 payload 文案、product-preview.ts fixture 文件名。

验证：Go 8 包全绿；vue-tsc 通过；vm 143/143（串行；一次 workspace.test 文件级 flake 单跑全过后复跑全绿）；生产 exe 重建（manifest 进 syso）并重启交付实例。复审 grep 仅剩兼容面、历史文档与 Temp 脚本搜索键。教训：批量字符串替换注意前缀包含（FleetDeck.a 是 FleetDeck.app 的前缀，先替 .a 会把 .app 带成小写），计数断言要按文件实际出现次数。ios 工程为从未执行的模板 stub，改名仅为一致性。

## 2026-11-22 · rdp-go 依赖升级 v0.2.0 → v0.3.0

用户指令"rdp-go 升级为v0.3.0"。v0.3.0 已发布（rdp-go commit 5d938cf，goproxy.cn 可取；本机 git 代理当时未启动，不影响模块镜像）。变更纯增量、无 API 删除：Session.Shutdown(ctx) 按 MS-RDPBCGR 1.3.1.4.1 发 Shutdown Request 并等 Shutdown Denied/服务器关闭后再 MCS disconnect ultimatum（ctx 限界，失败回落立即 Close）；cliprdr.Client 新增可选 InvalidateRemoteLocksOnPublish（Server 2016 在客户端 publish 后对锁定范围读返回 OK+错字节， opted-in 以 ErrChanged 换取重新列目录，默认 false 保持规范锁留存）；cliprdr 文件通道对 Windows 未锁定请求的 sentinel FAIL（streamID=MaxUint32、flags=2、仅一个未锁定 pending）匹配修复；pdu 增 ShutdownRequest/ShutdownDenied 常量；Transport.Close 主动关闭补发 TLS close_notify（crypto/tls 限界 5s，I/O 错误关闭仍立即丢 socket）。

ramos 侧零代码改动：go get @v0.3.0＋go mod tidy（go.sum 仅 v0.3.0 条目）；go build＋8 包全绿；生产 exe 重建并重启交付实例。ramos 导入面（root/cliphost/cliprdr/gcc/graphics/pdu/tpkt/vchan/x224）不受影响。**未顺手采纳**（gated 候选）：用户主动断开改走 Session.Shutdown、Server 2016 场景开启 InvalidateRemoteLocksOnPublish；.130 真机断开_smoke（新 close_notify 路径）与壁纸循环复测仍待用户 LAN 目验。

## 2026-11-22 · 采纳 rdp-go v0.3.0 两项能力（用户"可以"批准）

① 优雅断开：OpenRDP 的 d.close 改走 shutdownAfterPump(pumpDone, session.Shutdown)——先等读泵退出（ReadEvent(run) 响应 cancel；Shutdown 不得与 ReadEvent 并发），泵等待 500ms 兜底、Shutdown ctx 2s 限界，超时/失败由 lib 回落立即 Close；读泵 defer 改为 cancel→finish→**仅错误路径** session.Close→close(pumpDone)，用户取消不再提前关传输。Desktop.Close 既有顺序（cancel→close→等 done）天然满足先停泵。错误 teardown、clip.abort、握手前失败路径保持 Close。② cliprdr.Client.InvalidateRemoteLocksOnPublish=true 于 rdp.go 构造处开启（不做不可靠 OS 探测；ramos 剪贴板纯文本，锁定文件流不存在时该开关潜伏，属前瞻保护）。

验证：新增 rdp_shutdown_test 3 项（等泵退出后才调 Shutdown 且 ctx≈2s、泵停滞 500ms 兜底、错误透传）＋8 包全绿＋vet；生产 exe 重建并重启交付实例。真机优雅断开效果（Server 端 Shutdown Denied/会话注销行为）待用户 LAN .130/.132 目验；单测只覆盖 ramos 侧等待/限界接线，lib 握手语义由其自身测试保证。

## 2026-11-22 · 版本资源三语化＋localStorage 键迁移（双修批）

**A 版本资源**：起于"PowerShell VersionInfo 读空"。逐层实证**推翻"缺 Translation"初判**：exe 资源含完整 VS_VERSION_INFO/StringFileInfo/VarFileInfo/Translation；Win32 VerQueryValueW 全语言矩阵可读；Explorer shell 属性系统在旧构建上也正常（英文描述）。读空仅 .NET Framework FileVersionInfo（PowerShell 5.1）一层：notepad 对照正常、notepad 复制到 Temp 仍正常（排除路径/策略）；probe2-6 矩阵（中性语言/三语分变体/中性单资源含全表/表键大小写翻转）均不能使其恢复 → 判定为该 API 对 Go 链接产物的读取怪癖，停止黑盒穷举并如实记录（不影响 Explorer 与 Win32 读取路径）。**实际改进**：build/windows/info.json 增 0804/0404 字符串表＋fixed product_version（沿用 wails3 generate syso 链路；winres SetVersionInfo 按语言分 RT_VERSION 变体，Explorer 按 UI 语言取对应变体）→ zh-CN 资源管理器显示"跨平台远程连接工作台"、语言=中文(简体,中国)、产品版本 0.1.0（shell 属性列 34/199/297/298 实证）。曾试验仓库自有 gensyso（中性单资源含全部表＋Translation 数组）后撤销：边际收益小且有 zh-TW 优先显示副作用。
**B localStorage 迁移**：xterm-deck.* → ramos.*。新增 frontend/src/localStore.ts（localGet 读新优先、回落旧键并迁写新键删旧键；localSet 只写新键并清旧；localRemove 双删；null/undefined 双容忍；无 localStorage 环境安全返回）。替换 8 处直接调用：sidebar(App)、recent/lasttabs(workspace)、pane-widths(usePaneLayout)、live-file-split(FileSessionPane)、local-defaults(LocalTerminalDialog)；preferences.legacyPreferences 改为迁移式读取（theme/right-paste 吸收进后端偏好）。5 个 vm harness 补 ../localStore stub；新增 local-store.test.mjs 6 项（迁一次删旧/新键优先/写只写新/双删/getItem-only 安全/legacy 吸收）。
验证：vue-tsc 通过；vm 18 文件逐文件全绿（整 run 仍遇 node vm worker 0xC0000005 flake，逐文件重试隔离证明）；CDP local-store-9235 实证：旧键播种→重载→旧键全清/新键值正确/sidebar hidden 生效→二次重载稳定→UI 写路径不复活旧键；生产 exe 重建＋Explorer 属性实证。兼容面其余（vault 常量/AAD、配置导入标签、数据目录迁移链）保持不动。教训：stub 的 getItem 缺键返回 undefined 而非 null，迁移读取须宽松判空；bash 内嵌 python/反斜杠转义陷阱反复出现，探针一律写文件。

补充语义与教训：theme/right-paste 键**每次加载都迁移**（stores/preferences 无条件 localGet），但吸收进后端偏好仍仅首 revision；local-defaults 为懒迁移（本地终端对话框首读时），CDP 以开/关对话框触发。CDP 套件 11 断言全绿（含 button[aria-controls=connection-library] 开关写路径只写 ramos.*）；复用 webview profile 时套件须先清空 ramos.*＋xterm-deck.* 两族键再播种（新键优先是正确语义）。构建教训：exe 被运行实例锁定时 go build 复制失败（"being used by another process"），而 `wails3 task … | tail` 会掩盖 exit code——须停实例后重建并显式检查 $?；TaskStop 杀壳可能留下孤儿 WebView2 子进程继续占用调试端口（/json/list 仍答旧 bundle），按 Get-NetTCPConnection OwningProcess 定位清理。
