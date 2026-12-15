package services

import (
	"bytes"
	"crypto"
	"crypto/sha256"
	"crypto/x509"
	"encoding/asn1"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/digitorus/pdfsign"
	"software.sslmate.com/src/go-pkcs12"
)

const MaxStoryCertificateBytes = 20 << 20

var (
	documentSigningEKU = asn1.ObjectIdentifier{1, 3, 6, 1, 5, 5, 7, 3, 36}
)

// parsedStoryCertificate is the certificate material read from the uploaded PKCS#12 file.
type parsedStoryCertificate struct {
	Signer      crypto.Signer
	Certificate *x509.Certificate
	Chain       []*x509.Certificate
	Thumbprint  string
	Subject     string
	Issuer      string
	Serial      string
	ValidFrom   time.Time
	ValidTo     time.Time
}

func (s *Service) parseStoryCertificate(file io.Reader, filename, password string, now time.Time) (parsedStoryCertificate, error) {
	extension := strings.ToLower(filepath.Ext(filename))
	if extension != ".p12" && extension != ".pfx" {
		return parsedStoryCertificate{}, ErrStorySignatureInvalid
	}
	if password == "" {
		return parsedStoryCertificate{}, ErrStorySignatureBlank
	}

	raw, err := io.ReadAll(io.LimitReader(file, MaxStoryCertificateBytes+1))
	if err != nil {
		return parsedStoryCertificate{}, err
	}
	if len(raw) == 0 {
		return parsedStoryCertificate{}, ErrStorySignatureInvalid
	}
	if len(raw) > MaxStoryCertificateBytes {
		return parsedStoryCertificate{}, ErrStorySignatureTooBig
	}

	if s.attachmentScanner != nil {
		if err := s.attachmentScanner.Scan(bytes.NewReader(raw)); err != nil {
			switch {
			case errors.Is(err, ErrAttachmentUnsafe):
				return parsedStoryCertificate{}, ErrStorySignatureUnsafe
			case errors.Is(err, ErrAttachmentScanUnavailable):
				return parsedStoryCertificate{}, ErrStorySignatureScan
			default:
				return parsedStoryCertificate{}, err
			}
		}
	}

	key, certificate, chain, err := pkcs12.DecodeChain(raw, password)
	if err != nil {
		if errors.Is(err, pkcs12.ErrIncorrectPassword) || errors.Is(err, pkcs12.ErrDecryption) {
			return parsedStoryCertificate{}, ErrStorySignaturePassword
		}
		return parsedStoryCertificate{}, ErrStorySignatureInvalid
	}
	if certificate == nil {
		return parsedStoryCertificate{}, ErrStorySignatureInvalid
	}

	signer, ok := key.(crypto.Signer)
	if !ok {
		return parsedStoryCertificate{}, ErrStorySignatureUnsupported
	}
	if !samePublicKey(signer.Public(), certificate.PublicKey) {
		return parsedStoryCertificate{}, ErrStorySignatureInvalid
	}
	if now.Before(certificate.NotBefore) || now.After(certificate.NotAfter) {
		return parsedStoryCertificate{}, ErrStorySignatureExpired
	}
	if !certificateSupportsPDFSigning(certificate) {
		return parsedStoryCertificate{}, ErrStorySignatureUnsupported
	}

	sum := sha256.Sum256(certificate.Raw)

	return parsedStoryCertificate{
		Signer:      signer,
		Certificate: certificate,
		Chain:       chain,
		Thumbprint:  hex.EncodeToString(sum[:]),
		Subject:     certificate.Subject.String(),
		Issuer:      certificate.Issuer.String(),
		Serial:      certificate.SerialNumber.String(),
		ValidFrom:   certificate.NotBefore,
		ValidTo:     certificate.NotAfter,
	}, nil
}

func samePublicKey(one, other any) bool {
	first, err := x509.MarshalPKIXPublicKey(one)
	if err != nil {
		return false
	}
	second, err := x509.MarshalPKIXPublicKey(other)
	if err != nil {
		return false
	}

	return bytes.Equal(first, second)
}

// certificateSupportsPDFSigning applies the minimum key-usage policy needed by the PDF signer.
// It intentionally does not validate a trust chain: the product accepts any valid certificate and
// records its identity for the evidence.
func certificateSupportsPDFSigning(certificate *x509.Certificate) bool {
	if certificate.KeyUsage == 0 || certificate.KeyUsage&x509.KeyUsageDigitalSignature == 0 {
		return false
	}

	for _, usage := range certificate.ExtKeyUsage {
		if usage == x509.ExtKeyUsageEmailProtection || usage == x509.ExtKeyUsageClientAuth {
			return true
		}
	}
	for _, oid := range certificate.UnknownExtKeyUsage {
		if oid.Equal(documentSigningEKU) {
			return true
		}
	}

	return false
}

// signStoryPDFBytes appends one approval signature with a visible appearance. The second call works
// over the already-signed bytes, so the result contains both signatures.
func signStoryPDFBytes(raw []byte, page int, material parsedStoryCertificate, appearance *pdfsign.Appearance, x, y float64, signerName, reason string) ([]byte, error) {
	document, err := pdfsign.Open(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, err
	}

	document.Sign(material.Signer, material.Certificate, material.Chain...).
		Type(pdfsign.ApprovalSignature).
		Format(pdfsign.PAdES_B).
		Page(page).
		Appearance(appearance, x, y).
		SignerName(signerName).
		Reason(reason)

	var output bytes.Buffer
	if _, err := document.Write(&output); err != nil {
		return nil, err
	}

	return output.Bytes(), nil
}

// verifyStoryPDF checks the cryptographic integrity of the generated file with the signing
// certificate's own material. Trust in roots and revocation is deliberately not evaluated.
func verifyStoryPDF(raw []byte, expected int) error {
	document, err := pdfsign.Open(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return err
	}

	verification := document.Verify().
		TrustSelfSigned(true).
		SkipRevocationCheck(true).
		TrustSignatureTime(true).
		AllowedEKUs(x509.ExtKeyUsageEmailProtection, x509.ExtKeyUsageClientAuth)
	if !verification.Valid() || verification.Count() != expected {
		if err := verification.Err(); err != nil {
			return fmt.Errorf("story PDF verification failed: %w", err)
		}
		return fmt.Errorf("story PDF verification failed: expected %d signatures, got %d", expected, verification.Count())
	}

	return nil
}
