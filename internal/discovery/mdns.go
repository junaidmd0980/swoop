package discovery

import (
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/hashicorp/mdns"
	"github.com/junaidmd0980/swoop/internal/protocol"
)

const serviceName = "_swoop._tcp"

var skipNames = []string{
	"vethernet", "virtualbox", "vmware", "wsl", "docker", "hyper-v",
	"bluetooth", "tailscale", "zerotier", "veth", "tun", "tap",
}

func ipv4sOf(ifc *net.Interface) []net.IP {
	addrs, err := ifc.Addrs()
	if err != nil {
		return nil
	}
	var ips []net.IP
	for _, a := range addrs {
		ipn, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		ip := ipn.IP.To4()
		if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
			continue
		}
		ips = append(ips, ip)
	}
	return ips
}

func usableInterfaces() []*net.Interface {
	all, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []*net.Interface
	for i := range all {
		ifc := all[i]
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 || ifc.Flags&net.FlagMulticast == 0 {
			continue
		}
		name := strings.ToLower(ifc.Name)
		skip := false
		for _, s := range skipNames {
			if strings.Contains(name, s) {
				skip = true
				break
			}
		}
		if skip || len(ipv4sOf(&ifc)) == 0 {
			continue
		}
		out = append(out, &ifc)
	}
	return out
}

func Advertise(name string, port int, fingerprint string) (shutdown func(), err error) {
	if !isValidFingerprint(fingerprint) {
		return nil, fmt.Errorf("invalid fingerprint: must be 64 hex characters")
	}

	host, err := os.Hostname()
	if err != nil || host == "" {
		host = "swoop-peer"
	}
	if strings.TrimSpace(name) == "" {
		name = host
	}
	txt := []string{"fp=" + strings.ToLower(fingerprint), "name=" + name}

	ifaces := usableInterfaces()
	if len(ifaces) == 0 {
		return nil, fmt.Errorf("no usable network interface found (is Wi-Fi/Ethernet connected?)")
	}

	var servers []*mdns.Server
	var lastErr error
	for _, ifc := range ifaces {
		ips := ipv4sOf(ifc)
		service, err := mdns.NewMDNSService(host, serviceName, "", host+".", port, ips, txt)
		if err != nil {
			lastErr = err
			continue
		}
		server, err := mdns.NewServer(&mdns.Config{Zone: service, Iface: ifc})
		if err != nil {
			lastErr = err
			continue
		}
		servers = append(servers, server)
	}
	if len(servers) == 0 {
		return nil, fmt.Errorf("start mDNS server: %w", lastErr)
	}

	return func() {
		for _, s := range servers {
			_ = s.Shutdown()
		}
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
			name := parseName(entry.InfoFields)
			if name == "" {
				name = cleanInstanceName(entry.Name)
			}
			peers = append(peers, protocol.Peer{
				Name:        name,
				IP:          ip,
				Port:        entry.Port,
				FingerPrint: fp,
			})
		}
	}()

	ifaces := usableInterfaces()
	if len(ifaces) == 0 {
		ifaces = []*net.Interface{nil}
	}

	errCh := make(chan error, len(ifaces))
	var wg sync.WaitGroup
	for _, ifc := range ifaces {
		wg.Add(1)
		go func(ifc *net.Interface) {
			defer wg.Done()
			params := mdns.DefaultParams(serviceName)
			params.Timeout = timeout
			params.Entries = entriesCh
			params.Interface = ifc
			params.DisableIPv6 = true
			params.WantUnicastResponse = true
			if err := mdns.Query(params); err != nil {
				errCh <- err
			}
		}(ifc)
	}
	wg.Wait()
	close(entriesCh)
	<-done
	close(errCh)

	if len(peers) == 0 && len(errCh) == len(ifaces) {
		return nil, fmt.Errorf("mDNS query failed: %w", <-errCh)
	}
	return peers, nil
}

func extractEntryIP(entry *mdns.ServiceEntry) string {
	if ip := entry.AddrV4; ip != nil && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() {
		return ip.String()
	}
	if ip := entry.AddrV6; ip != nil && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() {
		return ip.String()
	}
	return ""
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

func cleanInstanceName(fullName string) string {
	suffix := "." + serviceName + ".local."
	name := strings.TrimSuffix(fullName, suffix)
	return strings.TrimSuffix(name, ".")
}

func LocalIPv4s() []net.IP {
	var all []net.IP
	for _, ifc := range usableInterfaces() {
		all = append(all, ipv4sOf(ifc)...)
	}
	return all
}

func parseName(txt []string) string {
	for _, f := range txt {
		if v, ok := strings.CutPrefix(f, "name="); ok {
			if v = strings.TrimSpace(v); v != "" {
				return v
			}
		}
	}
	return ""
}

func Adapters() []string {
	var out []string
	for _, ifc := range usableInterfaces() {
		for _, ip := range ipv4sOf(ifc) {
			out = append(out, fmt.Sprintf("%s (%s)", ifc.Name, ip))
		}
	}
	return out
}
