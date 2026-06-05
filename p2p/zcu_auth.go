package p2p

import (
	"crypto"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"

	"github.com/ethereum/go-ethereum/rlp"
)

const (
	zcuNodeAuthMarker  = "zcu-node-auth"
	zcuNodeAuthVersion = uint64(1)
)

var (
	errMissingPeerAuthCert   = errors.New("missing peer auth certificate")
	errMalformedPeerAuthCert = errors.New("malformed peer auth certificate")
	errInvalidPeerAuthCert   = errors.New("invalid peer auth certificate")
)

type zcuNodeAuthHandshake struct {
	Marker  string
	Version uint64
	Cert    []byte
}

type zcuNodeAuth struct {
	rootKey   crypto.PublicKey
	handshake rlp.RawValue
}

func newZCUNodeAuth(rootKeyPath, authCertPath string) (*zcuNodeAuth, error) {
	auth := new(zcuNodeAuth)
	if rootKeyPath != "" {
		rootKey, err := loadZCURootPublicKey(rootKeyPath)
		if err != nil {
			return nil, err
		}
		auth.rootKey = rootKey
	}
	if authCertPath != "" {
		certDER, err := loadZCUAuthCertDER(authCertPath)
		if err != nil {
			return nil, err
		}
		handshake, err := encodeZCUNodeAuthHandshake(certDER)
		if err != nil {
			return nil, err
		}
		auth.handshake = handshake
	}
	return auth, nil
}

func (a *zcuNodeAuth) requiresPeerCert() bool {
	return a != nil && a.rootKey != nil
}

func (a *zcuNodeAuth) verifyPeerHandshake(rest []rlp.RawValue) error {
	if !a.requiresPeerCert() {
		return nil
	}
	hs, found, err := decodeZCUNodeAuthHandshake(rest)
	if err != nil {
		return errMalformedPeerAuthCert
	}
	if !found || len(hs.Cert) == 0 {
		return errMissingPeerAuthCert
	}
	if err := verifyPeerAuthCert(hs.Cert, a.rootKey); err != nil {
		return err
	}
	return nil
}

func loadZCUAuthCertDER(path string) ([]byte, error) {
	pemBytes, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read zcu auth certificate %q: %w", path, err)
	}
	cert, err := parsePEMCertificate(pemBytes)
	if err != nil {
		return nil, fmt.Errorf("failed to parse zcu auth certificate %q: %w", path, err)
	}
	return cert.Raw, nil
}

func loadZCURootPublicKey(path string) (crypto.PublicKey, error) {
	pemBytes, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read zcu root public key %q: %w", path, err)
	}
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, fmt.Errorf("failed to parse zcu root public key %q: missing PEM block", path)
	}
	pubKey, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("failed to parse zcu root public key %q: %w", path, err)
	}
	return pubKey, nil
}

func encodeZCUNodeAuthHandshake(certDER []byte) (rlp.RawValue, error) {
	payload := zcuNodeAuthHandshake{
		Marker:  zcuNodeAuthMarker,
		Version: zcuNodeAuthVersion,
		// Encode the certificate in DER to keep the devp2p base handshake below
		// baseProtocolMaxMsgSize while continuing to accept PEM certificate files.
		Cert: certDER,
	}
	encoded, err := rlp.EncodeToBytes(&payload)
	if err != nil {
		return nil, err
	}
	return rlp.RawValue(encoded), nil
}

func decodeZCUNodeAuthHandshake(rest []rlp.RawValue) (*zcuNodeAuthHandshake, bool, error) {
	for _, raw := range rest {
		var payload zcuNodeAuthHandshake
		if err := rlp.DecodeBytes(raw, &payload); err != nil {
			continue
		}
		if payload.Marker != zcuNodeAuthMarker {
			continue
		}
		if payload.Version != zcuNodeAuthVersion {
			return nil, true, fmt.Errorf("unsupported zcu node auth version %d", payload.Version)
		}
		return &payload, true, nil
	}
	return nil, false, nil
}

func verifyPeerAuthCert(certPEM []byte, rootKey crypto.PublicKey) error {
	cert, err := parseCertificate(certPEM)
	if err != nil {
		return errMalformedPeerAuthCert
	}
	root := &x509.Certificate{PublicKey: rootKey}
	if err := root.CheckSignature(cert.SignatureAlgorithm, cert.RawTBSCertificate, cert.Signature); err != nil {
		return errInvalidPeerAuthCert
	}
	return nil
}

func parsePEMCertificate(certPEM []byte) (*x509.Certificate, error) {
	block, _ := pem.Decode(certPEM)
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, errors.New("missing certificate PEM block")
	}
	return x509.ParseCertificate(block.Bytes)
}

func parseCertificate(certBytes []byte) (*x509.Certificate, error) {
	if cert, err := x509.ParseCertificate(certBytes); err == nil {
		return cert, nil
	}
	return parsePEMCertificate(certBytes)
}
