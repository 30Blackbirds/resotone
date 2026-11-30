package webhooks

import (
	"context"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
)

// One row per rule, at both ends of each range where it has ends.
func TestGuardRefusesEveryNonPublicRange(t *testing.T) {
	cases := []struct{ ip, why string }{
		// loopback
		{"127.0.0.1", "loopback"},
		{"127.255.255.254", "loopback"},
		{"::1", "loopback"},
		// unspecified, and "this network"
		{"0.0.0.0", "unspecified"},
		{"::", "unspecified"},
		{"0.1.2.3", "this network"},
		// private
		{"10.0.0.1", "private"},
		{"10.255.255.255", "private"},
		{"172.16.0.1", "private"},
		{"172.31.255.255", "private"},
		{"192.168.0.1", "private"},
		{"192.168.255.255", "private"},
		{"fc00::1", "private"},
		{"fd12:3456:789a::1", "private"},
		// link-local, which holds the cloud metadata endpoints
		{"169.254.0.1", "link-local"},
		{"169.254.169.254", "link-local"},
		{"169.254.170.2", "link-local"},
		{"fe80::1", "link-local"},
		{"febf::1", "link-local"},
		{"fd00:ec2::254", "private"}, // the IPv6 metadata endpoint
		// carrier-grade NAT, also used for cloud-internal services
		{"100.64.0.1", "carrier-grade NAT"},
		{"100.127.255.255", "carrier-grade NAT"},
		{"100.100.100.200", "carrier-grade NAT"},
		// multicast and broadcast
		{"224.0.0.1", "multicast"},
		{"239.255.255.255", "multicast"},
		{"ff02::1", "multicast"},
		{"ff0e::1", "multicast"},
		{"255.255.255.255", "reserved"},
		// reserved, documentation, benchmarking
		{"240.0.0.1", "reserved"},
		{"192.0.0.1", "IETF protocol"},
		{"192.0.2.1", "documentation"},
		{"198.51.100.1", "documentation"},
		{"203.0.113.1", "documentation"},
		{"198.18.0.1", "benchmarking"},
		{"198.19.255.255", "benchmarking"},
		{"192.88.99.1", "6to4 relay"},
		{"2001:db8::1", "documentation"},
		{"2001::1", "IETF protocol"},
		{"100::1", "discard"},
		// IPv4 inside IPv6
		{"::ffff:127.0.0.1", "loopback"},
		{"::ffff:10.0.0.1", "private"},
		{"::ffff:169.254.169.254", "link-local"},
		{"64:ff9b::7f00:1", "carries an IPv4 loopback"},
		{"64:ff9b::a9fe:a9fe", "carries an IPv4 link-local"},
		{"64:ff9b::a00:1", "carries an IPv4 private"},
		{"64:ff9b:1::1", "local-use NAT64"},
		{"2002:7f00:1::1", "carries an IPv4 loopback"},
		{"2002:a00:1::1", "carries an IPv4 private"},
		{"2002:c0a8:101::1", "carries an IPv4 private"},
		// everything else that is not global unicast
		{"::2", "not a global unicast"},
		{"4000::1", "not a global unicast"},
		{"fec0::1", "not a global unicast"},
		// a zone does not make a link-local address something else
		{"fe80::1%eth0", "link-local"},
	}
	g := Guard{}
	for _, c := range cases {
		err := g.CheckIP(netip.MustParseAddr(c.ip))
		if !errors.Is(err, ErrAddress) || !strings.Contains(err.Error(), c.why) {
			t.Errorf("%s: %v; want a refusal that says %q", c.ip, err, c.why)
		}
	}
	if err := g.CheckIP(netip.Addr{}); !errors.Is(err, ErrAddress) {
		t.Errorf("the zero address: %v", err)
	}
	// Positive control in the same run: public addresses pass, including the
	// neighbors of the refused ranges and public IPv4 inside IPv6.
	for _, ip := range []string{
		"1.1.1.1", "8.8.8.8", "9.255.255.255", "11.0.0.1", "172.15.255.255", "172.32.0.1", "192.167.255.255",
		"192.169.0.1", "100.63.255.255", "100.128.0.1", "169.253.255.255", "169.255.0.1", "126.255.255.255",
		"128.0.0.1", "198.17.255.255", "198.20.0.1", "223.255.255.255",
		"2606:4700:4700::1111", "2a00:1450:4001::1", "2001:200::1", "::ffff:8.8.8.8", "64:ff9b::808:808", "2002:808:808::1",
	} {
		if err := g.CheckIP(netip.MustParseAddr(ip)); err != nil {
			t.Errorf("%s was refused: %v", ip, err)
		}
	}
	// The development setting admits all of it.
	for _, c := range cases {
		if err := (Guard{AllowPrivate: true}).CheckIP(netip.MustParseAddr(c.ip)); err != nil {
			t.Errorf("AllowPrivate still refuses %s: %v", c.ip, err)
		}
	}
}

