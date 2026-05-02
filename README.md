# go-ccs-sys — Central Control System / 中控系统

A lightweight relay/forwarding hub written in Go (zero external dependencies). Clients send commands via TCP or UDP, the system matches them against configured rules, and forwards to target devices. Hex data is sent as raw bytes; plain-text data is JSON-wrapped. Supports one-key scene triggers with configurable delays and Wake-on-LAN.

轻量级 Go 语言中控转发系统（零外部依赖）。客户端通过 TCP/UDP 发送指令，系统根据配置规则进行匹配，并转发至目标设备。十六进制数据以原始字节发送，纯文本以 JSON 封装发送。支持一键场景触发（可配置延迟）和网络唤醒。

---

## Architecture / 架构

```
Client (TCP/UDP) ──→ ccsd (:7789/:7788) ──→ Target Device (TCP/UDP)
                           │
                    config.json (hot-reload)
                           │
                    ccsctl (start/stop/reload/status)
```

- **ccsd** — daemon: listens on TCP+UDP, matches incoming data against rules/scenes, forwards to targets; interactive console when launched in a real terminal.
- **ccsctl** — CLI tool: start, stop, reload, and status commands via signals (Unix/Mac) or console (Windows).
- **config.json** — JSON configuration file (auto-created on first run).

---

## Quick Start / 快速开始

```bash
# Build / 编译
go build -o ccsd  ./cmd/ccsd
go build -o ccsctl ./cmd/ccsctl

# Start daemon / 启动守护进程
./ccsctl start -c config.json

# Check status / 查看状态
./ccsctl status

# Reload config / 热重载配置
./ccsctl reload

# Stop daemon / 停止守护进程
./ccsctl stop
```

Or double-click `ccsd` directly — it auto-creates a default `config.json` and opens an interactive console.

也可以直接双击 `ccsd` —— 会自动创建默认 `config.json` 并打开交互控制台。

---

## Build / 编译

```bash
go build -o ccsd  ./cmd/ccsd
go build -o ccsctl ./cmd/ccsctl
```

### Cross-compile / 交叉编译

```bash
# macOS Intel
GOOS=darwin GOARCH=amd64 go build -o ccsd_darwin_amd64  ./cmd/ccsd
GOOS=darwin GOARCH=amd64 go build -o ccsctl_darwin_amd64 ./cmd/ccsctl

# macOS Apple Silicon
GOOS=darwin GOARCH=arm64 go build -o ccsd_darwin_arm64  ./cmd/ccsd
GOOS=darwin GOARCH=arm64 go build -o ccsctl_darwin_arm64 ./cmd/ccsctl

# Windows 64-bit
GOOS=windows GOARCH=amd64 go build -o ccsd.exe  ./cmd/ccsd
GOOS=windows GOARCH=amd64 go build -o ccsctl.exe ./cmd/ccsctl

# Linux 64-bit
GOOS=linux GOARCH=amd64 go build -o ccsd_linux  ./cmd/ccsd
GOOS=linux GOARCH=amd64 go build -o ccsctl_linux ./cmd/ccsctl
```

---

## Configuration File / 配置文件 (config.json)

### Top-level fields / 顶层字段

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `listen` | object | no | Local listen ports / 本地监听端口 (defaults: TCP 7789, UDP 7788) |
| `rules` | array | no | Forwarding rules / 转发规则列表 |
| `scenes` | array | no | Scene (multi-step) triggers / 场景（多步骤）触发器列表 |

### `listen` — Local Listen Ports / 本地监听端口

| Field | Type | Required | Default | Description |
|-------|------|----------|---------|-------------|
| `tcp_port` | int (1–65535) | no | 7789 | TCP listen port / TCP 监听端口 |
| `udp_port` | int (1–65535) | no | 7788 | UDP listen port / UDP 监听端口 |

### `rules` — Forwarding Rules / 转发规则

Each rule defines: when incoming data matches `match`, forward `data` to the target `ip:port` via `type` protocol.

