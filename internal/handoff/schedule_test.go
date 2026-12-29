package handoff

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/calnode/calnode/internal/booking"
)

// Disposable, unrelated test identities. TLS is exercised over loopback only.
func TestPrivateSchedule(t *testing.T) {
	dir := t.TempDir()
	var root *x509.Certificate
	var signer ed25519.PrivateKey
	roots := x509.NewCertPool()
	cert := func(name string, serial int64, usage x509.ExtKeyUsage) tls.Certificate {
		pub, key, err := ed25519.GenerateKey(rand.Reader)
		check(t, err)
		tpl := &x509.Certificate{SerialNumber: big.NewInt(serial), Subject: pkix.Name{CommonName: name}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), BasicConstraintsValid: true, KeyUsage: x509.KeyUsageDigitalSignature}
		if root == nil {
			tpl.IsCA = true
			tpl.KeyUsage = x509.KeyUsageCertSign
			root, signer = tpl, key
		} else {
			tpl.ExtKeyUsage = []x509.ExtKeyUsage{usage}
		}
		if usage == x509.ExtKeyUsageServerAuth {
			tpl.IPAddresses = []net.IP{net.IPv4(127, 0, 0, 1)}
		}
		der, err := x509.CreateCertificate(rand.Reader, tpl, root, pub, signer)
		check(t, err)
		parsed, err := x509.ParseCertificate(der)
		check(t, err)
		if tpl.IsCA {
			root = parsed
			roots.AddCert(root)
		}
		path := filepath.Join(dir, name)
		check(t, os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0600))
		t.Setenv("BOOKING_HANDOFF_"+name, path)
		if usage == x509.ExtKeyUsageServerAuth {
			raw, err := x509.MarshalPKCS8PrivateKey(key)
			check(t, err)
			check(t, os.WriteFile(path+".key", pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: raw}), 0600))
			t.Setenv("BOOKING_HANDOFF_SERVER_KEY", path+".key")
		}
		return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: parsed}
	}
	cert("CLIENT_CA", 1, 0)
	cert("SERVER_CERT", 2, x509.ExtKeyUsageServerAuth)
	client := cert("CLIENT_CERT", 3, x509.ExtKeyUsageClientAuth)
	other := cert("OTHER", 4, x509.ExtKeyUsageClientAuth)
	for _, address := range []string{"0.0.0.0:9090", "[::]:9090", "203.0.113.1:9090", "localhost:9090", "127.0.0.1:0"} {
		t.Setenv("BOOKING_HANDOFF_LISTEN", address)
		if _, err := loadSchedule(dir); err == nil {
			t.Fatalf("invalid listener %s", address)
		}
	}
	t.Setenv("BOOKING_HANDOFF_LISTEN", "127.0.0.1:9443")
	yes := true
	f := setupChoice(t, "intro", "example-v3", "de", &yes)
	s, err := loadSchedule(f.cfg.Dir)
	check(t, err)
	f.cfg.schedule = s
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	check(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- s.serve(ctx, ln) }()
	defer func() { cancel(); <-done }()
	get := func(who tls.Certificate, method, query string, want int) string {
		t.Helper()
		tlsConfig := &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS13}
		if who.Leaf != nil {
			tlsConfig.Certificates = []tls.Certificate{who}
		}
		c := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{TLSClientConfig: tlsConfig}}
		req, err := http.NewRequestWithContext(t.Context(), method, "https://"+ln.Addr().String()+"/v1/notetaker/schedule"+query, nil)
		check(t, err)
		res, err := c.Do(req)
		if want == 0 && err != nil {
			return ""
		}
		check(t, err)
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		check(t, err)
		if res.StatusCode != want || res.Header.Get("Cache-Control") != "no-store" || (want != 200 && len(data) > 0) {
			t.Fatal("unexpected response", res.StatusCode)
		}
		if want == 200 && res.Header.Get("Content-Type") != "application/x-ndjson" {
			t.Fatal("wrong media type")
		}
		return string(data)
	}
	get(tls.Certificate{}, "GET", "", 0)
	get(other, "GET", "", 0)
	get(client, "POST", "", 404)
	get(client, "GET", "?extra", 404)
	get(client, "GET", "", 503)
	f.setURL(t, "https://meet.google.com/abc-defg-hij")
	f.sync(t, time.Now())
	if got := get(client, "GET", "", 200); !strings.Contains(got, `"accepted":true`) || !strings.HasSuffix(got, "{\"count\":1}\n") || strings.Contains(got, "token") {
		t.Fatal("invalid feed")
	}
	// A committed move, even before reconciliation, blocks the old feed.
	next := f.start.Add(time.Hour)
	_, err = booking.New(f.db).Reschedule(t.Context(), f.id, next, next.Add(30*time.Minute))
	check(t, err)
	get(client, "GET", "", 503)
	f.sync(t, time.Now())
	if got := get(client, "GET", "", 200); !strings.Contains(got, `"revision":2`) || !strings.Contains(got, `"accepted":true`) {
		t.Fatal("reschedule lost evidence")
	}
	_, err = f.db.Exec("UPDATE booking_attendees SET iana_timezone='Europe/Vienna'")
	check(t, err)
	get(client, "GET", "", 503)
	f.sync(t, time.Now())
	if got := get(client, "GET", "", 200); !strings.Contains(got, `"timezone":"Europe/Vienna"`) {
		t.Fatal("stale time zone")
	}
	check(t, os.Remove(filepath.Join(f.cfg.Dir, ".ready")))
	get(client, "GET", "", 503)
	f.sync(t, time.Now().Add(-46*time.Second))
	get(client, "GET", "", 503)
	f.sync(t, time.Now())
	check(t, booking.New(f.db).CancelByID(t.Context(), f.id, "test"))
	get(client, "GET", "", 503)
	f.sync(t, time.Now())
	if got := get(client, "GET", "", 200); strings.Contains(got, "email") || !strings.Contains(got, `"cancelled":true`) {
		t.Fatal("not retired")
	}
}
