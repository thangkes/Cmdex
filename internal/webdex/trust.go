package webdex

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"net"
	"strings"
	"time"
)

// Certificates of the sites Webdex connects to are checked as a browser
// checks them. A device with a certificate of its own (a router, a camera,
// a NAS: self-signed, expired, or for another name) is refused, and Webdex
// shows its SHA-256 fingerprint; the user may then trust that one
// certificate for that host and port. A different certificate on the same
// device is refused again. What is trusted lasts for the session, or is
// kept in a project file.

// CertProblem describes a certificate Webdex refused.
type CertProblem struct {
	Host        string `json:"host"`        // host:port
	Fingerprint string `json:"fingerprint"` // SHA-256 of the certificate, hex
	Subject     string `json:"subject"`
	Issuer      string `json:"issuer"`
	NotAfter    int64  `json:"notAfter"` // ms
	Reason      string `json:"reason"`
}

// UntrustedError is the error a refused certificate gives.
type UntrustedError struct {
	Problem CertProblem
	Err     error
}

func (e *UntrustedError) Error() string {
	return "the certificate of " + e.Problem.Host + " is not trusted: " + e.Err.Error()
}

func (e *UntrustedError) Unwrap() error { return e.Err }

// Fingerprint is a certificate's SHA-256, as lower-case hex.
func Fingerprint(der []byte) string {
	s := sha256.Sum256(der)
	return hex.EncodeToString(s[:])
}

// NormalizeFingerprint accepts "AB:CD…" or "abcd…" and returns lower-case hex.
func NormalizeFingerprint(fp string) (string, error) {
	s := strings.ToLower(strings.NewReplacer(":", "", " ", "").Replace(strings.TrimSpace(fp)))
	if b, err := hex.DecodeString(s); err != nil || len(b) != sha256.Size {
		return "", errors.New("a fingerprint is 64 hex digits (SHA-256)")
	}
	return s, nil
}

// TrustCert trusts the certificate with fingerprint fp on host (host:port).
func (p *Proxy) TrustCert(host, fp string) error {
	fp, err := NormalizeFingerprint(fp)
	if err != nil {
		return err
	}
	if _, _, err := net.SplitHostPort(host); err != nil {
		return errors.New("host:port expected")
	}
	p.mu.Lock()
	p.trust[strings.ToLower(host)] = fp
	delete(p.certSeen, strings.ToLower(host)+" "+fp)
	p.mu.Unlock()
	p.tr.CloseIdleConnections()
	return nil
}

// Untrust forgets a trusted certificate.
func (p *Proxy) Untrust(host string) {
	p.mu.Lock()
	delete(p.trust, strings.ToLower(host))
	p.mu.Unlock()
	p.tr.CloseIdleConnections()
}

// Trusted lists the trusted certificates (host:port → fingerprint).
func (p *Proxy) Trusted() map[string]string {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make(map[string]string, len(p.trust))
	for k, v := range p.trust {
		out[k] = v
	}
	return out
}

// SetTrusted replaces the trusted certificates (opening a project).
func (p *Proxy) SetTrusted(m map[string]string) {
	clean := map[string]string{}
	for h, fp := range m {
		if f, err := NormalizeFingerprint(fp); err == nil {
			if _, _, err := net.SplitHostPort(h); err == nil {
				clean[strings.ToLower(h)] = f
			}
		}
	}
	p.mu.Lock()
	p.trust = clean
	p.mu.Unlock()
	p.tr.CloseIdleConnections()
}

// dialTLS connects to addr (host:port) and checks its certificate.
func (p *Proxy) dialTLS(ctx context.Context, network, addr string) (net.Conn, error) {
	raw, err := (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}).DialContext(ctx, network, addr)
	if err != nil {
		return nil, err
	}
	name := hostname(addr)
	cfg := &tls.Config{
		MinVersion:         tls.VersionTLS10, // old device pages; certificates are still checked below
		NextProtos:         []string{"http/1.1"},
		InsecureSkipVerify: true, // replaced by VerifyConnection, which also knows the trusted fingerprints
		VerifyConnection:   p.verifier(addr),
	}
	if net.ParseIP(name) == nil {
		cfg.ServerName = name
	}
	tc := tls.Client(raw, cfg)
	hctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := tc.HandshakeContext(hctx); err != nil {
		raw.Close()
		return nil, err
	}
	return tc, nil
}

// verifier checks a certificate as usual; failing that, it accepts the one
// the user trusted for addr.
func (p *Proxy) verifier(addr string) func(tls.ConnectionState) error {
	return func(cs tls.ConnectionState) error {
		if len(cs.PeerCertificates) == 0 {
			return errors.New("no certificate")
		}
		leaf := cs.PeerCertificates[0]
		inter := x509.NewCertPool()
		for _, c := range cs.PeerCertificates[1:] {
			inter.AddCert(c)
		}
		_, err := leaf.Verify(x509.VerifyOptions{DNSName: hostname(addr), Intermediates: inter, Roots: p.roots()})
		if err == nil {
			return nil
		}
		fp := Fingerprint(leaf.Raw)
		key := strings.ToLower(addr)
		p.mu.Lock()
		ok := p.trust[key] == fp
		seen := p.certSeen[key+" "+fp]
		p.certSeen[key+" "+fp] = true
		p.mu.Unlock()
		if ok {
			return nil
		}
		prob := CertProblem{Host: addr, Fingerprint: fp, Subject: leaf.Subject.String(), Issuer: leaf.Issuer.String(),
			NotAfter: leaf.NotAfter.UnixMilli(), Reason: err.Error()}
		if !seen && p.OnCert != nil {
			p.OnCert(prob)
		}
		return &UntrustedError{Problem: prob, Err: err}
	}
}

// roots are the certificate authorities trusted (nil: the system's).
func (p *Proxy) roots() *x509.CertPool {
	if p.tr.TLSClientConfig != nil {
		return p.tr.TLSClientConfig.RootCAs
	}
	return nil
}
