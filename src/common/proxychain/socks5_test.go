package proxychain

import (
	"strings"
	"testing"
)

func TestNewSOCKS5ChainValidatesHops(t *testing.T) {
	tests := []struct {
		name    string
		hops    []Hop
		wantErr bool
	}{
		{
			name: "single hop",
			hops: []Hop{{Address: "proxy.example:1080"}},
		},
		{
			name: "multiple authenticated hops",
			hops: []Hop{
				{Address: "first.example:1080", Username: "first", Password: "secret"},
				{Address: "second.example:1081", Username: "second", Password: "secret"},
			},
		},
		{name: "empty chain", wantErr: true},
		{name: "invalid address", hops: []Hop{{Address: "proxy.example"}}, wantErr: true},
		{name: "invalid port", hops: []Hop{{Address: "proxy.example:0"}}, wantErr: true},
		{name: "partial credentials", hops: []Hop{{Address: "proxy.example:1080", Username: "user"}}, wantErr: true},
		{name: "oversized credentials", hops: []Hop{{Address: "proxy.example:1080", Username: strings.Repeat("u", 256), Password: "secret"}}, wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dialer, err := NewSOCKS5Chain(test.hops)
			if (err != nil) != test.wantErr {
				t.Fatalf("NewSOCKS5Chain() error = %v, wantErr %t", err, test.wantErr)
			}
			if err == nil && dialer == nil {
				t.Fatal("NewSOCKS5Chain() returned a nil dialer")
			}
		})
	}
}
