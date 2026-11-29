package netengine

import (
	"bifrost/pkg/models"
	"fmt"
	"net"
	"time"
)

type TCPResult struct {
	TotalBytes     uint64                  `json:"total_tcp_bytes"`
	ActualDuration float64                 `json:"actual_duration_sec"`
	Intervals      []models.RawTCPInterval `json:"tcp_intervals"`
}

func StartTCPServer(resultChan chan TCPResult) {
	listener, err := net.Listen("tcp", ":9001")
	if err != nil {
		fmt.Println("An error while connecting")
		return
	}
	defer listener.Close()

	conn, err := listener.Accept()
	if err != nil {
		fmt.Println("An error occured while connecting")
		return
	}
	defer conn.Close()

	buf := make([]byte, 65536)
	start := time.Now()
	windowStart := time.Now()
	var totalBytes uint64
	var windowBytes uint64
	intervalIndex := 0
	var intervals []models.RawTCPInterval

	for {
		n, err := conn.Read((buf))
		if n > 0 {
			totalBytes += uint64(n)
			windowBytes += uint64(n)
		}
		if time.Since(windowStart) >= 250*time.Millisecond {
			intervalIndex++
			mbps := (float64(windowBytes) * 8.0) / (time.Since(windowStart).Seconds() * 1e6)
			intervals = append(intervals, models.RawTCPInterval{IntervalIndex: intervalIndex, BytesRead: windowBytes, GoodputMbps: mbps, ElapsedSec: time.Since(start).Seconds()})
			windowBytes = 0
			windowStart = time.Now()
		}
		if err != nil {
			break
		}
	}

	actualDuration := time.Since(start).Seconds()
	fmt.Printf("TCP Done! Total Bytes: %d | Duration %.2fs | Intervals: %d\n", totalBytes, actualDuration, len(intervals))

	resultChan <- TCPResult{
		TotalBytes:     totalBytes,
		ActualDuration: actualDuration,
		Intervals:      intervals,
	}
}
