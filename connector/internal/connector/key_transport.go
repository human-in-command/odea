package connector

import (
	"context"
	"errors"
	"net"
	"net/http"

	"odea/connector/internal/api"
)

var errNotThisMachine = errors.New("the address is not this machine")

var (
	lookupDialedHost = net.DefaultResolver.LookupIPAddr
	dialResolved     = (&net.Dialer{}).DialContext
)

// Over plain http the key leaves in clear: no proxy, and every address of the name must be a
// loopback one, dialed as resolved here so that a second resolution cannot redirect it (#3393).
func loopbackOnlyTransport() *http.Transport {
	transport := api.Transport.Clone()
	transport.Proxy = nil
	transport.DialTLSContext = nil
	transport.DisableKeepAlives = true
	return transport
}

func dialLoopbackOnly(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, errNotThisMachine
	}
	found, err := lookupDialedHost(ctx, host)
	if err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, errNotThisMachine
	}
	for _, candidate := range found {
		if !candidate.IP.IsLoopback() {
			return nil, errNotThisMachine
		}
	}
	var conn net.Conn
	for _, candidate := range found {
		if conn, err = dialResolved(ctx, network, net.JoinHostPort(candidate.String(), port)); err == nil {
			return conn, nil
		}
	}
	return nil, err
}