每条规则定义：当收到的数据匹配 `match` 时，通过 `type` 协议将 `data` 转发到目标 `ip:port`。

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `match` | string | **yes** | Plain-text match (exact byte comparison, no hex) / 纯文本匹配（精确字节比对，不支持 hex） |
| `type` | string | **yes** | `"tcp"` or `"udp"` / 转发协议 |
| `ip` | string | **yes** | Target device IP / 目标设备 IP 地址 |
| `port` | int (1–65535) | **yes** | Target device port / 目标设备端口 |
| `data` | string | **yes** | Data to forward / 转发数据内容 |

**Hex data (`hex:` prefix):** Raw bytes are sent directly — no JSON wrapping. Use this for projectors, serial devices, and other hardware that expects pure binary commands.

**十六进制数据 (`hex:` 前缀)：** 直接发送原始字节，无 JSON 封装。适用于投影仪、串口设备等需要纯二进制命令的硬件。

**Plain text data:** Wrapped in JSON and sent to the target:

**纯文本数据：** 以 JSON 格式封装后发送到目标设备：

```json
{"data":"power_on", "from":"192.168.1.50:12345", "target":"192.168.1.100:8899"}
```

### `scenes` — Scene Triggers / 场景触发器

A scene executes multiple steps sequentially when the incoming data matches `match`. Each step failure is logged but does not stop remaining steps.

当传入数据匹配 `match` 时，按顺序执行多个步骤。单步失败会记录日志，但不影响后续步骤继续执行。

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `match` | string | **yes** | Plain-text match (exact byte comparison, no hex) / 纯文本匹配（精确字节比对，不支持 hex） |
| `steps` | array | **yes** (≥1) | Ordered step list / 按序执行的步骤列表 |

#### Scene `steps` — Step Types / 步骤类型

##### `wol` — Wake-on-LAN / 网络唤醒

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `type` | string | **yes** | `"wol"` |
| `mac` | string | **yes** | MAC address e.g. `"AA:BB:CC:DD:EE:FF"` / 目标 MAC 地址 |

Sends a 102-byte magic packet to `255.255.255.255:9`.

发送 102 字节魔术包到 `255.255.255.255:9`。

##### `wait` — Delay / 延迟等待

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `type` | string | **yes** | `"wait"` |
| `ms` | int (>0) | **yes** | Delay in milliseconds / 延迟毫秒数 |

##### `tcp` — TCP Send / TCP 发送

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `type` | string | **yes** | `"tcp"` |
| `ip` | string | **yes** | Target IP / 目标 IP |
| `port` | int (1–65535) | **yes** | Target port / 目标端口 |
| `data` | string | **yes** | Data to send / 要发送的数据 |

Raw bytes are sent (no JSON wrapping). TCP connections are pooled and reused.

发送原始字节（无 JSON 封装）。TCP 连接会被池化复用。

##### `udp` — UDP Send / UDP 发送

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `type` | string | **yes** | `"udp"` |
| `ip` | string | **yes** | Target IP / 目标 IP |
| `port` | int (1–65535) | **yes** | Target port / 目标端口 |
| `data` | string | **yes** | Data to send / 要发送的数据 |

Raw bytes are sent (no JSON wrapping, stateless).

发送原始字节（无 JSON 封装，无状态）。

---

### Data String Format / 数据字符串格式

The `match` field is **plain text only** — incoming bytes are compared directly against the UTF-8 bytes of the match string.

`match` 字段**仅支持纯文本**——传入字节直接与 match 字符串的 UTF-8 字节进行比对。

The `data` field supports two formats / `data` 字段支持两种格式：

| Format | Example | Description |
|--------|---------|-------------|
| Plain text / 纯文本 | `"power_on"` | Treated as raw bytes (UTF-8) / 直接作为原始字节处理 |
| Hex with prefix / 十六进制前缀 | `"hex:FF0501"` | Hex string, spaces optional / 十六进制字符串，空格可选 |
| Hex with spaces / 带空格的十六进制 | `"hex:AA BB CC DD"` | Same as above, spaces ignored / 同上，空格会被忽略 |

Matching is **exact byte comparison** (`bytes.Equal`) against the UTF-8 bytes of the `match` string. Only plain text is supported for matching.

匹配方式为**精确字节比对**（`bytes.Equal`），与 `match` 字符串的 UTF-8 字节比对。match 仅支持纯文本。

---

## Example Configuration / 配置示例

