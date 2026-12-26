package mqtt

import (
	"net"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestDefaultDial verifies that a service without a custom dial function connects
// directly, or through the proxy of the all_proxy variable. The proxy of the test does
// not exist. Its address in the error shows that it was used.
func TestDefaultDial(t *testing.T) {
	for _, name := range []string{"ALL_PROXY", "all_proxy", "NO_PROXY", "no_proxy"} {
		t.Setenv(name, "")
	}

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	t.Cleanup(func() { _ = listener.Close() })

	conn, err := defaultDial()(t.Context(), "tcp", listener.Addr().String())
	require.NoError(t, err)
	require.NoError(t, conn.Close())

	t.Setenv("ALL_PROXY", "socks5://127.0.0.1:1")
	t.Setenv("all_proxy", "socks5://127.0.0.1:1")

	_, err = defaultDial()(t.Context(), "tcp", "broker.example.invalid:1883")
	require.ErrorContains(t, err, "127.0.0.1:1->broker.example.invalid:1883")
}
