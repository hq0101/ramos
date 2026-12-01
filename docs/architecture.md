# Ramos · 技术架构提案

2026-10-18；总体架构设计，桌面工程、配置库和五协议基础适配器已实现，原生端到端和性能验收仍待完成。当前锁定 Wails v2.16.0、Vue 3.5.44、Naive UI 2.45.3、modernc.org/sqlite v1.60.1；完整依赖见项目清单。选型按跨平台、性能、维护成本、开发效率综合考量：以正确性和跨平台可用性为门槛，在满足实际性能目标的前提下控制长期维护与开发成本。

## 1. 技术选型

| 部分 | 建议 | 原因与边界 |
| --- | --- | --- |
| 后端 | Go | 协议、连接生命周期、文件操作和凭据管理统一放在 Go |
| 桌面容器 | Wails v2 稳定线，作为设计主方案 | 与 Go 直接集成、复用 Web UI 生态；三平台依赖和高频数据通道须实际验证 |
| 前端 | Vue 3 + TypeScript + Vite + Naive UI | 负责工作台控件；终端字节和桌面帧不经过响应式状态 |
| 界面状态 | Pinia | 仅管理连接、标签、设置和节流后的状态；不存终端实例或图像缓冲 |
| 终端 | xterm.js + fit/search 扩展 | 仅负责终端渲染和输入；不承担 SSH/Telnet 协议 |
| 本地 Shell | Windows 原生 ConPTY / Unix creack/pty | 独立进程会话；Windows Job Object 管理子进程，Unix 管理 PTY 与进程组 |
| 远程桌面 | Canvas 2D，预留 WebGL | 首先验证输入与帧交付，性能数据驱动升级 |
| SSH / SFTP | golang.org/x/crypto/ssh + github.com/pkg/sftp | Go SSH 传输与 SFTP 客户端组合 |
| RDP | github.com/hq0101/rdp-go（原 openrdp） | 已有画面与输入原语，通过独立适配层复用；库发布前暂用本地替换 |
| VNC | Go 内置 RFB 基础适配器 | 已实现 VNC 密码认证、Raw/CopyRect/Hextile；更高效编码与 TLS 认证待扩展 |
| Telnet | Go net.Conn + 独立协商器 | 明确 IAC、选项状态和子协商，不按裸 TCP 文本处理 |
| 配置 | SQLite / modernc.org/sqlite | 已实现配置事务、初始迁移与查询；秘密单独存放，驱动不要求 C 编译器 |
| 秘密 | Go 内存 / 系统凭据库 + 密文 | 默认会话内；主动勾选后用 Windows Credential Manager、macOS Keychain、Linux Secret Service 保护密钥；不可用时报错，由用户改选会话内 |

Wails 官方目前将 v2 列为稳定版本、v3 列为 Beta。v3 的多窗口能力有价值，但并非首版必要条件。若后续确认独立窗口是核心需求，应重新比较 v3；所有容器 API 集中在 `platform/desktop`，避免业务代码耦合。

### 综合选型与性能验收

主方案为 Go + Wails v2 + Vue 3 + Naive UI。Wails 使用系统 WebView 展示 HTML/CSS/JavaScript 界面，Go 提供协议与应用服务。采用这一路线的理由是直接复用 Go 协议库、xterm.js 与现成界面控件，减少需要自行维护的终端及控件代码；这是针对本项目的工程判断，不是性能跑分结论。

优先完成主方案最小样机：openrdp 解码结果通过二进制通道交给 Canvas/WebGL。使用可重复画面轨迹，分开记录传输、解码、呈现耗时；端到端测试再包含真实网络和输入回显。Canvas/WebGL 的实际优劣以测量决定。性能验证在开发早期开展，不等到功能全部完成后再检查。

覆盖 1080p 与 4K、静止桌面与高更新桌面、单个及多个可见视图，以及多个后台会话。测量输入到显示的延迟分布、帧时间、CPU、全部相关进程的总内存（含 WebView）、分配/复制量、GPU 开销和长时间稳定性；终端另测持续输出、滚动与输入响应。定义并记录参考硬件、网络条件、目标负载与可接受指标，在同一机器内比较优化结果，不能跨不同硬件直接排名。

