package main

import (
	"net"
	"sort"
)

// NetworkInterfaceIP associates a network adapter name with an active IPv4 address.
type NetworkInterfaceIP struct {
	Name string
	IP   string
}

// LANNetworkInfo describes the primary detected LAN IPv4 address and any secondary active IPv4 adapters.
type LANNetworkInfo struct {
	PrimaryIP string
	Others    []NetworkInterfaceIP
}

// DetectLANNetworkInfo inspects the OS routing table and active network interfaces
// to identify the primary LAN IPv4 address and any additional active IPv4 addresses.
func DetectLANNetworkInfo() LANNetworkInfo {
	outbound := detectOutboundIPv4()
	candidates := collectActiveIPv4Interfaces()
	return selectLANNetworkInfo(outbound, candidates)
}

func detectOutboundIPv4() string {
	conn, err := net.Dial("udp4", "1.1.1.1:80")
	if err != nil {
		return ""
	}
	defer func() { _ = conn.Close() }()

	udpAddr, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok || udpAddr.IP == nil {
		return ""
	}
	ip4 := udpAddr.IP.To4()
	if !isUsableLANIPv4(ip4) {
		return ""
	}
	return ip4.String()
}

func collectActiveIPv4Interfaces() []NetworkInterfaceIP {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}

	var result []NetworkInterfaceIP
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, addrErr := iface.Addrs()
		if addrErr != nil {
			continue
		}
		for _, addr := range addrs {
			ip := extractIPv4(addr)
			if !isUsableLANIPv4(ip) {
				continue
			}
			result = append(result, NetworkInterfaceIP{
				Name: iface.Name,
				IP:   ip.String(),
			})
		}
	}
	return result
}

func extractIPv4(addr net.Addr) net.IP {
	switch v := addr.(type) {
	case *net.IPNet:
		return v.IP.To4()
	case *net.IPAddr:
		return v.IP.To4()
	default:
		return nil
	}
}

func isUsableLANIPv4(ip net.IP) bool {
	if ip == nil {
		return false
	}
	ip4 := ip.To4()
	if ip4 == nil {
		return false
	}
	if ip4.IsLoopback() || ip4.IsLinkLocalUnicast() || ip4.IsLinkLocalMulticast() || ip4.IsUnspecified() {
		return false
	}
	return true
}

func selectLANNetworkInfo(outboundIP string, candidates []NetworkInterfaceIP) LANNetworkInfo {
	seen := make(map[string]struct{}, len(candidates))
	unique := make([]NetworkInterfaceIP, 0, len(candidates))
	for _, c := range candidates {
		ip := net.ParseIP(c.IP)
		if !isUsableLANIPv4(ip) {
			continue
		}
		ipStr := ip.To4().String()
		if _, dup := seen[ipStr]; dup {
			continue
		}
		seen[ipStr] = struct{}{}
		unique = append(unique, NetworkInterfaceIP{
			Name: c.Name,
			IP:   ipStr,
		})
	}

	primary := ""
	if ip := net.ParseIP(outboundIP); isUsableLANIPv4(ip) {
		primary = ip.To4().String()
	}

	if primary == "" {
		// Prefer private RFC1918 IPv4 address if OS default route was unavailable.
		for _, c := range unique {
			if ip := net.ParseIP(c.IP); ip != nil && ip.IsPrivate() {
				primary = c.IP
				break
			}
		}
	}
	if primary == "" && len(unique) > 0 {
		primary = unique[0].IP
	}

	var others []NetworkInterfaceIP
	for _, c := range unique {
		if c.IP == primary {
			continue
		}
		others = append(others, c)
	}
	sort.Slice(others, func(i, j int) bool {
		if others[i].Name != others[j].Name {
			return others[i].Name < others[j].Name
		}
		return others[i].IP < others[j].IP
	})

	return LANNetworkInfo{
		PrimaryIP: primary,
		Others:    others,
	}
}
