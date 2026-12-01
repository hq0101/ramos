# 测试说明

先满足 [README 的 RDP 源码前提](../README.md#桌面开发)：库发布前需要同级 `openrdp` 目录，且其模块声明应为 `github.com/hq0101/rdp-go`。

默认测试不访问真实服务器：

```sh
go test -race ./...
npm --prefix frontend test
npm --prefix frontend run build
```

运行 Go 根包前应先构建前端（`main.go` 嵌入 `frontend/dist`）。原生终端、系统凭据库和真实主机测试有各自的显式启用开关。不要在公共 CI 中填入个人服务器凭据。

## 可选的真实主机回归

仅在自己拥有或获准测试的机器上启用。以下变量由当前进程环境提供，不写入源码或提交文件。

| 协议 | 必填目标配置 | 可选端口（默认值） |
| --- | --- | --- |
| SSH / SFTP | `FLEET_DECK_SSH_HOST`、`FLEET_DECK_SSH_USER` | `FLEET_DECK_SSH_PORT`（22） |
| RDP | `FLEET_DECK_RDP_HOST`、`FLEET_DECK_RDP_USER` | `FLEET_DECK_RDP_PORT`（3389） |
| VNC | `FLEET_DECK_VNC_HOST` | `FLEET_DECK_VNC_PORT`（5900；显示号 :1 通常需显式设 5901） |
| Telnet | `FLEET_DECK_TELNET_HOST`；登录测试还需 `FLEET_DECK_TELNET_USER` | `FLEET_DECK_TELNET_PORT`（23） |

SSH / SFTP / RDP / Telnet 测试读取 `FLEET_DECK_TEST_PASSWORD`，VNC 读取独立的 `FLEET_DECK_VNC_PASSWORD`。ZMODEM 回归还需 `FLEET_DECK_SSH_FINGERPRINT` 为预先核对的 SSH 主机指纹，并且远端安装 lrzsz。

| 开关（设置为 `1`） | 范围 |
| --- | --- |
| `FLEET_DECK_REMOTE_TEST` | SSH / SFTP 往返、文件夹传输 |
| `FLEET_DECK_DESKTOP_TEST` | RDP / VNC 首帧与受控鼠标移动 |
| `FLEET_DECK_TELNET_TEST` | Telnet 协商及欢迎输出 |
| `FLEET_DECK_TELNET_LOGIN_TEST` | Telnet 登录、命令回显和终端尺寸 |
| `FLEET_DECK_ZMODEM_TEST` | SSH rz / sz 可用性和往返 |
| `FLEET_DECK_MIXED_TEST` | 五种远程协议并发与关闭隔离 |

例如，在临时进程环境中填好 SSH 目标和密码后，设置 `FLEET_DECK_REMOTE_TEST=1`，执行 `go test -race ./internal/remote -run 'TestRealSSHAndSFTP|TestRealRecursiveTransfer' -v`。文件测试会在授权主机上创建并清理独立测试文件；不要把性能计时理解为生产性能基线。测试日志可能含测试主机指纹和路径，不应未经检查公开。
