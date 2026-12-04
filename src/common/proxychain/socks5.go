package proxychain

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"

	"golang.org/x/net/proxy"
)

type Hop struct {
	Address  string
	Username string
	Password string
}

type chainContextKey struct{}

func WithName(ctx context.Context, name string) context.Context {
	if ctx == nil || strings.TrimSpace(name) == "" {
		return ctx
	}
	return context.WithValue(ctx, chainContextKey{}, strings.TrimSpace(name))
}

func NameFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	name, _ := ctx.Value(chainContextKey{}).(string)
	return name
}

func NewSOCKS5Chain(hops []Hop) (proxy.ContextDialer, error) {
	if len(hops) == 0 {
		return nil, fmt.Errorf("SOCKS5 proxy chain must contain at least one hop")
	}

	var forward proxy.Dialer
	for index, hop := range hops {
		address := strings.TrimSpace(hop.Address)
		if err := validateAddress(address); err != nil {
			return nil, fmt.Errorf("SOCKS5 proxy chain hop %d: %w", index+1, err)
		}
		if (hop.Username == "") != (hop.Password == "") {
			return nil, fmt.Errorf("SOCKS5 proxy chain hop %d requires both username and password", index+1)
		}
		var auth *proxy.Auth
		if hop.Username != "" {
			if len(hop.Username) > 255 || len(hop.Password) > 255 {
				return nil, fmt.Errorf("SOCKS5 proxy chain hop %d credentials exceed 255 bytes", index+1)
			}
			auth = &proxy.Auth{User: hop.Username, Password: hop.Password}
		}
		dialer, err := proxy.SOCKS5("tcp", address, auth, forward)
		if err != nil {
			return nil, fmt.Errorf("create SOCKS5 proxy chain hop %d: %w", index+1, err)
		}
		forward = dialer
	}
	contextDialer, ok := forward.(proxy.ContextDialer)
	if !ok {
		return nil, fmt.Errorf("SOCKS5 proxy chain does not support context-aware dialing")
	}
	return contextDialer, nil
}

func validateAddress(address string) error {
	if address == "" || strings.ContainsAny(address, " \t\r\n/@?#") {
		return fmt.Errorf("address must be a host:port pair")
	}
	host, portText, err := net.SplitHostPort(address)
	if err != nil || host == "" {
		return fmt.Errorf("address must be a host:port pair")
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("port must be between 1 and 65535")
	}
	return nil
}
