package main

import "testing"

func TestSelectLANNetworkInfoPrefersOutboundAndListsOthers(t *testing.T) {
	candidates := []NetworkInterfaceIP{
		{Name: "vEthernet (WSL)", IP: "172.24.16.1"},
		{Name: "Wi-Fi", IP: "192.168.1.42"},
		{Name: "Ethernet", IP: "192.168.1.50"},
		{Name: "Loopback", IP: "127.0.0.1"},
		{Name: "APIPA", IP: "169.254.10.20"},
		{Name: "Wi-Fi duplicate", IP: "192.168.1.42"},
	}

	info := selectLANNetworkInfo("192.168.1.42", candidates)
	if info.PrimaryIP != "192.168.1.42" {
		t.Fatalf("PrimaryIP = %q, want 192.168.1.42", info.PrimaryIP)
	}
	if len(info.Others) != 2 {
		t.Fatalf("len(Others) = %d, want 2: %+v", len(info.Others), info.Others)
	}
	if info.Others[0].Name != "Ethernet" || info.Others[0].IP != "192.168.1.50" {
		t.Fatalf("Others[0] = %+v, want Ethernet 192.168.1.50", info.Others[0])
	}
	if info.Others[1].Name != "vEthernet (WSL)" || info.Others[1].IP != "172.24.16.1" {
		t.Fatalf("Others[1] = %+v, want vEthernet (WSL) 172.24.16.1", info.Others[1])
	}
}

func TestSelectLANNetworkInfoFallsBackToPrivateIP(t *testing.T) {
	candidates := []NetworkInterfaceIP{
		{Name: "Public", IP: "203.0.113.5"},
		{Name: "Wi-Fi", IP: "192.168.0.15"},
	}

	info := selectLANNetworkInfo("", candidates)
	if info.PrimaryIP != "192.168.0.15" {
		t.Fatalf("PrimaryIP = %q, want 192.168.0.15", info.PrimaryIP)
	}
	if len(info.Others) != 1 || info.Others[0].IP != "203.0.113.5" {
		t.Fatalf("Others = %+v, want Public 203.0.113.5", info.Others)
	}
}

func TestSelectLANNetworkInfoEmpty(t *testing.T) {
	info := selectLANNetworkInfo("", []NetworkInterfaceIP{
		{Name: "Loopback", IP: "127.0.0.1"},
		{Name: "APIPA", IP: "169.254.1.2"},
	})
	if info.PrimaryIP != "" || len(info.Others) != 0 {
		t.Fatalf("expected empty network info, got %+v", info)
	}
}
