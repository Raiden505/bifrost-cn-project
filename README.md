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
Use the dropdown in the Web UI or run `scripts/impair.sh` directly:

```bash
sudo ./scripts/impair.sh baseline     # 100 Mbps, 2ms RTT, 0% loss (alias: none)
sudo ./scripts/impair.sh rate10       # 10 Mbps cap, 2ms RTT, 0% loss (alias: bandwidth)
sudo ./scripts/impair.sh delay50      # 100 Mbps, 100ms RTT, 0% loss (alias: delay)
sudo ./scripts/impair.sh loss3        # 100 Mbps, 10ms RTT, 3% loss (alias: loss)
sudo ./scripts/impair.sh congestion   # 20 Mbps, 50ms RTT ±18ms normal jitter, 1.5% loss
sudo ./scripts/impair.sh bufferbloat  # 15 Mbps bottleneck, deep queue (limit 2000)
sudo ./scripts/impair.sh status       # Show active tc qdisc rules
```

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
- **`POST /api/impair`**: Applies a `tc/netem` preset via `scripts/impair.sh` using either `{"preset": "loss3"}` or `?preset=loss3`.

## Testing

Run static checks and the loopback end-to-end integration test (`normal` + `bufferbloat` modes):
```bash
go vet ./...
go test -v ./...
```
