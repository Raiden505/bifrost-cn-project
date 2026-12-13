package web

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"bifrost/pkg/analyzer"
	"bifrost/pkg/models"
	"bifrost/pkg/netengine"
)

var allowedImpairments = map[string]bool{
	"none":        true,
	"baseline":    true,
	"rate10":      true,
	"bandwidth":   true,
	"delay50":     true,
	"delay":       true,
	"loss3":       true,
	"loss":        true,
	"congestion":  true,
	"bufferbloat": true,
}

func applyImpairmentPreset(preset string, rateMbps float64) (string, error) {
	p := strings.TrimSpace(preset)
	if !allowedImpairments[p] {
		return "", fmt.Errorf("invalid impairment preset: %q", preset)
	}
	if rateMbps <= 0 || math.IsNaN(rateMbps) || math.IsInf(rateMbps, 0) {
		rateMbps = 100
	}
	rateStr := strconv.FormatFloat(rateMbps, 'f', -1, 64)
	out, err := exec.Command("bash", "scripts/impair.sh", p, rateStr).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func StartServer(port string) {
	mux := http.NewServeMux()

	mux.Handle("/", http.FileServer(http.Dir("pkg/web/static")))

	mux.HandleFunc("/api/run", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		var cfg models.TestConfig
		if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
			http.Error(w, "invalid JSON request body: "+err.Error(), http.StatusBadRequest)
			return
		}

		if strings.TrimSpace(cfg.ServerIP) == "" {
			cfg.ServerIP = "10.0.0.2"
		}
		if cfg.DurationSec <= 0 {
			cfg.DurationSec = 5
		}
		if cfg.ProbeIntervalMs <= 0 {
			cfg.ProbeIntervalMs = 20
		}
		if cfg.LinkCapacityMbps <= 0 {
			cfg.LinkCapacityMbps = 100.0
		}

		if cfg.ImpairmentPreset != "" {
			out, err := applyImpairmentPreset(cfg.ImpairmentPreset, cfg.LinkCapacityMbps)
			if err != nil {
				log.Printf("warning: impairment preset %q failed (%v): %s", cfg.ImpairmentPreset, err, out)
			} else if out != "" {
				log.Printf("impairment preset %q applied: %s", cfg.ImpairmentPreset, out)
			}
		}

		rawOutput, err := netengine.RunClientTest(cfg)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		stats := analyzer.CalculateStats(cfg, rawOutput)
		diagnosis := analyzer.Diagnose(cfg, stats)

		report := models.FinalReport{
			Timestamp: time.Now().Format("15:04:05"),
			Config:    cfg,
			Raw:       rawOutput,
			Stats:     stats,
			Diagnosis: diagnosis,
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(report); err != nil {
			log.Printf("error encoding report: %v", err)
		}
	})

	mux.HandleFunc("/api/impair", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		preset := strings.TrimSpace(r.URL.Query().Get("preset"))
		rateMbps := 100.0
		if rateStr := strings.TrimSpace(r.URL.Query().Get("rate")); rateStr != "" {
			if parsed, err := strconv.ParseFloat(rateStr, 64); err == nil {
				rateMbps = parsed
			}
		}
		if preset == "" && r.Body != nil {
			var body struct {
				Preset           string  `json:"preset"`
				LinkCapacityMbps float64 `json:"link_capacity_mbps"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, "invalid JSON request body: "+err.Error(), http.StatusBadRequest)
				return
			}
			preset = strings.TrimSpace(body.Preset)
			if body.LinkCapacityMbps > 0 {
				rateMbps = body.LinkCapacityMbps
			}
		}

		if !allowedImpairments[preset] {
			http.Error(w, fmt.Sprintf("invalid impairment preset: %q", preset), http.StatusBadRequest)
			return
		}

		out, err := applyImpairmentPreset(preset, rateMbps)
		if err != nil {
			http.Error(w, fmt.Sprintf("failed to apply preset %q: %v (%s)", preset, err, out), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"status": "ok",
			"preset": preset,
			"output": out,
		})
	})

	log.Println("Server running on http://localhost:" + port)
	log.Fatal(http.ListenAndServe(":"+port, mux))
}
