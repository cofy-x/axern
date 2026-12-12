package grpcclient

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"

	"github.com/cofy-x/axern/sdk/go/clientconfig"
	"google.golang.org/grpc/credentials"
)

// LoadTLSCredentials builds gateway credentials from the current contents of
// the configured files. An omitted CA uses system roots.
func LoadTLSCredentials(files clientconfig.TLS) (credentials.TransportCredentials, error) {
	config := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: files.ServerName}
	if files.CACert != "" {
		pem, err := os.ReadFile(files.CACert)
		if err != nil {
			return nil, err
		}
		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("failed to load CA certificate %s", files.CACert)
		}
		config.RootCAs = roots
	}
	if files.Cert != "" || files.Key != "" {
		cert, err := tls.LoadX509KeyPair(files.Cert, files.Key)
		if err != nil {
			return nil, err
		}
		config.Certificates = []tls.Certificate{cert}
	}
	return credentials.NewTLS(config), nil
}