```json
{
  "listen": {
    "tcp_port": 7789,
    "udp_port": 7788
  },
  "rules": [
    {
      "match": "hex:FF0501",
      "type": "tcp",
      "ip": "192.168.1.100",
      "port": 8899,
      "data": "hex:AA0201"
    },
    {
      "match": "power_on",
      "type": "udp",
      "ip": "192.168.1.101",
      "port": 6000,
      "data": "hello"
    }
  ],
  "scenes": [
    {
      "match": "hex:57414B455550",
      "steps": [
        {"type": "wol", "mac": "AA:BB:CC:DD:EE:FF"},
        {"type": "wol", "mac": "11:22:33:44:55:66"},
        {"type": "wait", "ms": 10000},
        {"type": "tcp", "ip": "192.168.1.100", "port": 8899, "data": "hex:AABBCCDD"},
        {"type": "udp", "ip": "192.168.1.101", "port": 7788, "data": "ready"}
      ]
    }
  ]
}
```

This config:
- Listens on TCP 7789 and UDP 7788 / 监听 TCP 7789 和 UDP 7788
- Rule 1: on `proj_on`, sends raw bytes `AA 02 01` via TCP to `192.168.1.100:8899` (hex data → no JSON wrapping)
- Rule 2: on `power_on`, forwards `{"data":"hello",...}` via UDP to `192.168.1.101:6000` (text data → JSON wrapping)
- Scene 1: on `WAKEUP` — wakes two PCs, waits 10s, sends TCP command, then UDP notification

---

## ccsctl Commands / ccsctl 命令

| Command | Unix/Mac | Windows |
|---------|----------|---------|
| `start -c config.json` | Fork ccsd in background (Setsid) / 后台启动 | Fork ccsd in background / 后台启动 |
| `status` | Signal 0 probe / 信号 0 探活 | PID file check / 检查 PID 文件 |
| `reload` | SIGHUP → hot reload / 热重载 | Unsupported — use console / 请使用控制台 |
| `stop` | SIGTERM → graceful shutdown / 优雅关闭 | Unsupported — use console / 请使用控制台 |

### ccsctl Flags / 参数

| Flag | Default | Description |
|------|---------|-------------|
| `-c` | `<exe_dir>/config.json` | Config file path / 配置文件路径 |
| `-p` | `<exe_dir>/ccsd.pid` | PID file path / PID 文件路径 |

---

## Interactive Console / 交互控制台

When ccsd is launched in a real terminal (double-click or `./ccsd`), it opens an interactive console:

当 ccsd 在真实终端中启动时（双击或 `./ccsd`），会打开交互控制台：

```
  +------------------------------------+
  |      CCS  Central Control          |
  +------------------------------------+
  |  TCP:7789    UDP:7788              |
  |  Rules:2     Scenes:1              |
  |  PID: 12345                        |
  +------------------------------------+

  Commands:
    status, s     Show status
    reload, r     Reload config
    stop, q       Stop daemon
    clear         Clear screen
    help, ?       Show this help

ccs>
```

| Command | Alias | Action |
|---------|-------|--------|
| `status` | `s` | Show rules/scenes count, ports, PID / 显示规则/场景数量、端口、进程号 |
| `reload` | `r` | Hot-reload config.json / 热重载配置文件 |
| `stop`, `quit`, `exit` | `q` | Graceful shutdown / 优雅退出 |
| `clear` | `cls` | Clear screen / 清屏 |
| `help` | `h`, `?` | Show help / 显示帮助 |

---

## Logs / 日志

Log file: `<exe_dir>/ccsd.log`

| Level | Destination | Content |
|-------|-------------|---------|
| INFO | stdout + log file | Startup, shutdown, reload, matches, scenes, errors / 启动、关闭、重载、匹配、场景、错误 |
| DEBUG | log file only | Connection details, config load / 连接详情、配置加载 |

---

## How It Works / 工作原理

### 1. Receive / 接收
ccsd listens on configured TCP and UDP ports. Incoming data is read into a buffered channel (capacity 256).

ccsd 在配置的 TCP 和 UDP 端口上监听，收到的数据读入缓冲通道（容量 256）。