func TestGuardCheckURL(t *testing.T) {
	refusedURLs := map[string]string{
		"http://hooks.example.org/x":          "must be https",
		"ftp://hooks.example.org/x":           "must be https",
		"file:///etc/passwd":                  "must be https",
		"gopher://hooks.example.org/":         "must be https",
		"https://user:pw@hooks.example.org/x": "credentials",
		"https://user@hooks.example.org/x":    "credentials",
		"https:///x":                          "no host",
		"https://127.0.0.1/x":                 "loopback",
		"https://127.0.0.1:8443/x":            "loopback",
		"https://[::1]/x":                     "loopback",
		"https://10.1.2.3/x":                  "private",
		"https://169.254.169.254/latest/meta": "link-local",
		"https://[fd00:ec2::254]/latest":      "private",
		"https://[::ffff:169.254.169.254]/x":  "link-local",
		"https://0.0.0.0/x":                   "unspecified",
		"https://2130706433/x":                "", // a decimal host is a name; refused at connect, see below
		"https://0x7f.0.0.1/x":                "",
	}
	g := Guard{}
	for raw, why := range refusedURLs {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
		got := g.CheckURL(u)
		if why == "" {
			if got != nil {
				t.Errorf("%s: %v; a host that is not an address is left to the connect-time check", raw, got)
			}
			continue
		}
		if !errors.Is(got, ErrAddress) || !strings.Contains(got.Error(), why) {
			t.Errorf("%s: %v; want a refusal that says %q", raw, got, why)
		}
	}
	for _, raw := range []string{"https://hooks.example.org/x", "https://1.1.1.1:8443/x?a=b", "https://[2606:4700:4700::1111]/x"} {
		u, _ := url.Parse(raw)
		if err := g.CheckURL(u); err != nil {
			t.Errorf("%s was refused: %v", raw, err)
		}
	}
	dev := Guard{AllowPrivate: true}
	for _, raw := range []string{"http://127.0.0.1:3000/x", "http://localhost/x", "https://10.0.0.1/x"} {
		u, _ := url.Parse(raw)
		if err := dev.CheckURL(u); err != nil {
			t.Errorf("AllowPrivate refuses %s: %v", raw, err)
		}
	}
	// Even for development: no credentials in the url, and no other scheme.
	for _, raw := range []string{"http://u:p@127.0.0.1/x", "ftp://127.0.0.1/x"} {
		u, _ := url.Parse(raw)
		if err := dev.CheckURL(u); !errors.Is(err, ErrAddress) {
			t.Errorf("AllowPrivate accepts %s", raw)
		}
	}
}

// A target is refused when it is written, where the url alone shows it.
func TestServiceRefusesPrivateAddressesOnWrite(t *testing.T) {
	ctx := context.Background()
	tenant := uuid.New()
	s := newService(t)
	for _, raw := range []string{"https://127.0.0.1/x", "https://192.168.1.10:8443/hook", "https://169.254.169.254/", "https://[::1]/x", "http://hooks.example.org/x"} {
		in := validInput()
		in.URL = raw
		if _, err := s.Create(ctx, tenant, in); !errors.Is(err, ErrInvalid) {
			t.Errorf("create with %s = %v; want ErrInvalid", raw, err)
		}
	}
	if list, _ := s.List(ctx, tenant); len(list) != 0 {
		t.Fatalf("refused creates stored %d targets", len(list))
	}
	created, err := s.Create(ctx, tenant, validInput()) // control
	if err != nil {
		t.Fatal(err)
	}
	// An update cannot move a target to a private address either.
	in := validInput()
	in.URL = "https://10.0.0.5/x"
	if _, err := s.Update(ctx, tenant, created.ID, in); !errors.Is(err, ErrInvalid) {
		t.Errorf("update to a private address = %v", err)
	}
	// With the development setting both are accepted.
	dev := newService(t)
	dev.Guard = Guard{AllowPrivate: true}
	for _, raw := range []string{"http://127.0.0.1:3000/hook", "https://192.168.1.10/hook"} {
		in := validInput()
		in.URL = raw
		if _, err := dev.Create(ctx, tenant, in); err != nil {
			t.Errorf("AllowPrivate create with %s: %v", raw, err)
		}
	}
}

