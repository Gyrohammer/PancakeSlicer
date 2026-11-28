package main

import (
	"encoding/json"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	discoveryQuery       = "PANCAKESLICER/1 DISCOVER"
	discoveryService     = "pancakeslicer"
	discoveryProtocol    = 1
	discoveryDefaultPort = 8781
	discoveryReplyEvery  = 500 * time.Millisecond
	discoveryMaxPacket   = 512
)

type DiscoveryDocument struct {
	Service   string `json:"service"`
	Protocol  int    `json:"protocol"`
	Version   string `json:"version"`
	Name      string `json:"name"`
	URL       string `json:"url"`
	Port      int    `json:"port"`
	Library   int    `json:"library_schema"`
	Workspace int    `json:"workspace_schema"`
	AboutURL  string `json:"about_url"`
}

func discoveryName() string {
	if name, err := os.Hostname(); err == nil && name != "" {
		return name
	}
	return "pancakeslicer"
}

func discoveryDocument(c Config, base string, port int) DiscoveryDocument {
	_, version := buildVersion()
	base = strings.TrimRight(base, "/")
	if port == 0 {
		if u, err := url.Parse(base); err == nil {
			if n, err := strconv.Atoi(u.Port()); err == nil {
				port = n
			}
		}
	}
	return DiscoveryDocument{
		Service:   discoveryService,
		Protocol:  discoveryProtocol,
		Version:   version,
		Name:      discoveryName(),
		URL:       base,
		Port:      port,
		Library:   schemas.Library,
		Workspace: schemas.Workspace,
		AboutURL:  base + "/api/about",
	}
}

func requestBaseURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if forwarded := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0]); forwarded == "https" || forwarded == "http" {
		scheme = forwarded
	}
	host := r.Host
	if host == "" {
		host = "127.0.0.1"
	}
	return scheme + "://" + host
}

func listenLoopback(listen string) bool {
	host, _, err := net.SplitHostPort(listen)
	if err != nil {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	return ip.Unmap().IsLoopback()
}

func listenPort(listen string) int {
	if _, port, err := net.SplitHostPort(listen); err == nil {
		if n, err := strconv.Atoi(port); err == nil {
			return n
		}
	}
	return 8780
}

func discoveryAllowed(addr netip.Addr) bool {
	addr = addr.Unmap()
	if addr.IsLoopback() {
		return true
	}
	for _, prefix := range lanPrefixes {
		if netip.MustParsePrefix(prefix).Contains(addr) {
			return true
		}
	}
	return false
}

type discoveryResponder struct {
	cfg       Config
	conn      *net.UDPConn
	mu        sync.Mutex
	replied   map[string]time.Time
	closed    bool
	done      chan struct{}
	closeOnce sync.Once
}

func startDiscovery(c Config) *discoveryResponder {
	port := c.DiscoveryPort
	if port <= 0 {
		return nil
	}
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: port})
	if err != nil {
		log.Printf("discovery: %v (clients must enter the server address by hand)", err)
		return nil
	}
	d := &discoveryResponder{cfg: c, conn: conn, replied: map[string]time.Time{}, done: make(chan struct{})}
	go d.serve()
	log.Printf("discovery: answering %q broadcasts on UDP %d", discoveryQuery, port)
	return d
}

func (d *discoveryResponder) serve() {
	defer close(d.done)
	buf := make([]byte, discoveryMaxPacket)
	for {
		n, from, err := d.conn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		if from == nil || !strings.EqualFold(strings.TrimSpace(string(buf[:n])), discoveryQuery) {
			continue
		}
		ip, ok := netip.AddrFromSlice(from.IP)
		if !ok || !discoveryAllowed(ip) {
			continue
		}
		if listenLoopback(d.cfg.Listen) && !ip.Unmap().IsLoopback() {
			continue
		}
		if !d.allow(from.IP.String()) {
			continue
		}
		reply, err := json.Marshal(d.document(from))
		if err != nil {
			continue
		}
		d.conn.WriteToUDP(reply, from)
	}
}

func (d *discoveryResponder) allow(source string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return false
	}
	now := time.Now()
	if last, ok := d.replied[source]; ok && now.Sub(last) < discoveryReplyEvery {
		return false
	}
	if len(d.replied) > 256 {
		for key, at := range d.replied {
			if now.Sub(at) > time.Minute {
				delete(d.replied, key)
			}
		}
	}
	d.replied[source] = now
	return true
}

func (d *discoveryResponder) document(from *net.UDPAddr) DiscoveryDocument {
	port := listenPort(d.cfg.Listen)
	base := strings.TrimRight(d.cfg.PublicURL, "/")
	if base == "" {
		ip := egressIP(from)
		if ip == "" {
			ip = "127.0.0.1"
		}
		base = "http://" + net.JoinHostPort(ip, strconv.Itoa(port))
	}
	return discoveryDocument(d.cfg, base, port)
}

func egressIP(remote *net.UDPAddr) string {
	conn, err := net.DialUDP("udp4", nil, remote)
	if err != nil {
		return ""
	}
	defer conn.Close()
	if local, ok := conn.LocalAddr().(*net.UDPAddr); ok {
		return local.IP.String()
	}
	return ""
}

func (d *discoveryResponder) Close() {
	d.closeOnce.Do(func() {
		d.mu.Lock()
		d.closed = true
		d.mu.Unlock()
		d.conn.Close()
		<-d.done
	})
}
