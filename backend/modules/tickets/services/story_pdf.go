package services

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/png"
	"strings"
	"time"

	"codeberg.org/go-pdf/fpdf"
	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/qr"
	"github.com/digitorus/pdfsign"

	ticketsassets "catalina-support/backend/modules/tickets/assets"
)

const (
	storyPDFMargin             = 18.0
	storySignatureBoxX1        = 15.0
	storySignatureBoxX2        = 110.0
	storySignatureBoxW         = 85.0
	storySignatureBoxH         = 70.0
	storySignatureGap          = 8.0
	storySignatureHeader       = 30.0
	storySignatureLineTop      = 34.0
	storySignatureRoleTop      = 36.0
	storySignatureNameTop      = 43.0
	storySignatureRoleBaseline = 40.0
	storySignatureNameBaseline = 47.0
	storySignatureQRLeft       = 4.0
	storySignatureTextLeft     = 36.5
	storySignatureStampNameTop = 26.0
	storySignatureStampDateTop = 30.5
	storyPageHeight            = 297.0
	storyPageWidth             = 210.0
	storyLogoHeight            = 26.0
	storyLogoMaxWidth          = 40.0
)

var (
	storyFontRegular = &pdfsign.Font{
		Name:     "DejaVuSans",
		Data:     ticketsassets.DejaVuSans,
		Hash:     hashBytes(ticketsassets.DejaVuSans),
		Embedded: true,
	}
	storyFontBold = &pdfsign.Font{
		Name:     "DejaVuSans-Bold",
		Data:     ticketsassets.DejaVuSansBold,
		Hash:     hashBytes(ticketsassets.DejaVuSansBold),
		Embedded: true,
	}
)

// The signature appearance needs the real font widths. Without them pdfsign writes a flat 500
// width for every glyph, which opens gaps inside the signer's name and role.
func init() {
	if metrics, err := pdfsign.ParseTTFMetrics(ticketsassets.DejaVuSans); err == nil {
		storyFontRegular.Metrics = metrics
	}
	if metrics, err := pdfsign.ParseTTFMetrics(ticketsassets.DejaVuSansBold); err == nil {
		storyFontBold.Metrics = metrics
	}
}

// storyPDFTexts keeps the visible document language close to the generated artifact. The rest of
// the application is bilingual; the PDF is not an exception.
type storyPDFTexts struct {
	AppName            string
	DocumentTitle      string
	Ticket             string
	Story              string
	Code               string
	Status             string
	Done               string
	NotDone            string
	StoryRole          string
	StoryWant          string
	StoryReason        string
	AcceptanceCriteria string
	Created            string
	Updated            string
	DocumentVersion    string
	Preview            string
	SignaturePage      string
	SignaturePageNote  string
	SignatureReason    string
	Requester          string
	Developer          string
	Pending            string
	Role               string
	Signer             string
	DateTime           string
	Certificate        string
}