### 2. Match / 匹配
Each incoming message is compared against all rules and scenes. Matching is plain-text only — incoming bytes are compared directly against the UTF-8 bytes of the `match` string (`bytes.Equal`). Both rules and scenes match independently — a single message can trigger multiple rules AND multiple scenes.

每条收到的消息会与所有规则和场景进行比对。匹配仅支持纯文本——传入字节直接与 `match` 字符串的 UTF-8 字节比对。规则和场景独立匹配 —— 一条消息可以同时触发多条规则和多个场景。

### 3. Forward (Rule) / 转发（规则）
If the rule's `data` has a `hex:` prefix, the decoded raw bytes are sent directly (no JSON). This is for hardware like projectors that expect pure binary commands. If the `data` is plain text, it is JSON-wrapped (`{"data":"...","from":"...","target":"..."}`) and sent to the target via TCP or UDP. TCP connections are pooled (`sync.Map`) and tested with zero-byte writes before reuse.

如果规则的 `data` 带 `hex:` 前缀，解码后的原始字节直接发送（无 JSON），适用于投影仪等需要纯二进制命令的硬件。如果 `data` 是纯文本，则以 JSON 封装通过 TCP/UDP 发送。TCP 连接通过 `sync.Map` 池化，复用前以零字节写检测连接健康状态。

### 4. Scene Execution / 场景执行
Scene steps run sequentially in a goroutine. Each step type executes:
- **wol**: builds 102-byte magic packet, sends via UDP broadcast
- **wait**: `time.Sleep`
- **tcp/udp**: sends raw bytes (no wrapping)

Failed steps are logged; remaining steps still execute.

场景步骤在 goroutine 中顺序执行：
- **wol**：构建 102 字节魔术包，UDP 广播发送
- **wait**：`time.Sleep` 延迟
- **tcp/udp**：发送原始字节（无封装）

步骤失败会记录日志，后续步骤仍会继续执行。

### 5. Hot Reload / 热重载
Config is stored in `atomic.Value`. On SIGHUP (or `reload` console command), the config file is re-parsed and atomically swapped. No connections are dropped.

配置存储在 `atomic.Value` 中。收到 SIGHUP（或控制台 `reload` 命令）时，重新解析配置文件并原子替换。不会断开已有连接。

### 6. Shutdown / 关闭
SIGINT/SIGTERM triggers graceful shutdown: stop accepting new connections, drain the receive channel, close all pooled TCP connections, wait for goroutines.

SIGINT/SIGTERM 触发优雅关闭：停止接受新连接、排空接收通道、关闭所有池化 TCP 连接、等待 goroutine 退出。

---

## Platform Notes / 平台说明

### macOS / Linux
- ccsctl uses signals: SIGTERM (stop), SIGHUP (reload), signal 0 (status probe)
- ccsd started via ccsctl uses `Setsid` to detach from the terminal
- TTY detection via `TIOCGETA` (macOS) / `TCGETS` (Linux) ioctl

### Windows
- ccsctl `stop`/`reload` are unsupported — use the interactive console instead
- Double-click `ccsd.exe` to launch with interactive console
- TTY detection via `ModeCharDevice`
- On fatal errors, pauses for Enter before exit (so the user can read the message)

---

## Project Structure / 项目结构

```
go-ccs-sys/
├── cmd/
│   ├── ccsd/
│   │   ├── main.go              # Daemon core / 守护进程核心
│   │   ├── term_darwin.go       # macOS TTY detection
│   │   ├── term_linux.go        # Linux TTY detection
│   │   └── term_windows.go      # Windows TTY detection
│   └── ccsctl/
│       ├── main.go              # CLI management tool / 命令行管理工具
│       ├── start_unix.go        # Unix Setsid helper
│       └── start_windows.go     # Windows no-op helper
├── internal/
│   ├── config.go                # Config types, load, validate, atomic holder
│   ├── forwarder.go             # TCP/UDP send, connection pool, scene runner
│   ├── matcher.go               # Byte-level exact matching
│   └── wol.go                   # Wake-on-LAN magic packet
├── config.example.json          # Example configuration / 示例配置
├── go.mod                       # Go module definition
└── README.md
```

---

## Requirements / 环境要求

- Go 1.21+
- No external dependencies / 无外部依赖（standard library only）
