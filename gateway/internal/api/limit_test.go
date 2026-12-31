package api

import (
	"net/http/httptest"
	"net/netip"
	"strconv"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
)

func TestClientAddress(t *testing.T) {
	proxies := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/24")}
	for _, c := range []struct{ remote, forwarded, want string }{
		{"1.2.3.4:5", "", "1.2.3.4"},
		{"1.2.3.4:5", "9.9.9.9", "1.2.3.4"}, // a stranger cannot choose an address
		{"10.0.0.1:5", "9.9.9.9", "9.9.9.9"},
		{"10.0.0.1:5", "6.6.6.6, 9.9.9.9", "9.9.9.9"}, // the left part is invented by the client
		{"10.0.0.1:5", "6.6.6.6, 9.9.9.9, 10.0.0.2", "9.9.9.9"},
		{"10.0.0.1:5", "nonsense", "10.0.0.1"},
		{"[2001:db8:1:2:3:4:5:6]:5", "", "2001:db8:1:2::/64"},
		{"[::ffff:1.2.3.4]:5", "", "1.2.3.4"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remote
		r.Header.Set("X-Forwarded-For", c.forwarded)
		require.Equal(t, c.want, ClientAddress(r, proxies), c)
	}
}

func TestLimiterIsBounded(t *testing.T) {
	l := limiter{clients: map[string]*allowance{}}
	for i := range maxClients + 100 {
		l.allow(strconv.Itoa(i), 1)
	}
	require.Len(t, l.clients, maxClients)
	require.True(t, l.allow("5", 1), "known clients go on")
	require.False(t, l.allow("5", 1))
}

func TestNodeRoutes(t *testing.T) {
	for path, want := range map[string]bool{
		"/cosmos/bank/v1beta1/balances/x":                 true,
		"/cosmos/base/tendermint/v1beta1/blocks/latest":   true,
		"/cosmos/base/tendermint/v1beta1/validatorsets/1": false,
		"/cosmos/tx/v1beta1/txs":                          false,
		"/cosmos/tx/v1beta1/txs/block/1":                  false,
		"/cosmos/base/node/v1beta1/config":                false,
		"/metrics":                                        false,
	} {
		require.Equal(t, want, nodeRoutes.MatchString(path), path)
	}
}

// The alert KeyGuessing needs a zero before the first refused key.
func TestRefusedKeysAreCountedFromZero(t *testing.T) {
	r := prometheus.NewRegistry()
	r.MustRegister(newRequestCounter())
	found, err := r.Gather()
	require.NoError(t, err)
	require.Len(t, found, 1)
	require.Len(t, found[0].Metric, 1)
	require.Zero(t, found[0].Metric[0].GetCounter().GetValue())
	labels := map[string]string{}
	for _, l := range found[0].Metric[0].Label {
		labels[l.GetName()] = l.GetValue()
	}
	require.Equal(t, map[string]string{"route": "refused", "status": "401"}, labels)
}