func storyPDFTextsFor(language string) storyPDFTexts {
	if language == "en" {
		return storyPDFTexts{
			AppName:            "Catalina-Support",
			DocumentTitle:      "User story",
			Ticket:             "Ticket",
			Story:              "Story",
			Code:               "Code",
			Status:             "Status",
			Done:               "Done",
			NotDone:            "Not done",
			StoryRole:          "As (role)",
			StoryWant:          "I want (requirement)",
			StoryReason:        "Because (reason)",
			AcceptanceCriteria: "Acceptance criterion",
			Created:            "Created",
			Updated:            "Updated",
			DocumentVersion:    "Document version",
			Preview:            "Preview",
			SignaturePage:      "Electronic signatures",
			SignaturePageNote:  "This document is signed by the requester and the assigned developer. Each signature includes its certificate and a QR with the signer's name and the signing time.",
			SignatureReason:    "User story approval",
			Requester:          "Requester",
			Developer:          "Developer",
			Pending:            "Pending signature",
			Role:               "Role",
			Signer:             "Signer",
			DateTime:           "Date and time",
			Certificate:        "Certificate",
		}
	}

	return storyPDFTexts{
		AppName:            "Catalina-Support",
		DocumentTitle:      "Historia de usuario",
		Ticket:             "Ticket",
		Story:              "Historia",
		Code:               "Código",
		Status:             "Estado",
		Done:               "Hecha",
		NotDone:            "No hecha",
		StoryRole:          "Como (rol)",
		StoryWant:          "Quiero (requerimiento)",
		StoryReason:        "Porque (justificación)",
		AcceptanceCriteria: "Criterio de aceptación",
		Created:            "Creada",
		Updated:            "Actualizada",
		DocumentVersion:    "Versión del documento",
		Preview:            "Vista previa",
		SignaturePage:      "Firmas electrónicas",
		SignaturePageNote:  "Este documento lo firman el solicitante y el desarrollador asignado. Cada firma incluye su certificado y un QR con el nombre del firmante y la fecha y hora de la firma.",
		SignatureReason:    "Aprobación de historia de usuario",
		Requester:          "Solicitante",
		Developer:          "Desarrollador",
		Pending:            "Pendiente de firma",
		Role:               "Papel",
		Signer:             "Firmante",
		DateTime:           "Fecha y hora",
		Certificate:        "Certificado",
	}
}

// storyPDFFile is the generated base document and the metadata needed to place signatures later.
type storyPDFFile struct {
	Bytes         []byte
	SignaturePage int
	SignatureTop  float64
}

// generateStoryPDF builds the base PDF for a story version. The signature section follows the body
// when it fits, otherwise it starts a new page; the actual signatures are added later as appearances
// in that section.
func (s *Service) storyLogo() []byte {
	if s.logo != nil {
		if data, err := s.logo.LogoForPDF(); err == nil && len(data) > 0 {
			return data
		}
	}
	return ticketsassets.LogoLight
}

func storyLogoSize(logo []byte) (float64, float64, bool) {
	config, _, err := image.DecodeConfig(bytes.NewReader(logo))
	if err != nil || config.Width <= 0 || config.Height <= 0 {
		return 0, 0, false
	}
	height := storyLogoHeight
	width := height * float64(config.Width) / float64(config.Height)
	if width > storyLogoMaxWidth {
		width = storyLogoMaxWidth
		height = width * float64(config.Height) / float64(config.Width)
	}
	return width, height, true
}

