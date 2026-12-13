# Bifrost

Bifrost is an active network diagnostics tool written in Go. It measures application-layer TCP goodput alongside UDP round-trip time (RTT), RFC 3550 jitter, and packet loss against a target host, runs a rule-based diagnostic classifier, and presents the results in a single-page web dashboard with JSON report export.

## Features

- **Active TCP Goodput Engine (`:9001`)**: Streams 64 KB chunks over TCP and records 250 ms interval goodput samples, distinguishing application goodput from link capacity (~5.4% framing/protocol overhead).
- **UDP Probe Engine (`:9002`)**: Sends 64-byte timestamped probes every 20 ms (configurable) to measure RTT percentiles (`min`, `mean`, `median`, `p95`, `max`, `stddev`), packet loss, and RFC 3550 smoothed jitter.
- **Bufferbloat Mode (Idle vs. Loaded)**: Runs a 3-second idle UDP baseline followed by simultaneous UDP probing and TCP saturation to measure queueing delay inflation (`LoadedMeanRTTMs - IdleMeanRTTMs`).
- **Rule-Based Diagnostic Engine**: Classifies network conditions into `Bufferbloat / Queueing Delay Under Load`, `Random Packet Loss (Non-Congestive)`, `Network Congestion / Competing Traffic`, `High Intrinsic Propagation Delay`, `Bandwidth Bottleneck / Rate Cap`, or `Healthy Network`.
- **Web Dashboard & HTTP API (`:8080`)**: Configures tests, triggers Linux `tc/netem` impairment presets, visualizes per-probe RTT and TCP goodput over time with Chart.js, and exports full JSON reports.
- **Linux Network Namespace Testbed**: Includes bash scripts to spin up isolated `client_ns` (`10.0.0.1`) and `server_ns` (`10.0.0.2`) namespaces over a `veth` pair with `tc netem` impairment profiles.

## Architecture & Ports

| Port | Protocol | Role |
|------|----------|------|
| `9000` | TCP | Control channel (`TestConfig` handshake, `READY`, `GET_RESULTS` + TCP stats JSON) |
| `9001` | TCP | Bulk goodput data stream (64 KB chunks, 250 ms measurement intervals) |
| `9002` | UDP | Echo server for 64-byte sequence-numbered RTT/loss probes |
| `8080` | HTTP | Client Web Dashboard (`pkg/web/static/index.html`) and JSON API |

## Project Structure

```text
bifrost/
├── main.go                       # CLI entry point (--mode=client|server, --port=8080)
├── go.mod                        # Go module definition (go 1.26.3)
├── pkg/
│   ├── models/
│   │   └── types.go              # Shared data contracts (TestConfig, RawTestOutput, ComputedStats, DiagnosisResult, FinalReport)
│   ├── netengine/
│   │   ├── control_client.go     # RunClientTest() control handshake & test orchestration
│   │   ├── control_server.go     # StartServer() / StartControlServer() multi-run control loop
│   │   ├── tcp_goodput.go        # RunTCPClient() bulk TCP sender
│   │   ├── tcp_server.go         # ServeTCPGoodput() / StartTCPServer() interval byte counter
│   │   ├── udp_probe.go          # RunUDPProbe() RTT & packet loss probe client
│   │   ├── udp_server.go         # StartUDPEchoServer() UDP echo responder
│   │   └── integration_test.go   # Loopback integration test (normal & bufferbloat modes)
│   ├── analyzer/
│   │   ├── stats.go              # CalculateStats() goodput, percentiles, RFC 3550 jitter, bufferbloat math
│   │   └── diagnosis.go          # Diagnose() 6-rule network condition classifier
│   └── web/
│       ├── api.go                # HTTP server (/api/run, /api/impair, static dashboard)
│       └── static/
│           └── index.html        # Single-page UI with Chart.js visualizations
└── scripts/
    ├── setup_netns.sh            # Creates client_ns (10.0.0.1) <-> server_ns (10.0.0.2) veth testbed
    └── impair.sh                 # Applies tc/netem impairment presets on veth0/veth1
```