// counting is a local server that counts every request that reaches it.
func counting(t *testing.T, tlsServer bool) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hits.Add(1); w.WriteHeader(http.StatusNoContent) })
	var srv *httptest.Server
	if tlsServer {
		srv = httptest.NewTLSServer(h)
	} else {
		srv = httptest.NewServer(h)
	}
	t.Cleanup(srv.Close)
	return srv, &hits
}

func post(t *testing.T, s Sender, rawURL string) (int, error) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, rawURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	return s.Send(req)
}

func certPool(srv *httptest.Server) *x509.CertPool {
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	return pool
}

// The rule at connect time, against a real listener. The refusal must come
// before a single byte reaches the server.
func TestGuardedSenderRefusesAtConnectTime(t *testing.T) {
	srv, hits := counting(t, true)
	port := srv.Listener.Addr().(*net.TCPAddr).Port
	strict := guardedSender{guard: Guard{}, next: NewHTTPSender(Guard{}.Transport(certPool(srv)), 3*time.Second)}

	// By address: refused from the url alone.
	if _, err := post(t, strict, srv.URL); !errors.Is(err, ErrAddress) {
		t.Fatalf("loopback by address = %v; want ErrAddress", err)
	}
	// By NAME: the url check has nothing to object to, so this one is refused
	// by the dialer, with the address the name resolved to. It is the same
	// path a name takes that answers a public address to whoever checks it
	// first and a private one to the connection.
	byName := "https://localhost:" + itoa(port) + "/hook"
	u, _ := url.Parse(byName)
	if err := (Guard{}).CheckURL(u); err != nil {
		t.Fatalf("control: the url check already refuses a name: %v", err)
	}
	_, err := post(t, strict, byName)
	if !errors.Is(err, ErrAddress) || !strings.Contains(err.Error(), "loopback") {
		t.Fatalf("loopback by name = %v; want the dialer's loopback refusal", err)
	}
	// Other spellings of loopback that are not IP literals to the url parser.
	for _, host := range []string{"2130706433", "0x7f.0.0.1", "127.1"} {
		if _, err := post(t, strict, "https://"+host+":"+itoa(port)+"/hook"); err == nil {
			t.Errorf("https://%s reached something", host)
		}
	}
	if n := hits.Load(); n != 0 {
		t.Fatalf("%d requests reached the local server through the guard", n)
	}

	// Positive control: the same server, the same transport settings, with the
	// development setting on. So the refusals above are the guard's, not a
	// server that was never reachable.
	dev := Guard{AllowPrivate: true}
	open := guardedSender{guard: dev, next: NewHTTPSender(dev.Transport(certPool(srv)), 3*time.Second)}
	if status, err := post(t, open, srv.URL); err != nil || status != 204 {
		t.Fatalf("control by address = %d, %v", status, err)
	}
	// And by name, on a plain server (the test certificate names no host):
	// refused by the strict dialer once https is not the objection, reached
	// with the development setting.
	plain, plainHits := counting(t, false)
	plainByName := "http://localhost:" + itoa(plain.Listener.Addr().(*net.TCPAddr).Port) + "/hook"
	strictDialOnly := NewHTTPSender(Guard{}.Transport(nil), 3*time.Second) // no url check: the dialer alone
	if _, err := post(t, strictDialOnly, plainByName); !errors.Is(err, ErrAddress) || plainHits.Load() != 0 {
		t.Fatalf("the dialer alone, by name = %v with %d hits; want its refusal and none", err, plainHits.Load())
	}
	if status, err := post(t, open, plainByName); err != nil || status != 204 {
		t.Fatalf("control by name = %d, %v", status, err)
	}
	if hits.Load() != 1 || plainHits.Load() != 1 {
		t.Fatalf("control: %d and %d requests reached the servers, want 1 and 1", hits.Load(), plainHits.Load())
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

func TestGuardedSenderHTTPOnlyWithTheDevelopmentSetting(t *testing.T) {
	srv, hits := counting(t, false)
	strict := NewGuardedSender(Guard{}, 3*time.Second)
	if _, err := post(t, strict, srv.URL); !errors.Is(err, ErrAddress) || !strings.Contains(err.Error(), "https") {
		t.Fatalf("plain http = %v; want the https refusal", err)
	}
	if hits.Load() != 0 {
		t.Fatal("a plain http request was sent")
	}
	dev := NewGuardedSender(Guard{AllowPrivate: true}, 3*time.Second)
	if status, err := post(t, dev, srv.URL); err != nil || status != 204 {
		t.Fatalf("control = %d, %v", status, err)
	}
}

// A redirect is not followed, so a public target cannot forward the request
// to a private address.
func TestGuardedSenderDoesNotFollowARedirectInward(t *testing.T) {
	inner, innerHits := counting(t, false)
	outer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, inner.URL+"/internal", http.StatusTemporaryRedirect)
	}))
	defer outer.Close()
	dev := NewGuardedSender(Guard{AllowPrivate: true}, 3*time.Second) // so the first hop is reachable at all
	status, err := post(t, dev, outer.URL)
	if err != nil || status != http.StatusTemporaryRedirect {
		t.Fatalf("= %d, %v; want the 307 itself", status, err)
	}
	if innerHits.Load() != 0 {
		t.Fatal("the redirect was followed")
	}
}

