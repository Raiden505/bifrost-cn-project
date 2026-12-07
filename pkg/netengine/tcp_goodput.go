package netengine

import (
	"net"
	"time"
)

func RunTCPClient(serverIP string, durationSec int) error {
	if durationSec <= 0 {
		durationSec = 5
	}

	conn, err := net.DialTimeout("tcp", serverIP+":9001", 5*time.Second)
	if err != nil {
		return err
	}

	chunk := make([]byte, 65536)
	start := time.Now()

	for time.Since(start) < time.Duration(durationSec)*time.Second {
		_, err := conn.Write(chunk)
		if err != nil {
			break
		}
	}

	conn.Close()
	return nil
}