编码和数据通道必须先合理实现：不把整帧 Base64/JSON 事件或持续 PNG 编解码作为最终高性能方案；采用有界缓冲、按序解码、按需呈现、背压和后台视图降频。文件内容留在 Go 中，前端仅接收目录与进度。完整验证终端、中文输入、DPI、剪贴板、快捷键及各系统的 WebView 行为；Windows、macOS、Linux 分别构建与运行验收。

替代路线：只有实测发现主方案无法以合理成本满足已定义目标，并定位到 WebView 或桥接的结构性限制时，才开展 Go + Gio 等专项对比。Gio 提供平台窗口、输入和 GPU 绘制，可能缩短部分数据路径，但需要重新评估终端与控件开发成本；原生绘制不自动代表零复制、硬件视频解码或整体更快。首版不同时维护两套 GUI，也不预先建设 WebView 与原生绘制混合窗口。

决策状态：以 Wails/Vue/Naive UI 作为综合权衡后的设计基线；性能与平台验证是开发里程碑。尚未跑基准，不宣称“性能最佳”，不提前承诺帧率或内存数字。

Go 工具链：2026-10-18 已在当前项目目录确认 `go version go1.27.2 windows/amd64`；项目与 RDP 库当前均声明 `go 1.27.2`。这项检查仅确认工具链，不代表 Wails、协议依赖或跨平台构建已通过。

## 2. 模块边界

```mermaid
flowchart TB
  UI[Vue 连接库 / 标签 / 文件视图] --> API[应用服务：配置 / 会话 / 传输]
  UI --> View[xterm.js / 桌面画布]
  API --> Manager[Session Manager]
  API --> Store[SQLite + Credential Store]
  Manager --> SSH[SSH adapter]
  Manager --> Local[本地终端 → ConPTY / PTY]
  Manager --> RDP[RDP adapter → openrdp]
  Manager --> VNC[VNC adapter]
  Manager --> Telnet[Telnet adapter]
  Manager --> Files[SFTP adapter]
  Files --> SSH
  Manager <--> Stream[有界流通道]
  Stream <--> View
```

共享层只定义生命周期、事件和能力。终端、桌面、文件管理使用不同接口，不要求所有协议实现无意义的方法。

### 已落地的本地终端通道

`internal/terminal` 提供本地进程会话管理，运行实例 ID 与连接配置 ID 分开。Wails 绑定负责 Open / Read / Write / Resize / Close；目前通过有界拉取实现终端字节传输，不增加监听端口。每次最多 32 KiB，8 个输出块队列，前端等待 xterm.write 回调后再读下一块；空闲读取最长等待 150 ms。有数据时立即返回，150 ms 不是输入回显的固定延迟。二进制数据使用 Base64 跨越绑定边界，保留 UTF-8 分片；这是本地终端的正确性基线，尚无吞吐或交互延迟基准，也不适用于远程桌面整帧传输。

前端为每个本地会话保留独立组件，切换标签通过显隐实现，不重建进程或丢失屏幕；输出不经过 Pinia。输入串行发送，有界等待队列防止大粘贴堆积；退出后停止接收输入。Windows 使用挂起创建、加入 Job Object、恢复运行的顺序，避免子进程逃离初始作业管理。Unix 使用登录 Shell、PTY 与进程组，显式脱离终端的守护进程不承诺跟随关闭。macOS/Linux 尚待实机验证。

拟定接口：

```go
// 设计草图；具体返回值和错误类型在实现时固定。
type Session interface {
    ID() string
    Capabilities() Capabilities
    Close(ctx context.Context) error
}
type TerminalSession interface {
    Session
    WriteInput(ctx context.Context, data []byte) error
    ResizePTY(ctx context.Context, columns, rows uint32) error
}
type DesktopSession interface {
    Session
    SendInput(ctx context.Context, event DesktopInput) error
}
type FileSession interface {
    Session
    List(ctx context.Context, path string) ([]FileEntry, error)
}
```

