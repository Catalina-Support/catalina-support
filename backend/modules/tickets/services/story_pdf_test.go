package services

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"image/png"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
	"software.sslmate.com/src/go-pkcs12"
)

func testStoryCertificate(t *testing.T) ([]byte, string) {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(42),
		Subject:               pkix.Name{CommonName: "Ana Pérez"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageContentCommitment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageEmailProtection},
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	certificate, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pfx, err := pkcs12.Encode(rand.Reader, key, certificate, nil, "secreto")
	if err != nil {
		t.Fatal(err)
	}

	return pfx, "secreto"
}

func TestStoryPDFSignsBothRolesWithQR(t *testing.T) {
	pfx, password := testStoryCertificate(t)
	now := time.Now().Truncate(time.Second)
	service := &Service{}
	material, err := service.parseStoryCertificate(bytes.NewReader(pfx), "firma.p12", password, now)
	if err != nil {
		t.Fatalf("parse certificate: %v", err)
	}

	content := StoryContent{
		Title:              "Exportar reportes",
		Role:               "Analista de reportes",
		Want:               "Descargar el reporte mensual.",
		Reason:             "Necesito revisar los datos sin pedir una consulta manual.",
		AcceptanceCriteria: "El botón aparece para Desarrollo y el archivo se descarga.",
	}
	file, err := generateStoryPDF("DEV-2026-0001", content, true, now, now, 1, "es", "America/Guayaquil", "Ana Pérez", "Luis Gómez", nil)
	if err != nil {
		t.Fatal(err)
	}

	texts := storyPDFTextsFor("es")
	requesterPayload := qrPayload(texts, "DEV-2026-0001", 12, "Ana Pérez", "requester", now, 1, material.Thumbprint)
	requesterQR, requesterHash, err := qrImage(requesterPayload, 256)
	if err != nil {
		t.Fatal(err)
	}
	requesterApp := signatureAppearance("requester", "Ana Pérez", now, requesterQR, requesterHash, texts)
	x, y := storySignaturePosition("requester", file.SignatureTop)
	first, err := signStoryPDFBytes(file.Bytes, file.SignaturePage, material, requesterApp, x, y, "Ana Pérez", texts.SignatureReason)
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyStoryPDF(first, 1); err != nil {
		t.Fatalf("first signature verification: %v", err)
	}

	developerPayload := qrPayload(texts, "DEV-2026-0001", 12, "Ana Pérez", "developer", now, 1, material.Thumbprint)
	developerQR, developerHash, err := qrImage(developerPayload, 256)
	if err != nil {
		t.Fatal(err)
	}
	developerApp := signatureAppearance("developer", "Ana Pérez", now, developerQR, developerHash, texts)
	x, y = storySignaturePosition("developer", file.SignatureTop)
	second, err := signStoryPDFBytes(first, file.SignaturePage, material, developerApp, x, y, "Ana Pérez", texts.SignatureReason)
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyStoryPDF(second, 2); err != nil {
		t.Fatalf("second signature verification: %v", err)
	}
	if bytes.Equal(first, second) {
		t.Fatal("second signature did not modify the PDF")
	}

	for _, payload := range []string{requesterPayload, developerPayload} {
		image, _, err := qrImage(payload, 256)
		if err != nil {
			t.Fatal(err)
		}
		decoded := decodeQR(t, image)
		if !strings.Contains(decoded, "Firmante: Ana Pérez") || !strings.Contains(decoded, "Fecha y hora: "+now.Format(time.RFC3339)) {
			t.Fatalf("QR content = %q", decoded)
		}
	}
}

func TestStoryPDFIsPortraitAndPlacesTheSignatureSectionAfterTheBody(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	file, err := generateStoryPDF("DEV-2026-0001", StoryContent{
		Code:  "DEV-2026-0001-01",
		Title: "Exportar reportes",
		Role:  "Analista",
		Want:  "Descargar el reporte.",
	}, false, now, now, 0, "es", "UTC", "Ana Pérez", "Luis Gómez", nil)
	if err != nil {
		t.Fatal(err)
	}
	if file.SignaturePage != 1 {
		t.Fatalf("signature page = %d, want the signature section on the content page", file.SignaturePage)
	}
	if file.SignatureTop < storyPDFMargin || file.SignatureTop+storySignatureBoxH > storyPageHeight-storyPDFMargin {
		t.Fatalf("signature top = %v, outside the page", file.SignatureTop)
	}
	if !bytes.Contains(file.Bytes, []byte("/MediaBox [0 0 595.28 841.89]")) {
		t.Fatal("story PDF is not A4 portrait")
	}
	if !bytes.Contains(file.Bytes, []byte("/Count 1")) {
		t.Fatal("a short story and its signature section should share one page")
	}
}

func TestStoryPDFMovesTheSignatureSectionToANewPageWhenItDoesNotFit(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	file, err := generateStoryPDF("DEV-2026-0001", StoryContent{
		Code:  "DEV-2026-0001-01",
		Title: "Historia larga",
		Want:  strings.Repeat("Texto largo para ocupar varias páginas. ", 200),
	}, false, now, now, 0, "es", "UTC", "Ana Pérez", "Luis Gómez", nil)
	if err != nil {
		t.Fatal(err)
	}
	if file.SignaturePage < 2 {
		t.Fatalf("signature page = %d, want a fresh page after a long story", file.SignaturePage)
	}
	if file.SignatureTop < storyPDFMargin || file.SignatureTop+storySignatureBoxH > storyPageHeight-storyPDFMargin {
		t.Fatalf("signature top = %v, outside the page", file.SignatureTop)
	}
}

func TestQRCarriesTheRole(t *testing.T) {
	texts := storyPDFTextsFor("es")
	now := time.Date(2026, 12, 14, 10, 46, 15, 0, time.FixedZone("GQT", -5*3600))
	payload := qrPayload(texts, "DEV-2026-0001", 4, "Ana Pérez", "developer", now, 2, "abc")
	image, _, err := qrImage(payload, 256)
	if err != nil {
		t.Fatal(err)
	}
	decoded := decodeQR(t, image)
	for _, want := range []string{
		"Ticket: DEV-2026-0001",
		"Historia: #4",
		"Papel: Desarrollador",
		"Firmante: Ana Pérez",
		"Fecha y hora: 2026-12-14T10:46:15-05:00",
		"Versión del documento: v2",
		"Certificado: abc",
	} {
		if !strings.Contains(decoded, want) {
			t.Fatalf("QR missing %q in %q", want, decoded)
		}
	}
}

func decodeQR(t *testing.T, raw []byte) string {
	t.Helper()

	image, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	source := gozxing.NewLuminanceSourceFromImage(image)
	bitmap, err := gozxing.NewBinaryBitmap(gozxing.NewHybridBinarizer(source))
	if err != nil {
		t.Fatal(err)
	}
	result, err := qrcode.NewQRCodeReader().Decode(bitmap, nil)
	if err != nil {
		t.Fatal(err)
	}

	return result.GetText()
}

func TestCertificateRejectsWrongPassword(t *testing.T) {
	pfx, _ := testStoryCertificate(t)
	service := &Service{}
	_, err := service.parseStoryCertificate(bytes.NewReader(pfx), "firma.p12", "incorrecta", time.Now())
	if err != ErrStorySignaturePassword {
		t.Fatalf("error = %v", err)
	}
}
