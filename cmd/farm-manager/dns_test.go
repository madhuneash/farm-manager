package main

import (
	"reflect"
	"testing"
)

func TestDNSServers(t *testing.T) {
	got := dnsServers(" 192.168.1.1, fe80::1%wlan0 ,bad, 1.1.1.1")
	want := []string{"192.168.1.1:53", "[fe80::1%wlan0]:53", "1.1.1.1:53", "8.8.8.8:53"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := dnsServers(""); !reflect.DeepEqual(got, []string{"1.1.1.1:53", "8.8.8.8:53"}) {
		t.Errorf("no phone servers: %v", got)
	}
}
