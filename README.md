# go-ccs-sys — Central Control System / 中控系统

A lightweight relay/forwarding hub written in Go (zero external dependencies). Clients send commands via UDP, the system matches them against configured rules, and forwards raw bytes to target devices via TCP or UDP. Supports one-key scene triggers with configurable delays and Wake-on-LAN.

轻量级 Go 语言中控转发系统（零外部依赖）。客户端通过 UDP 发送指令，系统根据配置规则进行匹配，并将原始字节通过 TCP/UDP 转发至目标设备。支持一键场景触发（可配置延迟）和网络唤醒。

---

## Architecture / 架构

```
Client (UDP) ──→ ccsd (:7788) ──→ Target Device (TCP/UDP)
                       │
                config.dat (encrypted, AES-256-GCM)
                       │
                config.json (one-time bootstrap, auto-deleted after load)
```

- **ccsd** — daemon: listens on UDP, matches incoming data against rules/scenes, forwards to targets (TCP/UDP); interactive console when launched in a real terminal.
- **config.json** — plaintext bootstrap file. Placed manually, consumed on next start/reload (encrypted to `config.dat`, then deleted).
- **config.dat** — AES-256-GCM encrypted config storage. No plaintext rules on disk at runtime.

---

- **ccsd** — 守护进程：监听 UDP，匹配规则/场景，转发至目标设备；在真实终端中启动时提供交互控制台。
- **config.json** — 明文引导文件。手动放置，下次启动/重载时被消费（加密写入 `config.dat` 后删除）。
- **config.dat** — AES-256-GCM 加密存储。运行时磁盘上不保留明文规则。

---

## Quick Start / 快速开始

```bash
# Build / 编译
go build -o build/ccsd ./cmd/ccsd

# 1. Create a config.json next to the binary / 在可执行文件旁创建 config.json
# 2. Run / 运行
./build/ccsd
```

On first run with a `config.json`, it is consumed immediately: encrypted to `config.dat` and deleted. If neither file exists, a default config (empty rules, UDP :7788) is created and stored encrypted as `config.dat`.

首次运行如果有 `config.json`，会被立即消费：加密写入 `config.dat` 然后删除。如果两个文件都不存在，会创建默认配置（空规则，UDP :7788）并加密存储为 `config.dat`。

### CLI Flags / 命令行参数

| Flag | Default | Description |
|------|---------|-------------|
| `-c` | `<exe_dir>/config.json` | Config file path / 配置文件路径 |
| `-l` | `<exe_dir>/log/` | Log directory / 日志目录 |
| `-p` | `<exe_dir>/ccsd.pid` | PID file path / PID 文件路径 |

---

## Build / 编译

```bash
# Local build / 本地编译
go build -o build/ccsd ./cmd/ccsd

# Cross-compile / 交叉编译
GOOS=darwin  GOARCH=arm64  go build -o build/ccsd_darwin_arm64   ./cmd/ccsd
GOOS=windows GOARCH=amd64  go build -o build/ccsd_windows_amd64.exe ./cmd/ccsd
GOOS=linux   GOARCH=amd64  go build -o build/ccsd_linux_amd64    ./cmd/ccsd
```

---

## Configuration File / 配置文件 (config.json)

Place `config.json` next to the binary. It is read on startup and on reload (`SIGHUP` or console `reload` command), then encrypted to `config.dat` and deleted. To update config, place a new `config.json` and reload.

将 `config.json` 放在可执行文件旁。启动或重载时（`SIGHUP` 或控制台 `reload` 命令）读取，加密存入 `config.dat` 后删除。要更新配置，放置新的 `config.json` 然后重载即可。

> **Note:** `_comment` fields in JSON are ignored by the parser — use them for human-readable annotations.
> **注意：** JSON 中的 `_comment` 字段会被解析器忽略——可用于给人看的注释。

### Top-level fields / 顶层字段

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `listen` | object | no | Local listen port / 本地监听端口 (default: UDP 7788) |
| `rules` | array | no | Forwarding rules / 转发规则列表 |
| `scenes` | array | no | Scene (multi-step) triggers / 场景（多步骤）触发器列表 |

### `listen` — Local Listen Port / 本地监听端口

ccsd listens on UDP only for incoming commands.

ccsd 仅通过 UDP 监听接收指令。

| Field | Type | Required | Default | Description |
|-------|------|----------|---------|-------------|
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

All data is sent as raw bytes. The `data` field supports both plain text (UTF-8) and hex encoding (`hex:` prefix).

所有数据均以原始字节发送。`data` 字段支持纯文本（UTF-8）和十六进制编码（`hex:` 前缀）。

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

See `config.example.json` for a full annotated example. Below is a minimal excerpt:

完整注释示例见 `config.example.json`。以下为精简摘录：