func generateStoryPDF(ticketNumber string, content StoryContent, done bool, created, updated time.Time, version int, language, timeZone, requesterName, developerName string, logo []byte) (storyPDFFile, error) {
	location, err := time.LoadLocation(timeZone)
	if err != nil || timeZone == "" {
		location = time.UTC
	}
	if len(logo) == 0 {
		logo = ticketsassets.LogoLight
	}

	texts := storyPDFTextsFor(language)
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.AddUTF8FontFromBytes("DejaVu", "", ticketsassets.DejaVuSans)
	pdf.AddUTF8FontFromBytes("DejaVu", "B", ticketsassets.DejaVuSansBold)
	pdf.SetMargins(storyPDFMargin, storyPDFMargin, storyPDFMargin)
	pdf.SetAutoPageBreak(true, storyPDFMargin)
	pdf.SetTitle(content.Title, true)
	pdf.SetAuthor(texts.AppName, true)
	pdf.SetCreationDate(updated)
	pdf.AddPage()

	versionLabel := texts.Preview
	if version > 0 {
		versionLabel = fmt.Sprintf("v%d", version)
	}

	titleWidth := storyPageWidth - 2*storyPDFMargin
	if logoWidth, logoHeight, ok := storyLogoSize(logo); ok {
		pdf.RegisterImageOptionsReader("story-logo", fpdf.ImageOptions{ImageType: "PNG"}, bytes.NewReader(logo))
		pdf.ImageOptions("story-logo", storyPageWidth-storyPDFMargin-logoWidth, storyPDFMargin, logoWidth, logoHeight,
			false, fpdf.ImageOptions{ImageType: "PNG"}, 0, "")
		titleWidth -= logoWidth + 6
	}
	if titleWidth < 80 {
		titleWidth = 80
	}

	pdf.SetXY(storyPDFMargin, storyPDFMargin)
	pdf.SetFont("DejaVu", "B", 16)
	pdf.SetTextColor(31, 41, 55)
	pdf.MultiCell(titleWidth, 8, content.Title, "", "L", false)
	pdf.SetX(storyPDFMargin)
	pdf.SetFont("DejaVu", "", 10)
	pdf.SetTextColor(90, 100, 115)
	pdf.CellFormat(titleWidth, 6, texts.DocumentTitle+" · "+texts.DocumentVersion+": "+versionLabel, "", 1, "L", false, 0, "")
	pdf.Ln(5)

	pdf.SetTextColor(31, 41, 55)
	pdf.SetFont("DejaVu", "B", 10)
	pdf.CellFormat(36, 6, texts.Ticket+":", "", 0, "L", false, 0, "")
	pdf.SetFont("DejaVu", "", 10)
	pdf.CellFormat(0, 6, ticketNumber, "", 1, "L", false, 0, "")

	pdf.SetFont("DejaVu", "B", 10)
	pdf.CellFormat(36, 6, texts.Code+":", "", 0, "L", false, 0, "")
	pdf.SetFont("DejaVu", "", 10)
	pdf.CellFormat(0, 6, content.Code, "", 1, "L", false, 0, "")

	pdf.SetFont("DejaVu", "B", 10)
	pdf.CellFormat(36, 6, texts.Status+":", "", 0, "L", false, 0, "")
	pdf.SetFont("DejaVu", "", 10)
	status := texts.NotDone
	if done {
		status = texts.Done
	}
	pdf.CellFormat(0, 6, status, "", 1, "L", false, 0, "")

	pdf.SetFont("DejaVu", "B", 10)
	pdf.CellFormat(36, 6, texts.Created+":", "", 0, "L", false, 0, "")
	pdf.SetFont("DejaVu", "", 10)
	pdf.CellFormat(0, 6, created.In(location).Format("2006-01-02 15:04:05 -07:00"), "", 1, "L", false, 0, "")

	pdf.SetFont("DejaVu", "B", 10)
	pdf.CellFormat(36, 6, texts.Updated+":", "", 0, "L", false, 0, "")
	pdf.SetFont("DejaVu", "", 10)
	pdf.CellFormat(0, 6, updated.In(location).Format("2006-01-02 15:04:05 -07:00"), "", 1, "L", false, 0, "")
	pdf.Ln(5)

	storyPDFSection(pdf, texts.StoryRole, content.Role)
	storyPDFSection(pdf, texts.StoryWant, content.Want)
	storyPDFSection(pdf, texts.StoryReason, content.Reason)
	storyPDFSection(pdf, texts.AcceptanceCriteria, content.AcceptanceCriteria)

	// The signature section follows the story body when it fits; otherwise it starts a fresh page.
	signatureStart := pdf.GetY() + storySignatureGap
	if signatureStart+storySignatureHeader+storySignatureBoxH > storyPageHeight-storyPDFMargin {
		pdf.AddPage()
		signatureStart = storyPDFMargin
	}
	pdf.SetAutoPageBreak(false, 0)
	signaturePage := pdf.PageNo()
	pdf.SetXY(storyPDFMargin, signatureStart)
	pdf.SetFont("DejaVu", "B", 16)
	pdf.SetTextColor(31, 41, 55)
	pdf.CellFormat(0, 10, texts.SignaturePage, "", 1, "L", false, 0, "")
	pdf.Ln(2)
	pdf.SetFont("DejaVu", "", 9)
	pdf.SetTextColor(90, 100, 115)
	pdf.SetX(storyPDFMargin)
	pdf.MultiCell(174, 5, texts.SignaturePageNote, "", "L", false)
	pdf.Ln(4)

	requesterLabel := requesterName
	if strings.TrimSpace(requesterLabel) == "" {
		requesterLabel = texts.Pending
	}
	developerLabel := developerName
	if strings.TrimSpace(developerLabel) == "" {
		developerLabel = texts.Pending
	}

	signatureTop := pdf.GetY()
	pdf.SetDrawColor(148, 163, 184)
	pdf.SetLineWidth(0.4)
	for _, x := range []float64{storySignatureBoxX1, storySignatureBoxX2} {
		pdf.Line(x, signatureTop+storySignatureLineTop, x+storySignatureBoxW, signatureTop+storySignatureLineTop)
	}

	pdf.SetFont("DejaVu", "B", 10)
	pdf.SetTextColor(31, 41, 55)
	pdf.SetXY(storySignatureBoxX1, signatureTop+storySignatureRoleTop)
	pdf.CellFormat(storySignatureBoxW, 6, texts.Requester, "", 1, "C", false, 0, "")
	pdf.SetFont("DejaVu", "", 9)
	pdf.SetTextColor(90, 100, 115)
	pdf.SetXY(storySignatureBoxX1, signatureTop+storySignatureNameTop)
	pdf.CellFormat(storySignatureBoxW, 6, requesterLabel, "", 1, "C", false, 0, "")

	pdf.SetFont("DejaVu", "B", 10)
	pdf.SetTextColor(31, 41, 55)
	pdf.SetXY(storySignatureBoxX2, signatureTop+storySignatureRoleTop)
	pdf.CellFormat(storySignatureBoxW, 6, texts.Developer, "", 1, "C", false, 0, "")
	pdf.SetFont("DejaVu", "", 9)
	pdf.SetTextColor(90, 100, 115)
	pdf.SetXY(storySignatureBoxX2, signatureTop+storySignatureNameTop)
	pdf.CellFormat(storySignatureBoxW, 6, developerLabel, "", 1, "C", false, 0, "")

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return storyPDFFile{}, err
	}

	return storyPDFFile{Bytes: buf.Bytes(), SignaturePage: signaturePage, SignatureTop: signatureTop}, nil
}

