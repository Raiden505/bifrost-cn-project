package netengine

import (
	"testing"
	"time"

	"bifrost/pkg/analyzer"
	"bifrost/pkg/models"
)

func TestLoopbackNormalAndBufferbloat(t *testing.T) {
	go StartServer()
	time.Sleep(100 * time.Millisecond)

	// 1. Standard sequential mode
	normalCfg := models.TestConfig{
		ServerIP:         "127.0.0.1",
		DurationSec:      1,
		ProbeIntervalMs:  20,
		LinkCapacityMbps: 100.0,
		BufferbloatMode:  false,
	}

	rawNormal, err := RunClientTest(normalCfg)
	if err != nil {
		t.Fatalf("normal RunClientTest failed: %v", err)
	}
	if rawNormal.TotalTCPBytes == 0 {
		t.Fatalf("expected TotalTCPBytes > 0, got 0")
	}
	if rawNormal.ActualTCPDurSec <= 0 {
		t.Fatalf("expected ActualTCPDurSec > 0, got %v", rawNormal.ActualTCPDurSec)
	}
	if len(rawNormal.TCPIntervals) == 0 {
		t.Fatalf("expected non-empty TCPIntervals")
	}
	if len(rawNormal.UDPSamples) == 0 {
		t.Fatalf("expected non-empty UDPSamples")
	}

	statsNormal := analyzer.CalculateStats(normalCfg, rawNormal)
	diagNormal := analyzer.Diagnose(normalCfg, statsNormal)
	if diagNormal.Condition == "" || diagNormal.Severity == "" || diagNormal.Summary == "" {
		t.Fatalf("expected non-empty normal diagnosis, got %+v", diagNormal)
	}

	// 2. Bufferbloat mode (second sequential test against the same server)
	bbCfg := models.TestConfig{
		ServerIP:         "127.0.0.1",
		DurationSec:      1,
		ProbeIntervalMs:  20,
		LinkCapacityMbps: 100.0,
		BufferbloatMode:  true,
	}

	rawBB, err := RunClientTest(bbCfg)
	if err != nil {
		t.Fatalf("bufferbloat RunClientTest failed: %v", err)
	}
	if rawBB.TotalTCPBytes == 0 {
		t.Fatalf("expected bufferbloat TotalTCPBytes > 0, got 0")
	}
	if len(rawBB.TCPIntervals) == 0 {
		t.Fatalf("expected non-empty bufferbloat TCPIntervals")
	}

	var hasIdle, hasLoaded bool
	var prevSeq uint64
	for i, s := range rawBB.UDPSamples {
		if s.Phase == "idle" {
			hasIdle = true
		} else if s.Phase == "loaded" {
			hasLoaded = true
		}
		if i > 0 && s.SeqNum <= prevSeq {
			t.Fatalf("expected strictly increasing SeqNum at index %d: prev=%d, curr=%d", i, prevSeq, s.SeqNum)
		}
		prevSeq = s.SeqNum
	}
	if !hasIdle || !hasLoaded {
		t.Fatalf("expected both idle and loaded phases in UDPSamples, got hasIdle=%v hasLoaded=%v", hasIdle, hasLoaded)
	}

	statsBB := analyzer.CalculateStats(bbCfg, rawBB)
	diagBB := analyzer.Diagnose(bbCfg, statsBB)
	if diagBB.Condition == "" || diagBB.Severity == "" || diagBB.Summary == "" {
		t.Fatalf("expected non-empty bufferbloat diagnosis, got %+v", diagBB)
	}
}