```json
{
  "listen": {
    "udp_port": 7788
  },
  "rules": [
    {
      "_comment": "Send hex power-on command via UDP / 通过 UDP 发送十六进制开机指令",
      "match": "power_on_pc",
      "type": "udp",
      "ip": "192.168.1.100",
      "port": 7777,
      "data": "hex:FF 2E AA B1 B7 FF"
    },
    {
      "_comment": "Plain text UDP / 纯文本 UDP 转发",
      "match": "screen_up",
      "type": "udp",
      "ip": "192.168.1.60",
      "port": 5000,
      "data": "UP"
    },
    {
      "_comment": "TCP hex command to projector / TCP 十六进制投影仪指令",
      "match": "projector_hdmi1",
      "type": "tcp",
      "ip": "192.168.1.50",
      "port": 7142,
      "data": "hex:02 03 00 00 00 01 06"
    }
  ],
  "scenes": [
    {
      "_comment": "Meeting start: WOL → wait 3s → projector → lower screen / 开会：网络唤醒 → 等3秒 → 投影仪 → 降幕布",
      "match": "start_meeting",
      "steps": [
        {"type": "wol",   "mac": "AA:BB:CC:DD:EE:FF"},
        {"type": "wait",  "ms": 3000},
        {"type": "tcp",   "ip": "192.168.1.50", "port": 7142, "data": "hex:02 03 00 00 00 01 06"},
        {"type": "wait",  "ms": 500},
        {"type": "udp",   "ip": "192.168.1.60", "port": 5000, "data": "DOWN"}
      ]
    },
    {
      "_comment": "Meeting end: raise screen → wait 1s → power off / 散会：升幕布 → 等1秒 → 关机",
      "match": "end_meeting",
      "steps": [
        {"type": "udp",   "ip": "192.168.1.60", "port": 5000, "data": "UP"},
        {"type": "wait",  "ms": 1000},
        {"type": "udp",   "ip": "192.168.1.100", "port": 7777, "data": "hex:FF 2E BB C1 D8 00"}
      ]
    }
  ]
}
```

This config:
- Listens on UDP 7788 / 监听 UDP 7788
- 5 rules: hex UDP commands, plain-text UDP, TCP hex for projector / 5 条规则：十六进制 UDP 指令、纯文本 UDP、TCP 十六进制投影仪指令
- 2 scenes: `start_meeting` (WOL + projector + screen down) and `end_meeting` (screen up + power off) / 2 个场景：开会（唤醒+投影仪+降幕布）和散会（升幕布+关机）

---

## Interactive Console / 交互控制台

When ccsd is launched in a real terminal (double-click or `./ccsd`), it opens an interactive console:

当 ccsd 在真实终端中启动时（双击或 `./ccsd`），会打开交互控制台：

```
  +------------------------------------+
  |      CCS  Central Control          |
  +------------------------------------+
  |  Port: 7788                        |
  |  IP:   192.168.1.5                 |
  |  Rules:5     Scenes:2              |
  |  PID:   12345                      |
  +------------------------------------+

  Commands:
    status, s     Show status
    reload, r     Reload config (consume new config.json if present)
    stop, q       Stop daemon
    clear         Clear screen
    help, ?       Show this help

ccs>
```

| Command | Alias | Action |
|---------|-------|--------|
| `status` | `s` | Show rules/scenes count, port, IP, PID / 显示规则/场景数量、端口、IP、进程号 |
| `reload` | `r` | Hot-reload config (consume new config.json if present; else read config.dat) / 热重载配置（有新 config.json 则消费；否则读 config.dat） |
| `stop`, `quit`, `exit` | `q` | Graceful shutdown / 优雅退出 |
| `clear` | `cls` | Clear screen / 清屏 |
| `help` | `h`, `?` | Show help / 显示帮助 |

---

## Logs / 日志

Log directory: `<exe_dir>/log/` (override with `-l` flag / 可用 `-l` 参数指定)

Daily log files: `ccsd-2026-05-02.log`, auto-cleaned after 1 month.

日志目录：`<exe_dir>/log/`，每天一个日志文件如 `ccsd-2026-05-02.log`，超一个月自动清理。

| Level | Destination | Content |
|-------|-------------|---------|
| INFO | stdout + log file | Startup, shutdown, reload, matches, scenes, errors / 启动、关闭、重载、匹配、场景、错误 |
| DEBUG | log file only | Connection details, config load / 连接详情、配置加载 |

---

## How It Works / 工作原理

### 1. Config Loading / 配置加载

On startup or reload (`SIGHUP` / `reload` command), the system checks in order:

1. **`config.json` exists** — Read JSON → validate → encrypt with AES-256-GCM → write `config.dat` → **delete** `config.json` → activate
2. **Only `config.dat` exists** — Read → decrypt → validate → activate
3. **Neither exists** — Create default config (empty rules, UDP :7788) → encrypt to `config.dat` → activate

This ensures plaintext rules never persist on disk at runtime.

启动或重载时（`SIGHUP` / `reload` 命令），按以下顺序加载：

1. **`config.json` 存在** — 读取 JSON → 验证 → AES-256-GCM 加密 → 写入 `config.dat` → **删除** `config.json` → 激活
2. **仅 `config.dat` 存在** — 读取 → 解密 → 验证 → 激活
3. **都不存在** — 创建默认配置（空规则，UDP :7788）→ 加密写入 `config.dat` → 激活

