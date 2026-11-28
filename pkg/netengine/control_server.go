package netengine

import (
	"bifrost/pkg/models"
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"time"
)

func StartControlServer() {
	listener, err := net.Listen("tcp", ":9000")
	if err != nil {
		fmt.Println("Error while initiating listener")
		return
	}
	defer listener.Close()

	ctrlConn, err := listener.Accept()
	if err != nil {
		fmt.Println("Error while connecting")
		return
	}
	defer ctrlConn.Close()

	reader := bufio.NewReader(ctrlConn)
	var cfg models.TestConfig
	json.NewDecoder(reader).Decode(&cfg)

	resultChan := make(chan TCPResult)
	go StartTCPServer(resultChan)
	time.Sleep(50 * time.Millisecond)

	ctrlConn.Write([]byte("READY\n"))

	_, readErr := reader.ReadString('\n')
	if readErr != nil {
		fmt.Println("error while reading")
		return
	}
	res := <-resultChan
	json.NewEncoder(ctrlConn).Encode(res)
}
