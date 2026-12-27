package audiobox

import (
	"crypto/x509"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"
)

func leaf(t *testing.T, dir string, names []string, addr string, now time.Time) *x509.Certificate {
	t.Helper()
	cert, err := ensureCertificate(dir, names, addr, now)
	if err != nil {
		t.Fatal(err)
	}
	c, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestCertificateIsMadeForTheNamesAndAddress(t *testing.T) {
	dir, now := t.TempDir(), time.Now()
	names := []string{"harvey", "harvey.local"}
	c := leaf(t, dir, names, "192.168.1.5", now)
	for _, host := range []string{"harvey", "harvey.local", "192.168.1.5"} {
		if err := c.VerifyHostname(host); err != nil {
			t.Error(err)
		}
	}
	if !slices.Equal(c.DNSNames, names) {
		t.Errorf("names %v", c.DNSNames)
	}
	// Firefox refuses a certificate authority used as a server's certificate.
	if c.IsCA || !slices.Contains(c.ExtKeyUsage, x509.ExtKeyUsageServerAuth) {
		t.Errorf("IsCA %v, usage %v", c.IsCA, c.ExtKeyUsage)
	}
	if got := c.NotAfter.Sub(now); got < 364*24*time.Hour || got > 366*24*time.Hour {
		t.Errorf("valid for %v, want one year", got)
	}
	if c.NotBefore.After(now.Add(-30 * time.Minute)) {
		t.Errorf("no allowance for a slow clock: from %v", c.NotBefore)
	}
	if runtime.GOOS != "windows" {
		st, err := os.Stat(filepath.Join(dir, keyFile))
		if err != nil || st.Mode().Perm() != 0o600 {
			t.Errorf("key: %v %v, want 0600", st.Mode(), err)
		}
	}
}

func TestCertificateIsKeptOrReplaced(t *testing.T) {
	now := time.Now()
	names := []string{"harvey", "harvey.local"}
	const addr = "192.168.1.5"
	day := 24 * time.Hour
	cases := []struct {
		name     string
		change   func(dir string)
		names    []string
		addr     string
		now      time.Time
		replaced bool
	}{
		{"nothing changed", nil, names, addr, now.Add(time.Hour), false},
		{"a day before it expires", nil, names, addr, now.Add(364 * day), false},
		{"expired", nil, names, addr, now.Add(366 * day), true},
		{"the clock went back before it began", nil, names, addr, now.Add(-day), true},
		{"another name", nil, []string{"wren", "wren.local"}, addr, now, true},
		{"another address", nil, names, "10.0.0.7", now, true},
		{"the key is gone", func(d string) { os.Remove(filepath.Join(d, keyFile)) }, names, addr, now, true},
		{"the certificate is damaged", func(d string) { os.WriteFile(filepath.Join(d, certFile), []byte("x"), 0o644) }, names, addr, now, true},
	}
	for _, tc := range cases {
		dir := t.TempDir()
		first := leaf(t, dir, names, addr, now)
		if tc.change != nil {
			tc.change(dir)
		}
		next := leaf(t, dir, tc.names, tc.addr, tc.now)
		if got := !first.Equal(next); got != tc.replaced {
			t.Errorf("%s: replaced %v, want %v", tc.name, got, tc.replaced)
		}
	}
}

func TestCertificateKeyIsClosedToOthersAgain(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no file modes")
	}
	dir, now := t.TempDir(), time.Now()
	first := leaf(t, dir, nil, "192.168.1.5", now)
	key := filepath.Join(dir, keyFile)
	if err := os.Chmod(key, 0o644); err != nil {
		t.Fatal(err)
	}
	if !first.Equal(leaf(t, dir, nil, "192.168.1.5", now)) {
		t.Error("replaced, want kept")
	}
	if st, err := os.Stat(key); err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("key: %v %v, want 0600", st.Mode(), err)
	}
}

func TestHTTPSPortSetting(t *testing.T) {
	c := &Collection{}
	if got := c.httpsPort(); got != 8443 {
		t.Errorf("default %d", got)
	}
	c.cfg.HTTPSPort = 9443
	if got := c.httpsPort(); got != 9443 {
		t.Errorf("set %d", got)
	}
}
