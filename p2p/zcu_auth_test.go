package p2p

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/rlp"
)

func TestVerifyPeerAuthCert(t *testing.T) {
	rootKey, rootPubPEM, signedCertPEM := createSignedCertPEM(t)
	wrongRootKey, _, _ := createSignedCertPEM(t)

	if err := verifyPeerAuthCert(signedCertPEM, &rootKey.PublicKey); err != nil {
		t.Fatalf("valid cert rejected: %v", err)
	}
	if err := verifyPeerAuthCert(signedCertPEM, &wrongRootKey.PublicKey); err != errInvalidPeerAuthCert {
		t.Fatalf("wrong root mismatch: got %v want %v", err, errInvalidPeerAuthCert)
	}
	if err := verifyPeerAuthCert([]byte("not a cert"), &rootKey.PublicKey); err != errMalformedPeerAuthCert {
		t.Fatalf("malformed cert mismatch: got %v want %v", err, errMalformedPeerAuthCert)
	}

	tempDir := t.TempDir()
	rootPath := filepath.Join(tempDir, "root.pem")
	if err := os.WriteFile(rootPath, rootPubPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	authPath := filepath.Join(tempDir, "auth.pem")
	if err := os.WriteFile(authPath, signedCertPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	auth, err := newZCUNodeAuth(rootPath, authPath)
	if err != nil {
		t.Fatalf("newZCUNodeAuth failed: %v", err)
	}
	if !auth.requiresPeerCert() {
		t.Fatal("expected root key to require peer cert")
	}
}

func TestZCUNodeAuthHandshakeEncoding(t *testing.T) {
	_, _, certPEM := createSignedCertPEM(t)
	cert, err := parsePEMCertificate(certPEM)
	if err != nil {
		t.Fatalf("parse PEM failed: %v", err)
	}

	raw, err := encodeZCUNodeAuthHandshake(cert.Raw)
	if err != nil {
		t.Fatalf("encode failed: %v", err)
	}
	decoded, found, err := decodeZCUNodeAuthHandshake([]rlp.RawValue{raw})
	if err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if !found {
		t.Fatal("expected handshake extension to be found")
	}
	if decoded.Marker != zcuNodeAuthMarker || decoded.Version != zcuNodeAuthVersion || !bytes.Equal(decoded.Cert, cert.Raw) {
		t.Fatalf("decoded handshake mismatch: %+v", decoded)
	}
}

func TestZCUNodeAuthVerifyPeerHandshake(t *testing.T) {
	rootKey, rootPubPEM, certPEM := createSignedCertPEM(t)
	tempDir := t.TempDir()
	rootPath := filepath.Join(tempDir, "root.pem")
	if err := os.WriteFile(rootPath, rootPubPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	auth, err := newZCUNodeAuth(rootPath, "")
	if err != nil {
		t.Fatalf("newZCUNodeAuth failed: %v", err)
	}
	cert, err := parsePEMCertificate(certPEM)
	if err != nil {
		t.Fatalf("parse PEM failed: %v", err)
	}
	raw, err := encodeZCUNodeAuthHandshake(cert.Raw)
	if err != nil {
		t.Fatalf("encode failed: %v", err)
	}
	if err := auth.verifyPeerHandshake([]rlp.RawValue{raw}); err != nil {
		t.Fatalf("verify peer handshake failed: %v", err)
	}
	if err := auth.verifyPeerHandshake(nil); err != errMissingPeerAuthCert {
		t.Fatalf("missing cert mismatch: got %v want %v", err, errMissingPeerAuthCert)
	}
	if err := auth.verifyPeerHandshake([]rlp.RawValue{rlp.RawValue([]byte{0x01, 0x02})}); err != errMissingPeerAuthCert {
		t.Fatalf("unknown rest mismatch: got %v want %v", err, errMissingPeerAuthCert)
	}
	legacyPEM, err := rlp.EncodeToBytes(&zcuNodeAuthHandshake{Marker: zcuNodeAuthMarker, Version: zcuNodeAuthVersion, Cert: certPEM})
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.verifyPeerHandshake([]rlp.RawValue{legacyPEM}); err != nil {
		t.Fatalf("legacy PEM handshake rejected: %v", err)
	}
	malformed, err := rlp.EncodeToBytes(&zcuNodeAuthHandshake{Marker: zcuNodeAuthMarker, Version: zcuNodeAuthVersion, Cert: []byte("bad")})
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.verifyPeerHandshake([]rlp.RawValue{malformed}); err != errMalformedPeerAuthCert {
		t.Fatalf("malformed handshake mismatch: got %v want %v", err, errMalformedPeerAuthCert)
	}
	wrongRootKey, _, _ := createSignedCertPEM(t)
	if err := verifyPeerAuthCert(certPEM, &wrongRootKey.PublicKey); err != errInvalidPeerAuthCert {
		t.Fatalf("wrong root mismatch: got %v want %v", err, errInvalidPeerAuthCert)
	}
	if err := verifyPeerAuthCert(certPEM, &rootKey.PublicKey); err != nil {
		t.Fatalf("valid root verify failed: %v", err)
	}
}

func TestZCUNodeAuthHandshakeEncodingFitsBaseProtocolLimit(t *testing.T) {
	_, _, certPEM := createSignedRSACertPEM(t, 4096)
	cert, err := parsePEMCertificate(certPEM)
	if err != nil {
		t.Fatalf("parse PEM failed: %v", err)
	}
	raw, err := encodeZCUNodeAuthHandshake(cert.Raw)
	if err != nil {
		t.Fatalf("encode failed: %v", err)
	}
	handshake := &protoHandshake{
		Version: baseProtocolVersion,
		Name:    "zcu-test",
		ID:      make([]byte, 64),
		Rest:    []rlp.RawValue{raw},
	}
	encoded, err := rlp.EncodeToBytes(handshake)
	if err != nil {
		t.Fatalf("handshake encode failed: %v", err)
	}
	if size := uint32(len(encoded)); size > baseProtocolMaxMsgSize {
		t.Fatalf("handshake size %d exceeds limit %d", size, baseProtocolMaxMsgSize)
	}
}

func createSignedCertPEM(t *testing.T) (*ecdsa.PrivateKey, []byte, []byte) {
	t.Helper()

	rootKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	nodeKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	rootTemplate := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "zcu-root"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageCertSign,
		IsCA:                  true,
		BasicConstraintsValid: true,
	}
	if _, err := x509.CreateCertificate(rand.Reader, rootTemplate, rootTemplate, &rootKey.PublicKey, rootKey); err != nil {
		t.Fatal(err)
	}
	rootPubDER, err := x509.MarshalPKIXPublicKey(&rootKey.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	rootPubPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: rootPubDER})

	nodeTemplate := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: "zcu-node"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	nodeDER, err := x509.CreateCertificate(rand.Reader, nodeTemplate, rootTemplate, &nodeKey.PublicKey, rootKey)
	if err != nil {
		t.Fatal(err)
	}
	nodePEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: nodeDER})

	return rootKey, rootPubPEM, nodePEM
}

func createSignedRSACertPEM(t *testing.T, bits int) (*rsa.PrivateKey, []byte, []byte) {
	t.Helper()

	rootKey, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		t.Fatal(err)
	}
	nodeKey, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		t.Fatal(err)
	}

	rootTemplate := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "zcu-root-rsa"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageCertSign,
		IsCA:                  true,
		BasicConstraintsValid: true,
	}
	if _, err := x509.CreateCertificate(rand.Reader, rootTemplate, rootTemplate, &rootKey.PublicKey, rootKey); err != nil {
		t.Fatal(err)
	}
	rootPubDER, err := x509.MarshalPKIXPublicKey(&rootKey.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	rootPubPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: rootPubDER})

	nodeTemplate := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: "zcu-node-rsa"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	nodeDER, err := x509.CreateCertificate(rand.Reader, nodeTemplate, rootTemplate, &nodeKey.PublicKey, rootKey)
	if err != nil {
		t.Fatal(err)
	}
	nodePEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: nodeDER})

	return rootKey, rootPubPEM, nodePEM
}