## Build & Run (Linux Testbed)

### Prerequisites
- Go (1.26+)
- Linux with `iproute2` (`ip netns`, `tc netem`) and `sudo` privileges for the virtual testbed

### 1. Build the Binary
```bash
go build -o bifrost main.go
```

### 2. Set Up Virtual Network Namespaces
```bash
chmod +x scripts/*.sh
sudo ./scripts/setup_netns.sh
```
This creates `client_ns` (`10.0.0.1`) and `server_ns` (`10.0.0.2`) connected by `veth0 <-> veth1` at a default 100 Mbps rate.

### 3. Start Server and Client
```bash
# Start the Bifrost server inside server_ns (10.0.0.2)
sudo ip netns exec server_ns ./bifrost --mode=server &

# Start the Bifrost client + Web UI inside client_ns (10.0.0.1)
sudo ip netns exec client_ns ./bifrost --mode=client --port=8080
```
Open `http://localhost:8080` from inside `client_ns` (or bridge/forward port `8080` to your host browser).

### 4. Apply Network Impairment Profiles
Use the dropdown in the Web UI or run `scripts/impair.sh` directly. An optional `[rate_mbps]` second argument sets the base link capacity (defaults to `100`; the Web UI automatically forwards **Capacity (Mbps)**):

```bash
sudo ./scripts/impair.sh baseline [rate_mbps]     # <rate> Mbps, 2ms RTT, 0% loss (alias: none)
sudo ./scripts/impair.sh rate10                  # 10 Mbps cap, 2ms RTT, 0% loss (alias: bandwidth)
sudo ./scripts/impair.sh delay50 [rate_mbps]      # <rate> Mbps, 100ms RTT, 0% loss (alias: delay)
sudo ./scripts/impair.sh loss3 [rate_mbps]        # <rate> Mbps, 10ms RTT, 3% loss (alias: loss)
sudo ./scripts/impair.sh congestion [rate_mbps]   # 20% of <rate> Mbps (20 Mbps at 100), 50ms RTT ±18ms normal jitter, 1.5% loss
sudo ./scripts/impair.sh bufferbloat [rate_mbps]  # 15% of <rate> Mbps (15 Mbps at 100), deep queue (limit 2000)
sudo ./scripts/impair.sh status                   # Show active tc qdisc rules
```

## Build & Run on Windows with WSL2 (Network Namespaces + Port Forwarding)

Because `client_ns` is isolated from the WSL root namespace, WSL's automatic `localhost` forwarding to Windows cannot reach port `8080` inside `client_ns` directly. Use `socat` in WSL root to bridge `localhost:8080` into `client_ns`.

### Prerequisites
- WSL2 distro (e.g., Ubuntu) with `iproute2` (`ip`, `tc`) and kernel `sch_netem` support
- `socat` inside WSL (`sudo apt update && sudo apt install -y socat`)
- Go 1.26+ (either on Windows to cross-compile, or inside WSL)

### 1. Build the Linux Binary
From Windows PowerShell in the repo root (or run `go build -o bifrost main.go` directly inside WSL if Go is installed there):
```powershell
$env:GOOS = "linux"; $env:GOARCH = "amd64"; go build -o bifrost main.go; Remove-Item Env:GOOS, Env:GOARCH
```

### 2. Initialize the Network Namespaces (WSL)
In a WSL terminal, navigate to the repo root, ensure LF line endings on the bash scripts (in case Git on Windows checked them out with CRLF), and set up `client_ns` (`10.0.0.1`) and `server_ns` (`10.0.0.2`):
```bash
sed -i 's/\r$//' scripts/setup_netns.sh scripts/impair.sh
sudo bash scripts/setup_netns.sh
```
*(If `tc` reports that `netem` is not loaded, run `sudo modprobe sch_netem` once and re-run `scripts/setup_netns.sh`.)*

### 3. Start Server, Client, and Port Forwarder
Open **3 separate WSL terminals** in the repo root:

