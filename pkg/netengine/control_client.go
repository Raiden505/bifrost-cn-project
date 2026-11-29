package netengine

import (
	"bifrost/pkg/models"
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"sync"
)

func RunControlClient(cfg models.TestConfig) {
	ctrlConn, err := net.Dial("tcp", cfg.ServerIP+":9000")
	if err != nil {
		fmt.Println("Error while making tcp connection")
		return
	}
	defer ctrlConn.Close()

	json.NewEncoder(ctrlConn).Encode(cfg)
	reader := bufio.NewReader(ctrlConn)
	_, readerErr := reader.ReadString('\n')
	if readerErr != nil {
		fmt.Println("error in reader")
		return
	}

	var udpResult []models.RawProbeSample
	var baselineUDPResult []models.RawProbeSample
	if !cfg.BufferbloatMode {
		//Standard mode
		udpResult = RunUDPProbe(cfg.ServerIP, cfg.DurationSec, cfg.ProbeIntervalMs, "normal")
		RunTCPClient(cfg.ServerIP, cfg.DurationSec)
	} else {
		baselineUDPResult = RunUDPProbe(cfg.ServerIP, 3, cfg.ProbeIntervalMs, "idle")
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			udpResult = RunUDPProbe(cfg.ServerIP, cfg.DurationSec, cfg.ProbeIntervalMs, "loaded")
		}()
		go func() {
			defer wg.Done()
			RunTCPClient(cfg.ServerIP, cfg.DurationSec)
		}()
		wg.Wait()
	}

	ctrlConn.Write([]byte("GET_RESULTS\n"))
	var tcpRes TCPResult
	json.NewDecoder(reader).Decode(&tcpRes)

	fmt.Printf("Total TCP Bytes: %d, Total TCP Intervals: %d, UDP Result length: %d, baseline UDP Result length: %d\n", tcpRes.TotalBytes, len(tcpRes.Intervals), len(udpResult), len(baselineUDPResult))

}
