package polar

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

func TestBuiltinOriginsAndHandshakeTimeout(t *testing.T) {
	for env, host := range map[Environment]string{EnvironmentProduction: "api.polar.sh", EnvironmentSandbox: "sandbox-api.polar.sh"} {
		t.Run(host, func(t *testing.T) {
			c, err := NewClient("test-token", WithEnvironment(env), WithConnectTimeout(50*time.Millisecond), WithTimeout(5*time.Second))
			if err != nil {
				t.Fatal(err)
			}
			if c.baseURL.String() != "https://"+host || c.transport.TLSHandshakeTimeout != 50*time.Millisecond {
				t.Fatal("unexpected origin or handshake budget")
			}
			client, server := net.Pipe()
			defer server.Close()
			c.transport.Proxy = nil
			dialed := make(chan string, 1)
			c.transport.DialContext = func(_ context.Context, _, addr string) (net.Conn, error) { dialed <- addr; return client, nil }
			// The peer never replies to the TLS client hello.
			start := time.Now()
			_, err = c.CreateCheckoutSession(t.Context(), NewSingleProductCheckoutRequest("p"))
			if !errors.Is(err, ErrTransport) || time.Since(start) >= 4*time.Second {
				t.Fatalf("expected handshake timeout before total deadline, got %v", err)
			}
			select {
			case addr := <-dialed:
				if addr != host+":443" {
					t.Fatal(addr)
				}
			default:
				t.Fatal("missing dial")
			}
		})
	}
}
