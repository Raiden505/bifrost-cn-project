#!/usr/bin/env bash
MODE=$1
RATE_MBPS=${2:-100}

if ! [[ "$RATE_MBPS" =~ ^[0-9]+([.][0-9]+)?$ ]] || awk "BEGIN { exit !($RATE_MBPS <= 0) }"; then
  echo "❌ Invalid rate: $RATE_MBPS (must be a positive number in Mbps)"
  exit 1
fi

scale_rate() {
  awk -v base="$1" -v pct="$2" 'BEGIN {
    r = base * pct
    if (r < 0.1) r = 0.1
    s = sprintf("%.2f", r)
    sub(/0+$/, "", s)
    sub(/\.$/, "", s)
    print s
  }'
}

# Make sure the testbed exists first
if ! sudo ip netns list | grep -q client_ns || ! sudo ip netns list | grep -q server_ns; then
  echo "❌ client_ns / server_ns not found. Run scripts/setup_netns.sh first."
  exit 1
fi

# Show what's currently applied on both ends (without changing anything)
if [ "$MODE" == "status" ]; then
  sudo ip netns exec client_ns tc qdisc show dev veth0
  sudo ip netns exec server_ns tc qdisc show dev veth1
  exit 0
fi

# Clear existing rules
sudo ip netns exec client_ns tc qdisc del dev veth0 root 2>/dev/null || true
sudo ip netns exec server_ns tc qdisc del dev veth1 root 2>/dev/null || true

case "$MODE" in
  "baseline"|"none"|"")
    sudo ip netns exec client_ns tc qdisc add dev veth0 root netem rate ${RATE_MBPS}mbit delay 1ms
    sudo ip netns exec server_ns tc qdisc add dev veth1 root netem rate ${RATE_MBPS}mbit delay 1ms
    echo "🟢 Applied: Healthy Baseline (${RATE_MBPS} Mbps, 2ms RTT, 0% Loss)"
    ;;
  "bandwidth"|"rate10")
    sudo ip netns exec client_ns tc qdisc add dev veth0 root netem rate 10mbit delay 1ms
    sudo ip netns exec server_ns tc qdisc add dev veth1 root netem rate 10mbit delay 1ms
    echo "🟡 Applied: Bandwidth Limitation (10 Mbps Cap, 2ms RTT, 0% Loss)"
    ;;
  "delay"|"delay50")
    sudo ip netns exec client_ns tc qdisc add dev veth0 root netem rate ${RATE_MBPS}mbit delay 50ms
    sudo ip netns exec server_ns tc qdisc add dev veth1 root netem rate ${RATE_MBPS}mbit delay 50ms
    echo "🟡 Applied: High Intrinsic Delay (${RATE_MBPS} Mbps, 100ms RTT, 0% Loss)"
    ;;
  "loss"|"loss3")
    sudo ip netns exec client_ns tc qdisc add dev veth0 root netem rate ${RATE_MBPS}mbit delay 5ms loss 3%
    sudo ip netns exec server_ns tc qdisc add dev veth1 root netem rate ${RATE_MBPS}mbit delay 5ms loss 3%
    echo "🔴 Applied: Random Packet Loss (${RATE_MBPS} Mbps, 10ms RTT, 3% Loss)"
    ;;
  "congestion")
    CONG_RATE=$(scale_rate "$RATE_MBPS" 0.20)
    sudo ip netns exec client_ns tc qdisc add dev veth0 root netem rate ${CONG_RATE}mbit delay 25ms 18ms distribution normal loss 1.5%
    sudo ip netns exec server_ns tc qdisc add dev veth1 root netem rate ${CONG_RATE}mbit delay 25ms 18ms distribution normal loss 1.5%
    echo "🔴 Applied: Heavy Queueing Congestion (${CONG_RATE} Mbps [20% of ${RATE_MBPS} Mbps], High Jitter ±18ms)"
    ;;
  "bufferbloat")
    BB_RATE=$(scale_rate "$RATE_MBPS" 0.15)
    sudo ip netns exec client_ns tc qdisc add dev veth0 root netem rate ${BB_RATE}mbit delay 5ms limit 2000
    sudo ip netns exec server_ns tc qdisc add dev veth1 root netem rate ${BB_RATE}mbit delay 5ms limit 2000
    echo "🟣 Applied: Bufferbloat Profile (${BB_RATE} Mbps [15% of ${RATE_MBPS} Mbps] Bottleneck with Deep Queue)"
    ;;
  *)
    # Unknown mode -> put baseline back so the link is never left bare, then fail
    sudo ip netns exec client_ns tc qdisc add dev veth0 root netem rate ${RATE_MBPS}mbit delay 1ms
    sudo ip netns exec server_ns tc qdisc add dev veth1 root netem rate ${RATE_MBPS}mbit delay 1ms
    echo "❌ Unknown mode: $MODE (reset to baseline)"
    echo "Usage: $0 {baseline|none|bandwidth|rate10|delay|delay50|loss|loss3|congestion|bufferbloat|status} [rate_mbps]"
    exit 1
    ;;
esac
