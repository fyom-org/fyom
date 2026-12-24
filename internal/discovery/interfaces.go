package discovery

import (
	"fmt"
	"net"
	"strings"
)

// AdvertisableHost reports whether a configured HTTP listen host can
// serve LAN clients. Loopback-only listeners must not advertise an
// address that other devices cannot reach.
func AdvertisableHost(host string) bool {
	host = strings.TrimSpace(host)
	if host == "" {
		return true
	}
	host = strings.TrimPrefix(host, "[")
	host = strings.TrimSuffix(host, "]")
	if ip := net.ParseIP(host); ip != nil {
		return !ip.IsLoopback()
	}
	return !strings.EqualFold(host, "localhost")
}

// interfacesForHost returns interfaces suitable for LAN discovery.
// Point-to-point interfaces are excluded so VPN and tunnel addresses
// are not announced as local servers. When host is a concrete IP, only
// the interface holding that address is returned.
func interfacesForHost(host string) ([]net.Interface, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, fmt.Errorf("list network interfaces: %w", err)
	}
	return filterInterfaces(ifaces, host), nil
}

func filterMulticastInterfaces(ifaces []net.Interface) []net.Interface {
	return filterInterfaces(ifaces, "")
}

func filterInterfaces(ifaces []net.Interface, host string) []net.Interface {
	want := net.ParseIP(strings.Trim(strings.TrimSpace(host), "[]"))
	selected := make([]net.Interface, 0, len(ifaces))
	for _, iface := range ifaces {
		flags := iface.Flags
		if flags&net.FlagUp == 0 || flags&net.FlagMulticast == 0 {
			continue
		}
		if flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
			continue
		}
		if want != nil && !want.IsUnspecified() && !interfaceHasIP(iface, want) {
			continue
		}
		selected = append(selected, iface)
	}
	return selected
}

func interfaceHasIP(iface net.Interface, want net.IP) bool {
	addrs, err := iface.Addrs()
	if err != nil {
		return false
	}
	for _, addr := range addrs {
		ipNet, ok := addr.(*net.IPNet)
		if ok && ipNet.IP.Equal(want) {
			return true
		}
	}
	return false
}