// No proxy from the environment: through a proxy the dialer would judge the
// proxy's address instead of the target's.
func TestGuardTransportUsesNoProxy(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	t.Setenv("ALL_PROXY", "http://127.0.0.1:1")
	tr := Guard{}.Transport(nil)
	if tr.Proxy != nil {
		t.Fatal("the transport has a proxy function")
	}
	srv, hits := counting(t, false)
	dev := NewGuardedSender(Guard{AllowPrivate: true}, 3*time.Second)
	if status, err := post(t, dev, srv.URL); err != nil || status != 204 || hits.Load() != 1 {
		t.Fatalf("with proxy variables set = %d, %v, %d hits; want the request to go straight to the server", status, err, hits.Load())
	}
}

// A target cannot make the sender read headers without end.
func TestGuardTransportCapsResponseHeaders(t *testing.T) {
	big := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		for i := range 64 {
			w.Header().Set("X-Pad-"+itoa(i), strings.Repeat("x", 1024))
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer big.Close()
	dev := NewGuardedSender(Guard{AllowPrivate: true}, 3*time.Second)
	if status, err := post(t, dev, big.URL); err == nil {
		t.Fatalf("64 KiB of response headers were accepted (status %d)", status)
	}
	small, _ := counting(t, false)
	if status, err := post(t, dev, small.URL); err != nil || status != 204 {
		t.Fatalf("control = %d, %v", status, err)
	}
}

func TestGuardControlRefusesWhatIsNotAnAddress(t *testing.T) {
	g := Guard{}
	if err := g.control("tcp4", "not-an-address", nil); !errors.Is(err, ErrAddress) {
		t.Errorf("= %v", err)
	}
	if err := g.control("tcp4", "10.0.0.1:443", nil); !errors.Is(err, ErrAddress) {
		t.Errorf("= %v", err)
	}
	if err := g.control("tcp6", "[fe80::1%lo0]:443", nil); !errors.Is(err, ErrAddress) {
		t.Errorf("= %v", err)
	}
	if err := g.control("tcp4", "1.1.1.1:443", nil); err != nil {
		t.Errorf("a public address was refused: %v", err)
	}
}

// End to end through the dispatcher: a delivery to a private address is not
// sent, the log says why without the url, and it is retried like any failure
// (the name may resolve to something else later).
func TestDispatcherLogsARefusedAddress(t *testing.T) {
	srv, hits := counting(t, true)
	q := memoryQueue(t)
	mem := q.Queue.(*MemoryQueue)
	c := &clock{t: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)}
	mem.now = c.now
	tenant := uuid.New()
	target := mustTarget(t, q.svc, tenant, nil)
	// A row written before the rule existed, or with the development setting
	// on: the stored url points inward.
	stored, _ := mem.targets.Get(context.Background(), tenant, target.ID)
	stored.URL = "https://localhost:" + itoa(srv.Listener.Addr().(*net.TCPAddr).Port) + "/hook?token=tok-in-the-url"
	if _, err := mem.targets.Replace(context.Background(), stored); err != nil {
		t.Fatal(err)
	}
	d := NewDispatcher(mem, q.svc, guardedSender{guard: Guard{}, next: NewHTTPSender(Guard{}.Transport(certPool(srv)), 3*time.Second)}, Policy{}, nil)
	d.now = c.now
	q.record(t, changeEvent(tenant, EventPublished, "post"))
	if n, err := d.RunOnce(context.Background()); err != nil || n != 1 {
		t.Fatalf("RunOnce = %d, %v", n, err)
	}
	rows, _ := q.svc.Log(context.Background(), tenant, target.ID, 0)
	if len(rows) != 1 || rows[0].State != StatePending || rows[0].LastStatus != nil ||
		!strings.Contains(rows[0].LastError, "address not allowed") || !strings.Contains(rows[0].LastError, "loopback") ||
		strings.Contains(rows[0].LastError, "tok-in-the-url") || strings.Contains(rows[0].LastError, "localhost") {
		t.Fatalf("log = %+v", rows)
	}
	if hits.Load() != 0 {
		t.Fatal("the request reached the local server")
	}
}
