package webhooks

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"syscall"
	"time"
)

// ErrAddress is a target the sender will not connect to. The message says
// which rule refused it and is safe to store in the delivery log.
var ErrAddress = errors.New("webhooks: address not allowed")

func refused(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrAddress, fmt.Sprintf(format, args...))
}

// Guard decides where the sender may connect. The server must be able to call
// a deploy hook on the public internet and nothing else: not itself, not its
// database, not its neighbors on a private network, not a cloud metadata
// endpoint. A target is written by a tenant's administrator, who is not the
// operator of the network the server runs in.
//
// The zero value is the production rule. AllowPrivate is for local development
// only: it admits every address and plain http.
type Guard struct {
	AllowPrivate bool
}

// blocked are the ranges that are never a public destination, beyond what
// netip's own classification (loopback, private, link-local, multicast,
// unspecified) already covers.
var blocked = []struct {
	prefix netip.Prefix
	why    string
}{
	{netip.MustParsePrefix("0.0.0.0/8"), "this network"},
	{netip.MustParsePrefix("100.64.0.0/10"), "carrier-grade NAT"},
	{netip.MustParsePrefix("192.0.0.0/24"), "IETF protocol assignments"},
	{netip.MustParsePrefix("192.0.2.0/24"), "documentation"},
	{netip.MustParsePrefix("192.88.99.0/24"), "6to4 relay"},
	{netip.MustParsePrefix("198.18.0.0/15"), "benchmarking"},
	{netip.MustParsePrefix("198.51.100.0/24"), "documentation"},
	{netip.MustParsePrefix("203.0.113.0/24"), "documentation"},
	{netip.MustParsePrefix("240.0.0.0/4"), "reserved"},
	{netip.MustParsePrefix("64:ff9b:1::/48"), "local-use NAT64"},
	{netip.MustParsePrefix("100::/64"), "discard"},
	{netip.MustParsePrefix("2001::/23"), "IETF protocol assignments"}, // Teredo, ORCHID, benchmarking
	{netip.MustParsePrefix("2001:db8::/32"), "documentation"},
	{netip.MustParsePrefix("3fff::/20"), "documentation"},
	{netip.MustParsePrefix("5f00::/16"), "segment routing"},
}

// The IPv6 forms that carry an IPv4 address inside them. A name can resolve to
// one of these to reach the IPv4 address through a translator or a tunnel, so
// the address inside is checked as well.
var (
	nat64  = netip.MustParsePrefix("64:ff9b::/96") // last 32 bits
	sixTo4 = netip.MustParsePrefix("2002::/16")    // bits 16 to 48
)

// CheckIP reports why ip is not a public destination, or nil.
func (g Guard) CheckIP(ip netip.Addr) error {
	if g.AllowPrivate {
		return nil
	}
	if why := notPublic(ip); why != "" {
		return refused("%s", why)
	}
	return nil
}

// notPublic names the rule that keeps ip from being a public destination, or
// returns "".
func notPublic(ip netip.Addr) string {
	if !ip.IsValid() {
		return "not an address"
	}
	// ::ffff:10.0.0.1 is 10.0.0.1.
	ip = ip.Unmap().WithZone("")
	switch {
	case ip.IsUnspecified():
		return "unspecified address"
	case ip.IsLoopback():
		return "loopback address"
	case ip.IsLinkLocalUnicast():
		return "link-local address" // 169.254.0.0/16 holds the cloud metadata endpoints
	case ip.IsPrivate():
		return "private address" // 10/8, 172.16/12, 192.168/16, fc00::/7
	case ip.IsMulticast():
		return "multicast address"
	}
	for _, b := range blocked {
		if b.prefix.Contains(ip) {
			return b.why + " address"
		}
	}
	if !ip.Is6() {
		return ""
	}
	raw := ip.As16()
	var inner netip.Addr
	switch {
	case nat64.Contains(ip):
		inner = netip.AddrFrom4([4]byte(raw[12:16]))
	case sixTo4.Contains(ip):
		inner = netip.AddrFrom4([4]byte(raw[2:6]))
	}
	if inner.IsValid() {
		if why := notPublic(inner); why != "" {
			return "IPv6 address that carries an IPv4 " + why
		}
	}
	// Anything left outside 2000::/3 is not global unicast today.
	if raw[0]&0xe0 != 0x20 && !nat64.Contains(ip) {
		return "not a global unicast address"
	}
	return ""
}

// CheckURL is the part of the rule that needs no network: the scheme, no
// credentials, and, for a host written as an address, the address. A host
// written as a name is checked when it is connected to, because a name can
// resolve differently every time it is asked.
func (g Guard) CheckURL(u *url.URL) error {
	switch {
	case u.Scheme == "https":
	case u.Scheme == "http" && g.AllowPrivate:
	default:
		return refused("the url must be https")
	}
	if u.User != nil {
		return refused("the url carries credentials")
	}
	host := u.Hostname()
	if host == "" {
		return refused("the url has no host")
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		return g.CheckIP(ip)
	}
	return nil
}

// control runs for every connection the dialer makes, after the name was
// resolved and before the socket connects, with the address this one
// connection goes to. That is what makes the rule hold against a name that
// answers a public address when asked first and a private one afterwards:
// there is no first answer here, only the address being connected to.
func (g Guard) control(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return refused("not an address")
	}
	return g.CheckIP(ap.Addr())
}

// Transport limits. A target cannot make the sender wait or read without end.
const (
	dialTimeout       = 5 * time.Second
	tlsTimeout        = 5 * time.Second
	headerTimeout     = 8 * time.Second
	maxResponseHeader = 16 << 10
)

// Transport is the only way the sender reaches the network. No proxy is used,
// on purpose: with a proxy the connection goes to the proxy, and the address
// rule would be judging the wrong host. roots is nil outside tests.
func (g Guard) Transport(roots *x509.CertPool) *http.Transport {
	dialer := &net.Dialer{Timeout: dialTimeout, KeepAlive: 30 * time.Second, Control: g.control}
	return &http.Transport{
		Proxy:                  nil,
		DialContext:            dialer.DialContext,
		TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots},
		TLSHandshakeTimeout:    tlsTimeout,
		ResponseHeaderTimeout:  headerTimeout,
		MaxResponseHeaderBytes: maxResponseHeader,
		MaxIdleConns:           16,
		MaxIdleConnsPerHost:    2,
		IdleConnTimeout:        30 * time.Second,
		ForceAttemptHTTP2:      true,
	}
}

// guardedSender checks the request's URL, then sends through the guarded
// transport.
type guardedSender struct {
	guard Guard
	next  *HTTPSender
}

// NewGuardedSender is the Sender a server runs with.
func NewGuardedSender(g Guard, timeout time.Duration) Sender {
	return guardedSender{guard: g, next: NewHTTPSender(g.Transport(nil), timeout)}
}

// Send implements Sender.
func (s guardedSender) Send(req *http.Request) (int, error) {
	if err := s.guard.CheckURL(req.URL); err != nil {
		return 0, err
	}
	return s.next.Send(req)
}