- **Terminal 1 — Server (`server_ns`):**
  ```bash
  sudo ip netns exec server_ns ./bifrost --mode=server
  ```
- **Terminal 2 — Client & Web UI (`client_ns`):**
  ```bash
  sudo ip netns exec client_ns ./bifrost --mode=client --port=8080
  ```
- **Terminal 3 — Port `8080` forwarder (WSL root → `client_ns`):**
  ```bash
  sudo socat TCP-LISTEN:8080,fork,reuseaddr 'EXEC:ip netns exec client_ns socat STDIO TCP\:127.0.0.1\:8080'
  ```

### 4. Open the Dashboard
Open **`http://localhost:8080`** in a Windows browser, keep **Server IP** as `10.0.0.2`, set **Capacity (Mbps)**, and test any **Network impairment** preset.

> **Rebuilding tip for WSL2 (`/mnt/c`):** Before cross-compiling a new `./bifrost` binary from Windows, stop **both** `server_ns` and `client_ns` processes and run `rm bifrost` inside WSL so WSL2's DrvFs page cache does not serve stale executable pages.

## Build & Run on Windows PowerShell (Two Devices on the Same LAN)

All Bifrost networking (`:9000`, `:9001`, `:9002`, `:8080`) runs natively on Windows. When running on Windows, Linux `tc/netem` impairment presets are skipped (logged as a harmless warning on the server console), while TCP goodput, UDP RTT/jitter/loss probes, Bufferbloat mode, diagnosis, and JSON export all work directly over your physical LAN/Wi-Fi link.

### 1. Build the Windows Executable
```powershell
go build -o bifrost.exe main.go
```
- **Server PC** only needs `bifrost.exe`.
- **Client PC** needs `bifrost.exe` and `pkg\web\static\index.html` in the same relative path from the working directory.

### 2. On the Server PC (PowerShell)
1. Find the Server PC's LAN IPv4 address (e.g., `192.168.1.42`):
   ```powershell
   ipconfig
   ```
2. Allow the Bifrost server ports through Windows Firewall (run once in an **Administrator** PowerShell):
   ```powershell
   New-NetFirewallRule -DisplayName "Bifrost Server TCP" -Direction Inbound -Protocol TCP -LocalPort 9000,9001 -Action Allow
   New-NetFirewallRule -DisplayName "Bifrost Server UDP" -Direction Inbound -Protocol UDP -LocalPort 9002 -Action Allow
   ```
3. Start the server:
   ```powershell
   .\bifrost.exe --mode=server
   ```

### 3. On the Client PC (PowerShell)
1. From the project root folder, start the client Web UI:
   ```powershell
   .\bifrost.exe --mode=client --port=8080
   ```
2. Open **`http://localhost:8080`** in a browser on the Client PC.
3. Set **Server IP** to the Server PC's LAN IPv4 address, set **Capacity (Mbps)** to match your expected LAN/Wi-Fi link speed, leave **Network impairment** on **`None (baseline)`**, and click **Run diagnostic test**.

## HTTP API

- **`POST /api/run`**: Accepts a `TestConfig` JSON body, optionally applies `impairment_preset`, runs the active TCP/UDP tests, computes stats and diagnosis, and returns a `FinalReport` JSON payload.
  ```json
  {
    "server_ip": "10.0.0.2",
    "duration_sec": 5,
    "probe_interval_ms": 20,
    "link_capacity_mbps": 100,
    "bufferbloat_mode": false,
    "impairment_preset": "none"
  }
  ```
- **`POST /api/impair`**: Applies a `tc/netem` preset via `scripts/impair.sh` using either `{"preset": "loss3", "link_capacity_mbps": 250}` or `?preset=loss3&rate=250` (`link_capacity_mbps` / `rate` is optional and defaults to `100`).

## Testing

Run static checks and the loopback end-to-end integration test (`normal` + `bufferbloat` modes):
```bash
go vet ./...
go test -v ./...
```
