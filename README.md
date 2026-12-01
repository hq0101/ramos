# Ramos

English | [中文](README.zh-CN.md)

A unified connection workbench for Windows, macOS, and Linux. The first release covers **local terminal, RDP, VNC, SSH, Telnet, and SFTP**.

## Features

- **Local terminal** — ConPTY on Windows, PTY on macOS/Linux; concurrent sessions with clean teardown
- **SSH** — password and key authentication, host fingerprint verification, jump hosts, port forwarding
- **SFTP** — dual-pane file manager with transfer progress and cancellation
- **RDP** — certificate fingerprint pinning with explicit identity-change decisions (block / once / replace); clipboard sharing
- **VNC, Telnet, serial, FTP/FTPS** — the same workbench and connection library for every protocol
- **Zmodem** — `rz` / `sz` transfers inside SSH terminals, including batches and non-ASCII filenames
- **Connection library** — groups, favorites, and search across saved connections
- **Credential safety** — encrypted vault backed by the OS keyring; no plaintext secrets on disk
- **Configuration mobility** — backup, import, and export without credentials; automatic backup before import
- **Diagnostics journal** — a local, sanitized event trail for troubleshooting