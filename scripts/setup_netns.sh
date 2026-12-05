#!/usr/bin/env bash
set -e

# Clean up old namespaces if they exist
sudo ip netns del client_ns 2>/dev/null || true
sudo ip netns del server_ns 2>/dev/null || true

# 1. Create two virtual network namespaces
sudo ip netns add client_ns
sudo ip netns add server_ns

# 2. Create a virtual ethernet cable (veth0 <-> veth1)
sudo ip link add veth0 type veth peer name veth1

# 3. Plug veth0 into client_ns and veth1 into server_ns
sudo ip link set veth0 netns client_ns
sudo ip link set veth1 netns server_ns

# 4. Assign IP addresses (10.0.0.1 and 10.0.0.2) and turn them ON
sudo ip netns exec client_ns ip addr add 10.0.0.1/24 dev veth0
sudo ip netns exec client_ns ip link set veth0 up
sudo ip netns exec client_ns ip link set lo up

sudo ip netns exec server_ns ip addr add 10.0.0.2/24 dev veth1
sudo ip netns exec server_ns ip link set veth1 up
sudo ip netns exec server_ns ip link set lo up

# 5. Set default baseline speed to 100 Mbps
sudo ip netns exec client_ns tc qdisc add dev veth0 root netem rate 100mbit
sudo ip netns exec server_ns tc qdisc add dev veth1 root netem rate 100mbit

# 6. Sanity check: client should be able to reach server
if sudo ip netns exec client_ns ping -c 1 -W 1 10.0.0.2 >/dev/null 2>&1; then
  echo "✅ Testbed Ready! Client: 10.0.0.1 (client_ns) <---> Server: 10.0.0.2 (server_ns)"
else
  echo "❌ Testbed created but client_ns cannot ping 10.0.0.2"
  exit 1
fi
