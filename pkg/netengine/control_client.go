package netengine

import (
	"bifrost/pkg/models"
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"sync"
	"time"
)

// RunClientTest executes the control handshake, UDP probes, and TCP goodput test against the server.
func RunClientTest(cfg models.TestConfig) (models.RawTestOutput, error) {
	if cfg.ServerIP == "" {
		cfg.ServerIP = "10.0.0.2"
	}
	if cfg.DurationSec <= 0 {
		cfg.DurationSec = 5
	}
	if cfg.ProbeIntervalMs <= 0 {
		cfg.ProbeIntervalMs = 20
	}

	ctrlConn, err := net.DialTimeout("tcp", cfg.ServerIP+":9000", 5*time.Second)
	if err != nil {
		return models.RawTestOutput{}, fmt.Errorf("failed to connect to control server %s:9000: %w", cfg.ServerIP, err)
	}
	defer ctrlConn.Close()

	if err := json.NewEncoder(ctrlConn).Encode(cfg); err != nil {
		return models.RawTestOutput{}, fmt.Errorf("failed to send test config: %w", err)
	}

	reader := bufio.NewReader(ctrlConn)
	if _, err := reader.ReadString('\n'); err != nil {
		return models.RawTestOutput{}, fmt.Errorf("failed waiting for server READY: %w", err)
	}

	var udpSamples []models.RawProbeSample
	var tcpErr error

	if !cfg.BufferbloatMode {
		udpSamples = RunUDPProbe(cfg.ServerIP, cfg.DurationSec, cfg.ProbeIntervalMs, "normal")
		tcpErr = RunTCPClient(cfg.ServerIP, cfg.DurationSec)
	} else {
		idleSamples := RunUDPProbe(cfg.ServerIP, 3, cfg.ProbeIntervalMs, "idle")
		var loadedSamples []models.RawProbeSample
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			loadedSamples = RunUDPProbe(cfg.ServerIP, cfg.DurationSec, cfg.ProbeIntervalMs, "loaded")
		}()
		go func() {
			defer wg.Done()
			tcpErr = RunTCPClient(cfg.ServerIP, cfg.DurationSec)
		}()
		wg.Wait()

		offset := uint64(len(idleSamples))
		for i := range loadedSamples {
			loadedSamples[i].SeqNum += offset
		}
		udpSamples = make([]models.RawProbeSample, 0, len(idleSamples)+len(loadedSamples))
		udpSamples = append(udpSamples, idleSamples...)
		udpSamples = append(udpSamples, loadedSamples...)
	}

	if tcpErr != nil {
		return models.RawTestOutput{}, fmt.Errorf("tcp goodput test failed: %w", tcpErr)
	}

	if _, err := ctrlConn.Write([]byte("GET_RESULTS\n")); err != nil {
		return models.RawTestOutput{}, fmt.Errorf("failed to request TCP results: %w", err)
	}

	line, err := reader.ReadBytes('\n')
	if err != nil {
		return models.RawTestOutput{}, fmt.Errorf("failed reading TCP results: %w", err)
	}

	var tcpRes TCPResult
	if err := json.Unmarshal(line, &tcpRes); err != nil {
		return models.RawTestOutput{}, fmt.Errorf("failed decoding TCP results: %w", err)
	}

	if tcpRes.Intervals == nil {
		tcpRes.Intervals = make([]models.RawTCPInterval, 0)
	}
	if udpSamples == nil {
		udpSamples = make([]models.RawProbeSample, 0)
	}

	return models.RawTestOutput{
		TotalTCPBytes:   tcpRes.TotalBytes,
		ActualTCPDurSec: tcpRes.ActualDuration,
		TCPIntervals:    tcpRes.Intervals,
		UDPSamples:      udpSamples,
	}, nil
}