func storyPDFSection(pdf *fpdf.Fpdf, title, body string) {
	if strings.TrimSpace(body) == "" {
		return
	}

	pdf.SetFont("DejaVu", "B", 11)
	pdf.SetTextColor(31, 41, 55)
	pdf.CellFormat(0, 7, title, "", 1, "L", false, 0, "")
	pdf.SetFont("DejaVu", "", 10)
	pdf.SetTextColor(55, 65, 81)
	pdf.SetX(storyPDFMargin)
	pdf.MultiCell(174, 5, body, "", "L", false)
	pdf.Ln(4)
}

// qrImage renders a QR as PNG. The image is placed in the signature appearance, so it is covered
// by the cryptographic signature.
func qrImage(payload string, size int) ([]byte, string, error) {
	code, err := qr.Encode(payload, qr.Q, qr.Auto)
	if err != nil {
		return nil, "", err
	}
	scaled, err := barcode.Scale(code, size, size)
	if err != nil {
		return nil, "", err
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, scaled); err != nil {
		return nil, "", err
	}

	sum := sha256.Sum256(buf.Bytes())
	return buf.Bytes(), hex.EncodeToString(sum[:]), nil
}

// qrPayload is the human-readable summary stamped into each signature. It intentionally includes
// the signer's name, role and exact signing instant, plus enough context to correlate the stamp
// with the PDF and certificate.
func qrPayload(texts storyPDFTexts, ticketNumber string, storyID int64, signerName, role string, signedAt time.Time, version int, thumbprint string) string {
	roleLabel := texts.Requester
	if role == "developer" {
		roleLabel = texts.Developer
	}

	lines := []string{
		texts.AppName,
		texts.Ticket + ": " + ticketNumber,
		texts.Story + ": " + fmt.Sprintf("#%d", storyID),
		texts.Role + ": " + roleLabel,
		texts.Signer + ": " + signerName,
		texts.DateTime + ": " + signedAt.Format(time.RFC3339),
		texts.DocumentVersion + ": " + fmt.Sprintf("v%d", version),
		texts.Certificate + ": " + thumbprint,
	}
	return strings.Join(lines, "\n")
}