输出由 session manager 注册的单一读取器推进，按类型交给终端字节流、桌面帧流或生命周期事件。`Capabilities` 同时表达本地支持、服务端协商结果与用户设置，不能因为库存在某个函数就把 UI 按钮显示成可用。

## 3. 数据模型

- `ConnectionProfile`：ID、名称、分组、协议、主机、端口、用户名、凭据引用、按协议区分的 options、版本号。协议 options 是带类型的联合结构，不是无限扩张的通用 map。
- 凭据与 `ConnectionProfile` 分离：SQLite 的独立表保存随机密钥引用、目标绑定及 AES-256-GCM 密文；系统凭据库只存 32 字节随机密钥，避免平台条目长度限制。密码、私钥及口令明文不进入 SQLite、日志、导出文件或 Pinia 状态。
- `TrustRecord`：服务端地址/端口/协议、指纹、算法、确认时间；与登录凭据分开。
- `SessionInstance`：独立 ID、profile ID、连接配置快照、状态、连接代次 generation、能力和错误；同一 profile 可有多实例。
- `TransferTask`：任务 ID、连接租约、源/目标、冲突策略、字节数、状态、取消令牌；凭据不嵌入任务。
- `WorkspaceLayout`：标签顺序、选中标签、面板宽度、主题；重新启动时恢复布局，不自动重放远端操作。

配置变化作用于下一次连接；当前会话保留不可变快照。前端只接收所需字段，错误日志按结构化代码和脱敏字段记录。

## 4. 生命周期与数据传输

状态：`idle → connecting → awaiting-trust/authenticating → active → closing → closed`；失败进入 `failed`，重新连接产生新 generation。不是每种协议都经过全部中间状态。

会话由 Go 管理，标签卸载不决定连接生死。取消需关闭底层连接并等待读取器退出。每个消息携带 session ID、generation、递增序号；旧连接的数据/输入不得影响新连接。共享 SSH transport 采用引用租约：终端和 SFTP 各自拥有 channel，最后一个租约释放时才关闭 transport。

低频配置和控制调用走 Wails 绑定，高频终端字节和图像走独立流抽象。第一轮验证包括：Wails 资源处理器提供二进制帧、以及受保护的本机 WebSocket。**尚未决定最终流实现**；验证原生 WebView 的来源、CSP、吞吐和复制成本后定案，不把未经验证的浏览器行为写成既定能力。

若使用本机 WebSocket：只绑定 loopback 随机端口；显式校验 Host 与 WebView Origin；由原生桥提供短时一次性令牌并在第一条消息认证，认证前不发送数据；不能把令牌放进 URL 或日志。限制消息大小、认证期限和连接数；不能用全局 CORS 放开访问。会话授权与 socket 身份绑定。三个系统都需验证，失败则更换流实现。

- **终端**：保持字节顺序；依据 xterm.js 写入完成反馈背压，不能丢终端输出；设置有界缓冲和关闭策略。
- **桌面**：按顺序解码全部协议更新；仅可合并已经解码、可独立呈现的快照，不能丢原始增量更新。前后端约定尺寸、步幅、像素格式、premultiplied alpha、generation、frame ID；脏矩形需要基线或完整帧重同步。
- **输入**：鼠标移动可以合并，按下/释放和文本事件不能随意丢弃。视图失焦时释放状态，重连清空未确认输入，不自动重放。
- **传输**：文件字节留在 Go 文件/网络管道中，前端只接收列表和节流进度；不能把整个文件加载到 WebView 内存。

## 5. rdp-go 接入证据与限制

正式模块为 `github.com/hq0101/rdp-go`，根包名为 `rdp`；历史记录中的 openrdp 指同一项目。当前本机目录仍为 `../openrdp`，在库源码提交到远端之前通过相对路径替换接入；发布后的固定依赖版本仍待补齐。

本地只读检查：`../openrdp/README.md`、`go.mod`、`session.go`、`input.go`、`graphics/framebuffer.go`、`cmd/rdpview/viewer.go` 与 `cmd/rdpview/web/app.js`。

可复用的公开边界：

