package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"time"
)

const (
	spatulaPollInterval = 10 * time.Second
	spatulaProbeTimeout = 3 * time.Second
	spatulaMaxBody      = 1 << 20
)

type SpatulaStatus struct {
	Configured    bool    `json:"configured"`
	Up            bool    `json:"up"`
	URL           string  `json:"url,omitempty"`
	Printer       string  `json:"printer,omitempty"`
	Enabled       bool    `json:"enabled"`
	DryRun        bool    `json:"dry_run"`
	Version       string  `json:"version,omitempty"`
	Build         string  `json:"build,omitempty"`
	CheckedAt     string  `json:"checked_at,omitempty"`
	State         string  `json:"state,omitempty"`
	Checked       bool    `json:"checked"`
	Positive      bool    `json:"positive"`
	Consecutive   int     `json:"consecutive"`
	Triggered     string  `json:"triggered,omitempty"`
	Detections    int     `json:"detections"`
	TopConfidence float64 `json:"top_confidence"`
}

type spatulaProbe struct {
	url  string
	mu   sync.Mutex
	last SpatulaStatus
}

func newSpatulaProbe(url string) *spatulaProbe {
	if url == "" {
		return nil
	}
	return &spatulaProbe{url: url, last: SpatulaStatus{Configured: true, URL: url}}
}

func (p *spatulaProbe) start() { go p.run() }

func (p *spatulaProbe) run() {
	client := &http.Client{Timeout: spatulaProbeTimeout}
	for {
		p.check(client)
		time.Sleep(spatulaPollInterval)
	}
}

func (p *spatulaProbe) check(client *http.Client) {
	ctx, cancel := context.WithTimeout(context.Background(), spatulaProbeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.url+"/api/status", nil)
	if err != nil {
		p.set(SpatulaStatus{Configured: true, URL: p.url})
		return
	}
	resp, err := client.Do(req)
	if err != nil {
		p.set(SpatulaStatus{Configured: true, URL: p.url})
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		p.set(SpatulaStatus{Configured: true, URL: p.url})
		return
	}
	var body struct {
		Service struct {
			Version string `json:"version"`
			Build   string `json:"build"`
			Enabled bool   `json:"enabled"`
			DryRun  bool   `json:"dry_run"`
			Printer string `json:"printer"`
		} `json:"service"`
		Printer *struct {
			State string `json:"state"`
		} `json:"printer"`
		LastCheck *struct {
			Checked       bool    `json:"checked"`
			Positive      bool    `json:"positive"`
			Consecutive   int     `json:"consecutive"`
			Triggered     string  `json:"triggered"`
			Detections    int     `json:"detections"`
			TopConfidence float64 `json:"top_confidence"`
		} `json:"last_check"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, spatulaMaxBody)).Decode(&body); err != nil {
		p.set(SpatulaStatus{Configured: true, URL: p.url})
		return
	}
	st := SpatulaStatus{
		Configured: true,
		Up:         true,
		URL:        p.url,
		Printer:    body.Service.Printer,
		Enabled:    body.Service.Enabled,
		DryRun:     body.Service.DryRun,
		Version:    body.Service.Version,
		Build:      body.Service.Build,
		CheckedAt:  time.Now().UTC().Format(time.RFC3339),
	}
	if body.Printer != nil {
		st.State = body.Printer.State
	}
	if body.LastCheck != nil {
		st.Checked = body.LastCheck.Checked
		st.Positive = body.LastCheck.Positive
		st.Consecutive = body.LastCheck.Consecutive
		st.Triggered = body.LastCheck.Triggered
		st.Detections = body.LastCheck.Detections
		st.TopConfidence = body.LastCheck.TopConfidence
	}
	p.set(st)
}

func (p *spatulaProbe) set(st SpatulaStatus) {
	p.mu.Lock()
	p.last = st
	p.mu.Unlock()
}

func (p *spatulaProbe) status() *SpatulaStatus {
	p.mu.Lock()
	defer p.mu.Unlock()
	st := p.last
	return &st
}
