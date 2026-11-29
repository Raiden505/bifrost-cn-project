package netengine

import (
	"fmt"
	"net"
	"time"
)

func RunTCPClient(serverIP string, durationSec int) {
	conn, err := net.Dial("tcp", serverIP+":9001")
	if err != nil {
		fmt.Println("Error while connecting")
		return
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
}
