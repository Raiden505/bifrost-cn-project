package netengine

import (
	"bifrost/pkg/models"
	"bufio"
	"encoding/json"
	"fmt"
	"log"
	"net"
)

// StartServer starts the UDP echo server (:9002) and the TCP control server (:9000).
func StartServer() {
	go StartUDPEchoServer()
	StartControlServer()
}

func StartControlServer() {
	listener, err := net.Listen("tcp", ":9000")
	if err != nil {
		fmt.Println("Error while initiating listener:", err)
		return
	}
	defer listener.Close()

	log.Println("Control server listening on :9000")

	for {
		ctrlConn, err := listener.Accept()
		if err != nil {
			fmt.Println("Error while accepting control connection:", err)
			continue
		}
		handleControlConn(ctrlConn)
	}
}

func handleControlConn(ctrlConn net.Conn) {
	defer ctrlConn.Close()

	reader := bufio.NewReader(ctrlConn)
	line, err := reader.ReadBytes('\n')
	if err != nil {
		fmt.Println("Error reading config:", err)
		return
	}

	var cfg models.TestConfig
	if err := json.Unmarshal(line, &cfg); err != nil {
		fmt.Println("Error decoding config:", err)
		return
	}

	tcpListener, err := net.Listen("tcp", ":9001")
	if err != nil {
		fmt.Println("Error starting TCP goodput listener:", err)
		return
	}

	resultChan := make(chan TCPResult, 1)
	go ServeTCPGoodput(tcpListener, resultChan)

	if _, err := ctrlConn.Write([]byte("READY\n")); err != nil {
		fmt.Println("Error sending READY:", err)
		tcpListener.Close()
		return
	}

	if _, err := reader.ReadString('\n'); err != nil {
		fmt.Println("Error reading GET_RESULTS:", err)
		tcpListener.Close()
		return
	}

	res := <-resultChan
	if err := json.NewEncoder(ctrlConn).Encode(res); err != nil {
		fmt.Println("Error encoding TCP results:", err)
	}
}