// storyCenteredX centers a text in the appearance. The font metrics are those of the embedded
// DejaVu font, so the role and the signer name stay under the horizontal line.
func storyCenteredX(font *pdfsign.Font, text string, size, width float64) float64 {
	metrics := font.Metrics
	if metrics == nil {
		return 0
	}
	x := (width - metrics.GetStringWidth(text, size)) / 2
	if x < 0 {
		return 0
	}
	return x
}

func storyFittedSize(font *pdfsign.Font, text string, preferred, maxWidth, minimum float64) float64 {
	if font.Metrics == nil {
		return preferred
	}
	size := preferred
	for size > minimum && font.Metrics.GetStringWidth(text, size) > maxWidth {
		size -= 0.5
	}
	return size
}

// signatureAppearance builds the visible signature without a frame. The QR has the signer's name
// and signing time to its right; the role and signer name are repeated below the horizontal line.
func signatureAppearance(role, signerName string, signedAt time.Time, qrPNG []byte, qrHash string, texts storyPDFTexts) *pdfsign.Appearance {
	width := storySignatureBoxW * pdfsign.Millimeter
	height := storySignatureBoxH * pdfsign.Millimeter
	app := pdfsign.NewAppearance(width, height)
	app.Background(255, 255, 255)

	qrSize := 30.0 * pdfsign.Millimeter
	app.Image(&pdfsign.Image{Name: "qr-" + role, Data: qrPNG, Hash: qrHash}).
		Rect(storySignatureQRLeft*pdfsign.Millimeter, height-2*pdfsign.Millimeter-qrSize, qrSize, qrSize).
		ScaleFit()

	textX := storySignatureTextLeft * pdfsign.Millimeter
	nameMaxWidth := width - textX - 4*pdfsign.Millimeter
	nameSize := storyFittedSize(storyFontBold, signerName, 9, nameMaxWidth, 6)
	app.Text(signerName).Font(storyFontBold, nameSize).SetColor(31, 41, 55).
		Position(textX, height-storySignatureStampNameTop*pdfsign.Millimeter)
	app.Text(signedAt.Format("2006-01-02 15:04:05 -07:00")).
		Font(storyFontRegular, 7).SetColor(55, 65, 81).
		Position(textX, height-storySignatureStampDateTop*pdfsign.Millimeter)

	app.Line(7.5*pdfsign.Millimeter, height-storySignatureLineTop*pdfsign.Millimeter,
		width-7.5*pdfsign.Millimeter, height-storySignatureLineTop*pdfsign.Millimeter).
		Width(0.4).
		Stroke(148, 163, 184)

	roleLabel := texts.Requester
	if role == "developer" {
		roleLabel = texts.Developer
	}

	roleX := storyCenteredX(storyFontBold, roleLabel, 9, width)
	app.Text(roleLabel).Font(storyFontBold, 9).SetColor(31, 41, 55).
		Position(roleX, height-storySignatureRoleBaseline*pdfsign.Millimeter)

	nameX := storyCenteredX(storyFontRegular, signerName, 10, width)
	app.Text(signerName).Font(storyFontRegular, 10).SetColor(31, 41, 55).
		Position(nameX, height-storySignatureNameBaseline*pdfsign.Millimeter)

	return app
}

// storySignaturePosition returns the PDF user-space position of a role's signature area. The area
// starts at signatureTop in fpdf coordinates (millimetres from the top); pdfsign places appearances
// from the bottom-left corner.
func storySignaturePosition(role string, signatureTop float64) (float64, float64) {
	x := storySignatureBoxX1
	if role == storyRoleDeveloper {
		x = storySignatureBoxX2
	}

	y := storyPageHeight - signatureTop - storySignatureBoxH

	return x * pdfsign.Millimeter, y * pdfsign.Millimeter
}
