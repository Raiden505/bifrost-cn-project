#!/usr/bin/env bash
MODE=$1
SPEED=$2 # Optional: link speed in Mbps (overrides the preset's default speed)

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

# Speed must be a positive number (decimals allowed, e.g. 0.5 or 2.5)
if [ -n "$SPEED" ] && ! [[ "$SPEED" =~ ^[0-9]+(\.[0-9]+)?$ && "$SPEED" =~ [1-9] ]]; then
  echo "❌ Invalid speed: $SPEED (must be a positive number in Mbps)"
  exit 1
fi

# "speed" mode needs a speed to be given
if [ "$MODE" == "speed" ] && [ -z "$SPEED" ]; then
  echo "❌ speed mode needs a value, e.g. $0 speed 25"
  exit 1
fi

# Applies the same netem rule on both ends of the cable
# $1 = speed in Mbps, rest = extra netem options (delay, loss, limit...)
apply() {
  local rate=$1
  shift
  sudo ip netns exec client_ns tc qdisc add dev veth0 root netem rate ${rate}mbit "$@"
  sudo ip netns exec server_ns tc qdisc add dev veth1 root netem rate ${rate}mbit "$@"
}

# Clear existing rules
sudo ip netns exec client_ns tc qdisc del dev veth0 root 2>/dev/null || true
sudo ip netns exec server_ns tc qdisc del dev veth1 root 2>/dev/null || true

case "$MODE" in
  "baseline"|"none"|"")
    RATE=${SPEED:-100}
    apply $RATE delay 1ms
    echo "🟢 Applied: Healthy Baseline (${RATE} Mbps, 2ms RTT, 0% Loss)"
    ;;
  "speed")
    RATE=$SPEED
    apply $RATE delay 1ms
    echo "🟢 Applied: Custom Speed (${RATE} Mbps, 2ms RTT, 0% Loss)"
    ;;
  "bandwidth"|"rate10")
    RATE=${SPEED:-10}
    apply $RATE delay 1ms
    echo "🟡 Applied: Bandwidth Limitation (${RATE} Mbps Cap, 2ms RTT, 0% Loss)"
    ;;
  "delay"|"delay50")
    RATE=${SPEED:-100}
    apply $RATE delay 50ms
    echo "🟡 Applied: High Intrinsic Delay (${RATE} Mbps, 100ms RTT, 0% Loss)"
    ;;
  "loss"|"loss3")
    RATE=${SPEED:-100}
    apply $RATE delay 5ms loss 3%
    echo "🔴 Applied: Random Packet Loss (${RATE} Mbps, 10ms RTT, 3% Loss)"
    ;;
  "congestion")
    RATE=${SPEED:-20}
    apply $RATE delay 25ms 18ms distribution normal loss 1.5%
    echo "🔴 Applied: Heavy Queueing Congestion (${RATE} Mbps, High Jitter ±18ms)"
    ;;
  "bufferbloat")
    RATE=${SPEED:-15}
    apply $RATE delay 5ms limit 2000
    echo "🟣 Applied: Bufferbloat Profile (${RATE} Mbps Bottleneck with Deep Queue)"
    ;;
  *)
    # Unknown mode -> put baseline back so the link is never left bare, then fail
    apply 100 delay 1ms
    echo "❌ Unknown mode: $MODE (reset to baseline)"
    echo "Usage: $0 {baseline|none|speed|bandwidth|rate10|delay|delay50|loss|loss3|congestion|bufferbloat|status} [speed_mbps]"
    echo "  e.g. $0 speed 25      -> clean 25 Mbps link"
    echo "       $0 loss3 50      -> 3% loss preset on a 50 Mbps link"
    exit 1
    ;;
esac