- `rdp.DialSession`、`Session.ReadEvent`、`Session.Close`。
- `graphics.NewFramebuffer`、`Apply`、`Snapshot`；Framebuffer 明确不支持并发访问，需由单一所有者串行修改。
- `SendKey`、`SendText`、`MovePointer`、`SendMouseButton`、`Scroll`，以及相应输入验证。
- `cmd/rdpview` 已展示事件分派、PNG 帧获取、输入批处理和 generation 防串线，作为参考而非直接依赖其内部实现。

接入步骤：连接和认证 → 读取并区分事件 → 图形/指针/通道分别处理 → 产生可显示帧 → 画布坐标映射 → 输入 → 取消与关闭。不能把所有事件 Payload 都传给 `Framebuffer.Apply`，SurfaceCommands、Dynamic、Pointer 等需要各自的处理分支和协商能力约束。

原型期间可用有界 PNG 快照确认端到端正确性，但现有网页查看器的整帧轮询不直接等同最终性能方案。RDPGFX、帧 ACK、重激活和缓存处理参照库现有 viewer，逐项集成测试。

库 README 报告了六目标交叉构建，但说明 macOS/Linux 原生运行待补；本次未重跑其测试。其 RemoteApp 尚未完整接入根库和展示层，不能列为客户端已支持能力。系统剪贴板、音频和部分文件操作同样不能从“协议库存在”推断“产品已完成”。

本地开发优先使用未提交的 `go.work` 关联两个模块；若必须用 replace，保持相对路径并区分开发与发行配置。正式发布固定可复现的 openrdp 修订和模块来源，不能依赖作者机器绝对路径。检查依赖许可证与发行文件。

## 6. VNC 与 Telnet 专项

VNC 候选包括 `amitbet/vnc2video`、`mitchellh/go-vnc`，只列作调查对象；没有宣称已验证或已经选定。先用相同服务端夹具验证 RFB 3.8、VNC auth、Raw/CopyRect、像素格式转换、上下文取消、输入和非法帧尺寸，再比较编码支持及维护成本。缺失能力在独立 adapter 内实现或更换库。基础 VNC auth 不提供完整传输加密，UI 展示实际保护状态；后续可提供 SSH 隧道。

Telnet 的协商器将数据字节与 IAC 命令分离，采用 RFC 1143 思路避免反复协商；支持 IAC IAC 转义、子协商分段、NAWS 尺寸和 TTYPE。超长子协商有限额；字符集解码和 NVT CR/LF 语义由适配层处理，不能让终端渲染组件猜协议。

## 7. 建议生产目录

```text
main.go / app.go         当前 Wails 程序入口与低频绑定服务
internal/connection/    配置类型与校验
internal/session/       生命周期、能力、流管理
internal/protocol/      ssh/ sftp/ rdp/ vnc/ telnet/
internal/transfer/      队列、冲突、取消
internal/storage/       配置、迁移、信任记录
internal/credential/    系统凭据接口
internal/platform/      窗口、剪贴板、对话框和平台适配
frontend/src/           app/ features/ components/ adapters/
tests/integration/      受控服务端与交互测试
docs/                   产品、架构、验证记录
```

首版协议均编译进应用，先保持清楚边界，不先建设动态插件系统。

## 8. 资料与核查

以下为 2026-10-18 查阅的官方/项目来源；技术选择是本项目提案。