这确保了明文规则不会在运行时保留在磁盘上。

### 2. Receive / 接收
ccsd listens on the configured UDP port. Incoming data is read into a buffered channel (capacity 256).

ccsd 在配置的 UDP 端口上监听，收到的数据读入缓冲通道（容量 256）。

### 3. Match / 匹配
Each incoming message is compared against all rules and scenes. Matching is plain-text only — incoming bytes are compared directly against the UTF-8 bytes of the `match` string (`bytes.Equal`). Both rules and scenes match independently — a single message can trigger multiple rules AND multiple scenes.

每条收到的消息会与所有规则和场景进行比对。匹配仅支持纯文本——传入字节直接与 `match` 字符串的 UTF-8 字节比对。规则和场景独立匹配 —— 一条消息可以同时触发多条规则和多个场景。

### 4. Forward (Rule) / 转发（规则）
Data is decoded (plain text or `hex:` prefix) and sent as raw bytes to the target via TCP or UDP.

数据解码后（纯文本或 `hex:` 前缀）以原始字节通过 TCP/UDP 发送到目标。

- **TCP**: connections are pooled (`sync.Map` + mutex), tested with non-blocking reads before reuse, and protected by TCP KeepAlive (30s). On write failure, the bad connection is discarded (via `CompareAndDelete`) and a fresh one is dialed for retry.
  TCP 连接池化（`sync.Map` + 互斥锁），复用前通过非阻塞 read 检测健康状态，并启用了 TCP KeepAlive（30 秒）。写入失败时通过 `CompareAndDelete` 安全丢弃坏连接并重新拨号重试。

- **UDP**: stateless send with up to 3 retries (100ms apart) on dial or write failure.
  无状态发送，拨号或写入失败时最多重试 3 次（间隔 100ms）。

### 5. Scene Execution / 场景执行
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

### 6. Hot Reload / 热重载
Config is stored in `atomic.Value`. On SIGHUP (or `reload` console command), the config is reloaded and atomically swapped. If a new `config.json` is present, it is consumed (encrypted → stored → deleted). No connections are dropped.

配置存储在 `atomic.Value` 中。收到 SIGHUP（或控制台 `reload` 命令）时，重新加载配置并原子替换。如果有新 `config.json`，会被消费（加密→存储→删除）。不会断开已有连接。

### 7. Shutdown / 关闭
SIGINT/SIGTERM, console `stop` command, or closing the terminal window all trigger graceful shutdown: close the UDP listener, drain the receive channel, close all pooled TCP connections, wait for goroutines.

SIGINT/SIGTERM、控制台 `stop` 命令、或关闭终端窗口均触发优雅关闭：关闭 UDP 监听器、排空接收通道、关闭所有池化 TCP 连接、等待 goroutine 退出。

---

## Encrypted Storage / 加密存储

Config is stored on disk using AES-256-GCM encryption. The key is derived from an obfuscated internal seed via SHA-256.

配置文件以 AES-256-GCM 加密存储在磁盘上。密钥通过 SHA-256 从混淆的内部种子派生。

| File | Format | Persistence |
|------|--------|-------------|
| `config.json` | Plaintext JSON / 明文 JSON | Temporary — deleted after load / 临时——加载后删除 |
| `config.dat` | `[12-byte random nonce][AES-256-GCM ciphertext]` | Persistent / 持久化 |

To update rules: place a new `config.json`, then start ccsd or trigger a reload. The JSON is consumed and deleted immediately.

更新规则：放置新的 `config.json`，然后启动 ccsd 或触发重载。JSON 会被立即消费并删除。

---

## Platform Notes / 平台说明

### macOS / Linux
- TTY detection via `TIOCGETA` (macOS) / `TCGETS` (Linux) ioctl
- On fatal errors, pauses for Enter before exit (so the user can read the message)

### Windows
- Double-click `ccsd.exe` to launch with interactive console
- TTY detection via `ModeCharDevice`
- On fatal errors, pauses for Enter before exit (so the user can read the message)

---

## Project Structure / 项目结构

```
go-ccs-sys/
├── cmd/ccsd/
│   ├── main.go                    # Daemon core / 守护进程核心
│   ├── term_darwin.go             # macOS TTY detection
│   ├── term_linux.go              # Linux TTY detection
│   └── term_windows.go            # Windows TTY detection
├── internal/
│   ├── config.go                  # Config types, load/save/validate, AES-256-GCM encrypt/decrypt, atomic holder
│   ├── forwarder.go               # TCP/UDP send, connection pool (CompareAndDelete), scene runner
│   ├── matcher.go                 # Byte-level exact matching
│   ├── wol.go                     # Wake-on-LAN magic packet
│   └── internal_test.go           # Unit tests / 单元测试
├── build/                         # Prebuilt binaries / 预编译二进制文件
├── config.example.json            # Annotated example configuration / 注释示例配置
├── go.mod
└── README.md
```

---

## Requirements / 环境要求

- Go 1.21+
- No external dependencies / 无外部依赖（standard library only）
