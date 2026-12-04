package discovery

import (
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/hashicorp/mdns"
	"github.com/junaidmd0980/swoop/internal/protocol"
)

const serviceName = "_swoop._tcp"

func Advertise(port int, fingerprint string) (shutdown func(), err error) {
	if !isValidFingerprint(fingerprint) {
		return nil, fmt.Errorf("invalid fingerprint: must be 64 hex characters")
	}

	host, err := os.Hostname()
	if err != nil {
		host = "swoop-peer"
	}

	txt := []string{"fp=" + strings.ToLower(fingerprint)}

	service, err := mdns.NewMDNSService(host, serviceName, "", "", port, nil, txt)
	if err != nil {
		return nil, fmt.Errorf("create mDNS service: %w", err)
	}

	server, err := mdns.NewServer(&mdns.Config{Zone: service})
	if err != nil {
		return nil, fmt.Errorf("start mDNS server: %w", err)
	}

	return func() {
		_ = server.Shutdown()
	}, nil
}

func DiscoverPeers(timeout time.Duration) ([]protocol.Peer, error) {
	entriesCh := make(chan *mdns.ServiceEntry, 32)
	seen := make(map[string]struct{})
	var peers []protocol.Peer

	done := make(chan struct{})
	go func() {
		defer close(done)
		for entry := range entriesCh {
			fp, ok := parseFingerprint(entry.InfoFields)
			if !ok {
				continue
			}

			ip := extractEntryIP(entry)
			if ip == "" {
				continue
			}

			key := fmt.Sprintf("%s|%s|%d", fp, ip, entry.Port)
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key] = struct{}{}

			peers = append(peers, protocol.Peer{
				Name:        cleanInstanceName(entry.Name),
				IP:          ip,
				Port:        entry.Port,
				FingerPrint: fp,
			})
		}
	}()

	params := mdns.DefaultParams(serviceName)
	params.Timeout = timeout
	params.Entries = entriesCh

	err := mdns.Query(params)
	close(entriesCh)
	<-done

	if err != nil {
		return nil, fmt.Errorf("mDNS query failed: %w", err)
	}

	return peers, nil
}

func parseFingerprint(txtFields []string) (string, bool) {
	for _, field := range txtFields {
		if val, found := strings.CutPrefix(field, "fp="); found {
			val = strings.ToLower(strings.TrimSpace(val))
			if isValidFingerprint(val) {
				return val, true
			}
		}
	}
	return "", false
}

func isValidFingerprint(fp string) bool {
	if len(fp) != 64 {
		return false
	}
	_, err := hex.DecodeString(fp)
	return err == nil
}

func extractEntryIP(entry *mdns.ServiceEntry) string {
	if entry.AddrV4 != nil {
		return entry.AddrV4.String()
	}
	if entry.AddrV6 != nil {
		return entry.AddrV6.String()
	}
	return ""
}

func cleanInstanceName(fullName string) string {
	suffix := "." + serviceName + ".local."
	name := strings.TrimSuffix(fullName, suffix)
	return strings.TrimSuffix(name, ".")
}
