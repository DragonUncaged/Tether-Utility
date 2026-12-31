//go:build linux

package main

import (
	"crypto/tls"
	"crypto/x509"
	"os"
	"path/filepath"
)

// tlsConfig trusts what the device trusts. Go does not know where Android keeps it.
func tlsConfig() *tls.Config {
	pool := x509.NewCertPool()
	for _, dir := range []string{"/apex/com.android.conscrypt/cacerts", "/system/etc/security/cacerts"} {
		files, _ := filepath.Glob(dir + "/*.0")
		for _, f := range files {
			if pem, err := os.ReadFile(f); err == nil {
				pool.AppendCertsFromPEM(pem)
			}
		}
	}
	return &tls.Config{RootCAs: pool}
}
