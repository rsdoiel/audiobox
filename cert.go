package audiobox

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"
)

// The certificate and key sharing uses, in the audiobox home folder.
const (
	certFile = "https.crt"
	keyFile  = "https.key"
)

// defaultHTTPSPort is the port a shared server answers HTTPS on when
// audio.yaml sets none.
const defaultHTTPSPort = 8443

/** HTTPSPort is the port a shared server answers HTTPS on: the configured one,
 * or 8443.
 *
 * Returns:
 *   int — the port
 *
 * Example:
 *   fmt.Println(col.HTTPSPort()) // 8443
 */
func (c *Collection) HTTPSPort() int {
	if c.cfg.HTTPSPort == 0 {
		return defaultHTTPSPort
	}
	return c.cfg.HTTPSPort
}

// ensureCertificate returns the certificate sharing uses, for the computer's
// names and its share address. The one in dir is kept while it is in date and
// is for exactly those; otherwise a self-signed one, valid one year, replaces
// it. The key can be read by its owner only.
func ensureCertificate(dir string, names []string, addr string, now time.Time) (tls.Certificate, error) {
	ip := net.ParseIP(addr)
	if ip == nil {
		return tls.Certificate{}, fmt.Errorf("certificate: %q is not an IP address", addr)
	}
	certPath, keyPath := filepath.Join(dir, certFile), filepath.Join(dir, keyFile)
	if cert, err := tls.LoadX509KeyPair(certPath, keyPath); err == nil && certificateFits(cert, names, ip, now) {
		if err := os.Chmod(keyPath, 0o600); err != nil {
			return tls.Certificate{}, fmt.Errorf("closing the key to others: %w", err)
		}
		return cert, nil
	}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("making a key: %w", err)
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("making a serial number: %w", err)
	}
	// Not a certificate authority: Firefox refuses one as a server's own.
	template := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "audiobox"},
		// An hour back, for a phone whose clock is behind.
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.AddDate(1, 0, 0),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              names,
		IPAddresses:           []net.IP{ip},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("making a certificate: %w", err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("encoding the key: %w", err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	if err := replaceFile(keyPath, keyPEM, 0o600); err != nil {
		return tls.Certificate{}, fmt.Errorf("saving the key: %w", err)
	}
	if err := replaceFile(certPath, certPEM, 0o644); err != nil {
		return tls.Certificate{}, fmt.Errorf("saving the certificate: %w", err)
	}
	return tls.X509KeyPair(certPEM, keyPEM)
}

// certificateFits reports whether cert is in date and names exactly names and ip.
func certificateFits(cert tls.Certificate, names []string, ip net.IP, now time.Time) bool {
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return false
	}
	return !now.Before(leaf.NotBefore) && now.Before(leaf.NotAfter) &&
		slices.Equal(leaf.DNSNames, names) &&
		len(leaf.IPAddresses) == 1 && leaf.IPAddresses[0].Equal(ip)
}

// replaceFile writes data to path with the given mode, through a new file, so
// an old file's looser mode is never what protects it.
func replaceFile(path string, data []byte, mode os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp") // made 0600
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) //nolint:errcheck // gone once renamed
	_, err = f.Write(data)
	if err == nil {
		err = f.Chmod(mode)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

/** httpsListener listens for HTTPS on the share address, with the home
 * folder's certificate.
 *
 * Parameters:
 *   shareAddr (string) — this machine's address on the network
 *
 * Returns:
 *   net.Listener — the listener
 *   error        — the certificate could not be made, or ErrListen (wrapped)
 *
 * Example:
 *   l, err := c.httpsListener("192.168.1.5")
 */
func (c *Collection) httpsListener(shareAddr string) (net.Listener, error) {
	cert, err := ensureCertificate(filepath.Dir(c.cfgPath), machineHostNames(), shareAddr, time.Now())
	if err != nil {
		return nil, err
	}
	addr := net.JoinHostPort(shareAddr, strconv.Itoa(c.HTTPSPort()))
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("%w on %s (httpsPort): %w", ErrListen, addr, err)
	}
	return tls.NewListener(l, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}), nil
}
