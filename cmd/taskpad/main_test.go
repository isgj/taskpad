package main

import (
	"testing"

	"taskpad/internal/httpserver"
)

func TestIsLoopbackAddress(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		address string
		want    bool
	}{
		{name: "IPv4", address: "127.0.0.1:9000", want: true},
		{name: "IPv6", address: "[::1]:9000", want: true},
		{name: "localhost", address: "localhost:9000", want: true},
		{name: "all IPv4 interfaces", address: "0.0.0.0:9000", want: false},
		{name: "all interfaces", address: ":9000", want: false},
		{name: "remote", address: "192.0.2.10:9000", want: false},
		{name: "invalid", address: "localhost", want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if got := httpserver.IsLoopbackAddress(test.address); got != test.want {
				t.Fatalf("IsLoopbackAddress(%q) = %t, want %t", test.address, got, test.want)
			}
		})
	}
}
