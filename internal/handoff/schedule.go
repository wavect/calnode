package handoff

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// This server never shares the public mux, cookies, user API keys or middleware.
// It can serve only a completed publisher generation, never arbitrary files.
type schedule struct {
	address string
	tls     *tls.Config
	dir     string
	gate    sync.RWMutex
	current *generation
}

type generation struct {
	db    *sql.DB
	at    time.Time
	lines bytes.Buffer
	count int
}

var errSchedule = errors.New("private schedule requires a v3 or v4 offer, private IPv4 listener, server key pair, dedicated client CA and exact client leaf")

func loadSchedule(dir string) (*schedule, error) {
	addr, err := netip.ParseAddrPort(os.Getenv("BOOKING_HANDOFF_LISTEN"))
	if err != nil || !addr.Addr().Is4() || (!addr.Addr().IsPrivate() && !addr.Addr().IsLoopback()) || addr.Port() == 0 {
		return nil, errSchedule
	}
	read := func(name string) []byte {
		path := os.Getenv("BOOKING_HANDOFF_" + name)
		st, err := os.Lstat(path)
		if !filepath.IsAbs(path) || err != nil || !st.Mode().IsRegular() || st.Size() > 64<<10 || st.Mode().Perm()&0022 != 0 || (name == "SERVER_KEY" && st.Mode().Perm()&0077 != 0) {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		return data
	}
	cert := func(name string) *x509.Certificate {
		block, rest := pem.Decode(read(name))
		if block == nil || block.Type != "CERTIFICATE" || len(bytes.TrimSpace(rest)) != 0 {
			return nil
		}
		c, _ := x509.ParseCertificate(block.Bytes)
		return c
	}
	server, err := tls.X509KeyPair(read("SERVER_CERT"), read("SERVER_KEY"))
	ca, client := cert("CLIENT_CA"), cert("CLIENT_CERT")
	if err != nil || ca == nil || !ca.IsCA || client == nil || client.IsCA {
		return nil, errSchedule
	}
	pool := x509.NewCertPool()
	pool.AddCert(ca)
	if _, err := client.Verify(x509.VerifyOptions{Roots: pool, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}); err != nil {
		return nil, errSchedule
	}
	conf := &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{server},
		ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: pool, SessionTicketsDisabled: true,
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) < 1 || !client.Equal(cs.PeerCertificates[0]) {
				return errSchedule
			}
			return nil
		}}
	return &schedule{address: addr.String(), tls: conf, dir: dir}, nil
}

func (s *schedule) serve(ctx context.Context, ln net.Listener) error {
	srv := &http.Server{Handler: s, TLSConfig: s.tls, ReadTimeout: 5 * time.Second, WriteTimeout: 15 * time.Second, MaxHeaderBytes: 4096, ErrorLog: log.New(io.Discard, "", 0)}
	srv.SetKeepAlivesEnabled(false)
	stop := context.AfterFunc(ctx, func() { _ = srv.Close() })
	defer stop()
	return srv.ServeTLS(ln, "", "")
}

func (s *schedule) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != "GET" || r.RequestURI != "/v1/notetaker/schedule" || r.ContentLength != 0 || len(r.TransferEncoding) != 0 || r.TLS == nil || len(r.TLS.VerifiedChains) == 0 {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	// Wait for an in-progress publication instead of returning a transient
	// failure every time the publisher replaces its marker.
	s.gate.RLock()
	gen := s.current
	fresh := gen != nil && gen.fresh(r.Context(), s.dir)
	s.gate.RUnlock()
	if !fresh {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Content-Length", fmt.Sprint(gen.lines.Len()))
	_, _ = w.Write(gen.lines.Bytes())
}

func (g *generation) fresh(ctx context.Context, dir string) bool {
	if age := time.Since(g.at); age < 0 || age >= 45*time.Second || checkDir(dir) != nil {
		return false
	}
	path := filepath.Join(dir, ".ready")
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Mode().Perm() != 0600 || st.Size() > 64 {
		return false
	}
	marker, err := os.ReadFile(path)
	if err != nil || string(marker) != g.at.UTC().Format(time.RFC3339Nano)+"\n" {
		return false
	}
	// A cancellation, move or change of identity can commit between ticks.
	// Withhold the entire previous generation until it is reconciled.
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var stale bool
	var count int
	err = g.db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM booking_handoff WHERE revision>0), EXISTS(
 SELECT 1 FROM booking_handoff h LEFT JOIN bookings b ON h.booking_id=b.id
 WHERE h.retired=0 AND h.revision>0 AND (h.fingerprint IS NULL OR h.consent_revision<>1 OR b.id IS NULL OR b.status<>'confirmed'))`).Scan(&count, &stale)
	age := time.Since(g.at)
	return err == nil && !stale && count == g.count && age >= 0 && age < 45*time.Second
}

func (g *generation) add(e event, line []byte) error {
	// Signed offers only. Do not retain tokens, changed choices, or unpublished disk files.
	if !e.Cancelled && (e.Revision < 1 || e.Consent == nil || e.Consent.Verified || len(e.Attendees) < 2 || e.Consent.Email != e.Attendees[0].Email) {
		return errSchedule
	}
	if len(line) >= 256<<10 || g.lines.Len()+len(line) >= (16<<20)-100 {
		return errSchedule
	}
	g.lines.Write(line)
	g.count++
	return nil
}
