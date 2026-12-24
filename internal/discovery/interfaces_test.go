package discovery

import (
	"net"
	"testing"
)

func TestFilterMulticastInterfaces(t *testing.T) {
	ifaces := []net.Interface{
		{Index: 1, Name: "lo", Flags: net.FlagUp | net.FlagLoopback | net.FlagMulticast},
		{Index: 2, Name: "eth0", Flags: net.FlagUp | net.FlagMulticast},
		{Index: 3, Name: "tun0", Flags: net.FlagUp | net.FlagMulticast | net.FlagPointToPoint},
		{Index: 4, Name: "wlan0", Flags: net.FlagMulticast},
		{Index: 5, Name: "docker0", Flags: net.FlagUp | net.FlagMulticast},
	}
	got := filterMulticastInterfaces(ifaces)
	if len(got) != 2 || got[0].Name != "eth0" || got[1].Name != "docker0" {
		t.Fatalf("selected = %v", got)
	}
}

func TestAdvertisableHost(t *testing.T) {
	cases := map[string]bool{
		"":            true,
		"0.0.0.0":     true,
		"::":          true,
		"127.0.0.1":   false,
		"localhost":   false,
		"192.168.1.5": true,
	}
	for host, want := range cases {
		if got := AdvertisableHost(host); got != want {
			t.Errorf("AdvertisableHost(%q) = %v, want %v", host, got, want)
		}
	}
}