- [Wails v2 安装与平台依赖](https://wails.io/docs/gettingstarted/installation/)
- [Wails v3 Beta 公告及 v2 稳定状态](https://v3.wails.io/blog/wails-v3-beta/)
- [Wails 工作方式](https://wails.io/docs/howdoesitwork/)、[Gio 平台与 GPU 绘制](https://gioui.org/)
- [xterm.js 安全边界](https://xtermjs.org/docs/guides/security/)、[流量控制](https://xtermjs.org/docs/guides/flowcontrol/)
- [Go SSH API](https://pkg.go.dev/golang.org/x/crypto/ssh)、[SFTP API](https://pkg.go.dev/github.com/pkg/sftp)
- [vnc2video](https://github.com/amitbet/vnc2video)、[go-vnc](https://github.com/mitchellh/go-vnc)

本地目标平台建议：先验证 Windows 10/11 amd64、macOS Apple Silicon、Ubuntu 24.04 amd64，再扩展其他架构。平台最低版本在运行验证后写入发行支持矩阵。


## 当前落地边界（2026-10-18）

`internal/remote` 统一拥有待连接请求、SFTP 会话与 RDP/VNC 桌面；SSH/Telnet 复用 `internal/terminal.Manager.Attach`。当前 SSH 与 SFTP 是独立连接，尚未实现前述共享租约设计。`internal/credential` 提供会话内与系统保护的持久凭据；前端只查询方法/保存范围，不读取秘密。Go 按配置 ID、主机、端口、账号、域、协议族验证目标后解析凭据；SSH/SFTP 可共享绑定。`server-identities.json` 只持久化公开指纹，并阻止自动覆盖变化身份，凭据复用不会绕过身份验证。

配置库从 v1 迁移到 v2，保留原连接表，增加凭据密文表。更新使用新的随机密钥，写系统库成功后在单个 SQLite 事务中提交配置与密文；失败回滚并清理新密钥，提交后清理旧密钥。突然断电可遗留无引用的密钥，后续垃圾回收未实现；无数据库密文时孤立密钥不能用于恢复凭据。旧版本不支持 v2 配置库；回退需使用升级前备份。Go/WebView 的不可变字符串不能保证物理内存立即擦除，应用按生命周期释放引用并清理可变缓冲区，不宣称内存取证防护。

图像基线选择 Wails 资源处理器，不开额外监听端口。原生桥返回每会话随机令牌；`Authorization` 请求头授权二进制画面，拒绝无令牌读取，响应不缓存。28 字节头描述尺寸、区域位置和序号，之后为 PNG；旧序号重同步完整快照。解码器顺序消费协议更新，呈现侧合并已解码的变化区域，最多每 50 ms 拉取一次，隐藏标签暂停拉取。PNG 编解码与 RDP 快照复制仍需基准和优化，不能称为最终高性能通道；原生三平台 WebView 传输也须实测。

当前 VNC 限制 4096×4096 单边和 8M 总像素，支持 RFB 3.3/3.7/3.8、VNC 密码认证、Hextile/CopyRect/Raw 与桌面尺寸通知；不支持无认证连接、VeNCrypt、ZRLE/Tight 编码或剪贴板自动同步。RDP 请求 1280×720，启用位图/Surface/NSCodec 与 bulk compression；动态分辨率、音频、剪贴板与现代图形管线待后续批次。当前均保留主机鼠标形状，远程光标形状尚未接入。

Telnet 协商依据 [RFC 854](https://www.rfc-editor.org/rfc/rfc854)、[RFC 1073](https://www.rfc-editor.org/rfc/rfc1073)、[RFC 1091](https://www.rfc-editor.org/rfc/rfc1091)；VNC 基础消息与编码依据 [RFC 6143](https://www.rfc-editor.org/rfc/rfc6143)。实现范围与完整协议兼容性分开记录。

SSH 的 ZMODEM 位于 `internal/zmodem`，包裹 SSH Process，再交由现有终端管理器。单一读取方检测带有效 CRC 的 HEX 初始化帧；普通终端输出原样转发。传输期间由 Go 接管协议，界面只读取状态并调用原生文件选择。每路输入/输出队列各限制 8×32 KiB，子包上限 8 KiB，发送采用分段确认；没有整文件内存缓冲或新增外部进程依赖。

实现依据 [Forsberg 的 ZMODEM 协议说明](https://pauillac.inria.fr/~doligez/zmodem/zmodem.txt)。本轮范围为 lrzsz 的普通二进制文件，支持 HEX / binary16 / binary32、控制字符转义、CRC、批次及会话内偏移恢复。下载使用 `os.Root` 约束保存目录并排他创建；拒绝路径、设备名、远程命令与扩展传输选项。选择超时、无进展协议、尺寸和数量均有限制；连接断开清理当前下载，完成文件保留。界面未提供跨会话断点续传或覆盖选项。上传取消不通过额外 SSH 命令删除远端文件，避免推测远端工作目录或删除非本次产物。
