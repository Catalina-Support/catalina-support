package services

import (
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

const (
	maxStoryTitleRunes    = 200
	maxStoryContentRunes  = 20000
	storyRoleRequester    = "requester"
	storyRoleDeveloper    = "developer"
	storySignatureName    = "signed.pdf"
	storyBaseDocumentName = "base.pdf"
)

// StoryProgress is the done/total count shown on a Kanban card.
type StoryProgress struct {
	Done  int
	Total int
}

// StoryProgress returns the story progress for the requested ticket numbers. Tickets without stories
// are absent from the map.
func (s *Service) StoryProgress(numbers []string) (map[string]StoryProgress, error) {
	result := make(map[string]StoryProgress)
	if s.stories == nil || len(numbers) == 0 {
		return result, nil
	}

	rows, err := s.stories.Progress(numbers)
	if err != nil {
		return nil, err
	}
	for number, progress := range rows {
		result[number] = StoryProgress{Done: progress.Done, Total: progress.Total}
	}

	return result, nil
}

// StoryInput is what the screen sends when creating or editing a story.
type StoryInput struct {
	Title              string
	Role               string
	Want               string
	Reason             string
	AcceptanceCriteria string
}

// StoryCapabilities is the view of the rules the screen uses to offer actions.
type StoryCapabilities struct {
	CanEdit       bool
	CanDelete     bool
	CanToggleDone bool
	CanSign       bool
	CanRevoke     bool
}

// StorySignature is one signature and the certificate data recorded with it.
type StorySignature struct {
	ID                    int64
	DocumentID            int64
	DocumentVersion       int
	Signer                *auth.Account
	SignerRole            string
	CertificateSubject    string
	CertificateIssuer     string
	CertificateSerial     string
	CertificateThumbprint string
	CertificateValidFrom  time.Time
	CertificateValidTo    time.Time
	SignedAt              time.Time
	RevokedAt             *time.Time
	RevokedBy             *auth.Account
	RevocationComment     string
	CanDownload           bool
}

// StoryList is the list endpoint's answer: the stories and whether the actor may create one.
type StoryList struct {
	Stories   []Story
	CanCreate bool
}

// Story is a user story as the detail screen reads it.
type Story struct {
	ID                     int64
	TicketID               int64
	Code                   string
	Title                  string
	Role                   string
	Want                   string
	Reason                 string
	AcceptanceCriteria     string
	Done                   bool
	Locked                 bool
	SignedByRequester      bool
	SignedByDeveloper      bool
	CurrentDocumentVersion int
	CreatedAt              time.Time
	UpdatedAt              time.Time
	Signatures             []StorySignature
	Capabilities           StoryCapabilities
}

// Stories returns the stories of a Development ticket that the actor can see.
func (s *Service) Stories(number string, actor auth.Identity) (StoryList, error) {
	if s.stories == nil {
		return StoryList{}, ErrStoryUnavailable
	}

	main, err := s.storyTicket(number, actor)
	if err != nil {
		return StoryList{}, err
	}
	if !canViewStories(actor, main) {
		return StoryList{}, ErrTicketNotFound
	}

	stories, err := s.stories.ListByTicket(main.ID)
	if err != nil {
		return StoryList{}, err
	}

	storyIDs := make([]int64, 0, len(stories))
	for _, story := range stories {
		storyIDs = append(storyIDs, story.ID)
	}

	documents, err := s.stories.DocumentsByStoryIDs(storyIDs)
	if err != nil {
		return StoryList{}, err
	}
	documentIDs := make([]int64, 0, len(documents))
	for _, document := range documents {
		documentIDs = append(documentIDs, document.ID)
	}

	signatures, err := s.stories.SignaturesByDocumentIDs(documentIDs)
	if err != nil {
		return StoryList{}, err
	}

	accountIDs := make([]int64, 0)
	for _, signature := range signatures {
		accountIDs = append(accountIDs, signature.SignerID)
		if signature.RevokedByID != nil {
			accountIDs = append(accountIDs, *signature.RevokedByID)
		}
	}
	accounts := map[int64]auth.Account{}
	if len(accountIDs) > 0 {
		accounts, err = s.accounts.ByIDs(accountIDs)
		if err != nil {
			return StoryList{}, err
		}
	}

	return StoryList{
		Stories:   buildStories(main, actor, stories, documents, signatures, accounts, s.isAdministrator(actor)),
		CanCreate: canManageStories(actor) && main.State != repositories.StateClosed,
	}, nil
}

func (s *Service) isAdministrator(actor auth.Identity) bool { return actor.IsAdministrator() }

// CreateStory adds a story to a Development ticket.
func (s *Service) CreateStory(number string, input StoryInput, actor auth.Identity) (Story, error) {
	main, err := s.storyTicketForManage(number, actor)
	if err != nil {
		return Story{}, err
	}

	input, err = validatedStoryInput(input)
	if err != nil {
		return Story{}, err
	}
	now := s.now()
	story := repositories.Story{
		TicketID:           main.ID,
		Title:              input.Title,
		Role:               input.Role,
		Want:               input.Want,
		Reason:             input.Reason,
		AcceptanceCriteria: input.AcceptanceCriteria,
		CreatedByID:        storyActorID(actor),
		UpdatedByID:        storyActorID(actor),
		CreatedAt:          now,
		UpdatedAt:          now,
	}

	err = s.stories.DB().Transaction(func(tx *gorm.DB) error {
		if err := s.lockOpenStoryTicket(tx, main.ID); err != nil {
			return err
		}
		sequence, err := s.stories.NextSequence(tx, main.ID)
		if err != nil {
			return err
		}
		story.Sequence = sequence
		return s.stories.CreateStory(tx, &story)
	})
	if err != nil {
		return Story{}, err
	}

	return s.storyResult(number, story.ID, actor)
}

// EditStory changes the signed content of a story. It is refused while signatures are current.
func (s *Service) EditStory(number string, id int64, input StoryInput, actor auth.Identity) (Story, error) {
	main, err := s.storyTicketForManage(number, actor)
	if err != nil {
		return Story{}, err
	}

	input, err = validatedStoryInput(input)
	if err != nil {
		return Story{}, err
	}

	err = s.stories.DB().Transaction(func(tx *gorm.DB) error {
		if err := s.lockOpenStoryTicket(tx, main.ID); err != nil {
			return err
		}
		story, err := s.lockStoryOfTicket(tx, main.ID, id)
		if err != nil {
			return err
		}
		locked, err := s.storyHasCurrentSignatures(tx, story.ID)
		if err != nil {
			return err
		}
		if locked {
			return ErrStoryLocked
		}

		story.Title = input.Title
		story.Role = input.Role
		story.Want = input.Want
		story.Reason = input.Reason
		story.AcceptanceCriteria = input.AcceptanceCriteria
		story.UpdatedByID = storyActorID(actor)
		story.UpdatedAt = s.now()

		return s.stories.SaveStory(tx, &story)
	})
	if err != nil {
		return Story{}, err
	}

	return s.storyResult(number, id, actor)
}

// SetStoryDone marks or unmarks a story as done. It is refused while signatures are current.
func (s *Service) SetStoryDone(number string, id int64, done bool, actor auth.Identity) (Story, error) {
	main, err := s.storyTicketForManage(number, actor)
	if err != nil {
		return Story{}, err
	}

	err = s.stories.DB().Transaction(func(tx *gorm.DB) error {
		if err := s.lockOpenStoryTicket(tx, main.ID); err != nil {
			return err
		}
		story, err := s.lockStoryOfTicket(tx, main.ID, id)
		if err != nil {
			return err
		}
		locked, err := s.storyHasCurrentSignatures(tx, story.ID)
		if err != nil {
			return err
		}
		if locked {
			return ErrStoryLocked
		}

		story.Done = done
		story.UpdatedByID = storyActorID(actor)
		story.UpdatedAt = s.now()

		return s.stories.SaveStory(tx, &story)
	})
	if err != nil {
		return Story{}, err
	}

	return s.storyResult(number, id, actor)
}

// DeleteStory removes a story that never had a document or a signature.
func (s *Service) DeleteStory(number string, id int64, actor auth.Identity) error {
	main, err := s.storyTicketForManage(number, actor)
	if err != nil {
		return err
	}

	return s.stories.DB().Transaction(func(tx *gorm.DB) error {
		if err := s.lockOpenStoryTicket(tx, main.ID); err != nil {
			return err
		}
		story, err := s.lockStoryOfTicket(tx, main.ID, id)
		if err != nil {
			return err
		}
		locked, err := s.storyHasCurrentSignatures(tx, story.ID)
		if err != nil {
			return err
		}
		if locked {
			return ErrStoryLocked
		}
		hasDocument, err := s.stories.HasAnyDocument(tx, story.ID)
		if err != nil {
			return err
		}
		if hasDocument {
			return ErrStoryHasSignatures
		}

		return s.stories.DeleteStory(tx, story.ID)
	})
}

// StoryPDF generates the preview of the story's current content. It is unsigned and is not stored.
func (s *Service) StoryPDF(number string, id int64, actor auth.Identity) ([]byte, error) {
	main, err := s.storyTicket(number, actor)
	if err != nil {
		return nil, err
	}
	if !canViewStories(actor, main) {
		return nil, ErrTicketNotFound
	}
	story, err := s.storyByID(s.stories.DB(), main.ID, id, false)
	if err != nil {
		return nil, err
	}

	requesterName, developerName := s.storySignerNames(main)
	file, err := generateStoryPDF(
		main.Number,
		storyContentOf(story, storyCode(main.Number, story.Sequence)),
		story.Done,
		story.CreatedAt,
		story.UpdatedAt,
		0,
		s.languageGlobal(),
		s.timeZoneName(),
		requesterName,
		developerName,
		s.storyLogo(),
	)
	if err != nil {
		return nil, err
	}

	return file.Bytes, nil
}

// SignStory signs the story's PDF with the uploaded PKCS#12 certificate. The certificate file and
// password are used in memory and never stored. One request can add both role signatures when the
// same account is both requester and assignee.
func (s *Service) SignStory(number string, id int64, file io.Reader, filename, password string, actor auth.Identity) (Story, error) {
	main, err := s.storyTicketForSign(number, actor)
	if err != nil {
		return Story{}, err
	}
	if main.State == repositories.StateClosed {
		return Story{}, ErrClosed
	}
	if _, err := s.storyByID(s.stories.DB(), main.ID, id, false); err != nil {
		return Story{}, err
	}

	now := s.now()
	signedAt := now.In(s.storyLocation())
	certificate, err := s.parseStoryCertificate(file, filename, password, now)
	if err != nil {
		return Story{}, err
	}

	texts := storyPDFTextsFor(s.languageGlobal())
	var createdFiles []string

	err = s.stories.DB().Transaction(func(tx *gorm.DB) error {
		lockedTicket, err := s.tickets.ByIDForUpdate(tx, main.ID)
		if err != nil {
			return err
		}
		if err := storyTicketOpenAndDevelopment(lockedTicket); err != nil {
			return err
		}
		lockedStory, err := s.lockStoryOfTicket(tx, lockedTicket.ID, id)
		if err != nil {
			return err
		}

		latest, hasLatest, err := s.stories.LatestDocument(tx, lockedStory.ID)
		if err != nil {
			return err
		}
		var current []repositories.StorySignature
		if hasLatest {
			current, err = s.stories.CurrentSignatures(tx, latest.ID)
			if err != nil {
				return err
			}
		}

		roles := s.missingStoryRoles(actor, lockedTicket, current)
		if len(roles) == 0 {
			return ErrStorySignatureAlready
		}

		var document repositories.StoryDocument
		var pdfBytes []byte
		expected := len(current)

		if hasLatest && len(current) > 0 {
			document = latest
			last := current[len(current)-1]
			pdfBytes, err = os.ReadFile(s.pathOf(last.SignedPDFStoredName))
			if err != nil {
				return err
			}
		} else {
			version := 1
			if hasLatest {
				version = latest.Version + 1
			}
			content := storyContentOf(lockedStory, storyCode(lockedTicket.Number, lockedStory.Sequence))
			snapshot, contentHash, err := contentSnapshot(content)
			if err != nil {
				return err
			}
			requesterName, developerName := s.storySignerNames(lockedTicket)
			generated, err := generateStoryPDF(
				lockedTicket.Number,
				content,
				lockedStory.Done,
				lockedStory.CreatedAt,
				lockedStory.UpdatedAt,
				version,
				s.languageGlobal(),
				s.timeZoneName(),
				requesterName,
				developerName,
				s.storyLogo(),
			)
			if err != nil {
				return err
			}

			folder := storyFolderOf(lockedTicket, lockedStory.ID, version)
			baseStored, baseHash, err := s.saveGeneratedFile(generated.Bytes, storyBaseDocumentName, folder)
			if err != nil {
				return err
			}
			createdFiles = append(createdFiles, baseStored)

			document = repositories.StoryDocument{
				StoryID:           lockedStory.ID,
				Version:           version,
				ContentSnapshot:   snapshot,
				ContentHash:       contentHash,
				BasePDFStoredName: baseStored,
				BasePDFHash:       baseHash,
				SignaturePage:     generated.SignaturePage,
				SignatureTop:      generated.SignatureTop,
				CreatedAt:         now,
			}
			if err := s.stories.CreateDocument(tx, &document); err != nil {
				return err
			}
			pdfBytes = generated.Bytes
		}

		for _, role := range roles {
			payload := qrPayload(texts, lockedTicket.Number, lockedStory.ID, actor.FullName(), role, signedAt, document.Version, certificate.Thumbprint)
			qrPNG, qrHash, err := qrImage(payload, 256)
			if err != nil {
				return err
			}
			appearance := signatureAppearance(role, actor.FullName(), signedAt, qrPNG, qrHash, texts)
			x, y := storySignaturePosition(role, document.SignatureTop)
			signed, err := signStoryPDFBytes(pdfBytes, document.SignaturePage, certificate, appearance, x, y, actor.FullName(), texts.SignatureReason)
			if err != nil {
				return err
			}
			expected++
			if err := verifyStoryPDF(signed, expected); err != nil {
				return err
			}
			folder := storyFolderOf(lockedTicket, lockedStory.ID, document.Version)
			signedStored, signedHash, err := s.saveGeneratedFile(signed, storySignatureName, folder)
			if err != nil {
				return err
			}
			createdFiles = append(createdFiles, signedStored)

			signature := repositories.StorySignature{
				DocumentID:            document.ID,
				SignerID:              actor.ID,
				SignerRole:            role,
				CertificateSubject:    certificate.Subject,
				CertificateIssuer:     certificate.Issuer,
				CertificateSerial:     certificate.Serial,
				CertificateThumbprint: certificate.Thumbprint,
				CertificateValidFrom:  certificate.ValidFrom,
				CertificateValidTo:    certificate.ValidTo,
				SignedPDFStoredName:   signedStored,
				SignedPDFHash:         signedHash,
				SignedAt:              now,
			}
			if err := s.stories.CreateSignature(tx, &signature); err != nil {
				return err
			}
			pdfBytes = signed
		}

		return nil
	})
	if err != nil {
		for _, name := range createdFiles {
			s.deleteFile(name)
		}
		return Story{}, err
	}

	return s.storyResult(number, id, actor)
}

// RevokeStorySignatures revokes all current signatures with one administrator comment. Signed PDFs
// stay in place; the next signature starts a new document version.
func (s *Service) RevokeStorySignatures(number string, id int64, comment string, actor auth.Identity) (Story, error) {
	main, err := s.storyTicketForAdmin(number, actor)
	if err != nil {
		return Story{}, err
	}
	comment = strings.TrimSpace(comment)
	if comment == "" {
		return Story{}, ErrStoryRevocationComment
	}

	err = s.stories.DB().Transaction(func(tx *gorm.DB) error {
		lockedTicket, err := s.tickets.ByIDForUpdate(tx, main.ID)
		if err != nil {
			return err
		}
		if err := storyTicketOpenAndDevelopment(lockedTicket); err != nil {
			return err
		}
		if _, err := s.lockStoryOfTicket(tx, lockedTicket.ID, id); err != nil {
			return err
		}

		rows, err := s.stories.RevokeCurrentSignatures(tx, id, s.now(), storyActorID(actor), comment)
		if err != nil {
			return err
		}
		if rows == 0 {
			return ErrStorySignatureNone
		}

		return nil
	})
	if err != nil {
		return Story{}, err
	}

	return s.storyResult(number, id, actor)
}

// StorySignatureFile returns the cumulative signed PDF for one signature.
func (s *Service) StorySignatureFile(number string, id int64, signatureID int64, actor auth.Identity) ([]byte, error) {
	main, err := s.storyTicket(number, actor)
	if err != nil {
		return nil, err
	}
	if !canViewStories(actor, main) {
		return nil, ErrTicketNotFound
	}
	story, err := s.storyByID(s.stories.DB(), main.ID, id, false)
	if err != nil {
		return nil, err
	}
	signature, err := s.stories.SignatureByID(signatureID)
	if err != nil {
		return nil, err
	}
	document, err := s.stories.DocumentByID(signature.DocumentID)
	if err != nil {
		return nil, err
	}
	if document.StoryID != story.ID {
		return nil, ErrStorySignatureNotFound
	}
	if !canDownloadSignedPDF(actor, main, signature) {
		return nil, ErrForbidden
	}

	return os.ReadFile(s.pathOf(signature.SignedPDFStoredName))
}

func (s *Service) storyResult(number string, id int64, actor auth.Identity) (Story, error) {
	list, err := s.Stories(number, actor)
	if err != nil {
		return Story{}, err
	}
	for _, story := range list.Stories {
		if story.ID == id {
			return story, nil
		}
	}

	return Story{}, ErrStoryNotFound
}

func (s *Service) storyByID(db *gorm.DB, ticketID, storyID int64, lock bool) (repositories.Story, error) {
	var story repositories.Story
	var err error
	if lock {
		story, err = s.stories.StoryForUpdate(db, storyID)
	} else {
		story, err = s.stories.StoryByID(storyID)
	}
	if err != nil {
		return repositories.Story{}, err
	}
	if story.TicketID != ticketID {
		return repositories.Story{}, ErrStoryNotFound
	}

	return story, nil
}

func (s *Service) lockStoryOfTicket(tx *gorm.DB, ticketID, storyID int64) (repositories.Story, error) {
	return s.storyByID(tx, ticketID, storyID, true)
}

func (s *Service) lockOpenStoryTicket(tx *gorm.DB, ticketID int64) error {
	ticket, err := s.tickets.ByIDForUpdate(tx, ticketID)
	if err != nil {
		return err
	}

	return storyTicketOpenAndDevelopment(ticket)
}

func storyTicketOpenAndDevelopment(ticket repositories.Ticket) error {
	if ticket.RequestType != "development" {
		return ErrStoryUnavailable
	}
	if ticket.State == repositories.StateClosed {
		return ErrClosed
	}

	return nil
}

func (s *Service) storyHasCurrentSignatures(tx *gorm.DB, storyID int64) (bool, error) {
	return s.stories.HasCurrentSignatures(tx, storyID)
}

func (s *Service) storySignerNames(ticket repositories.Ticket) (string, string) {
	if s.accounts == nil {
		return "", ""
	}
	ids := []int64{ticket.RequesterID}
	if ticket.AssigneeID != nil {
		ids = append(ids, *ticket.AssigneeID)
	}
	accounts, err := s.accounts.ByIDs(ids)
	if err != nil {
		return "", ""
	}
	requester := ""
	if account, ok := accounts[ticket.RequesterID]; ok {
		requester = account.FullName()
	}
	developer := ""
	if ticket.AssigneeID != nil {
		if account, ok := accounts[*ticket.AssigneeID]; ok {
			developer = account.FullName()
		}
	}
	return requester, developer
}

func (s *Service) storyTicket(number string, actor auth.Identity) (repositories.Ticket, error) {
	main, isInternal, _, err := s.byNumber(number)
	if err != nil {
		return repositories.Ticket{}, err
	}
	if isInternal || main.RequestType != "development" {
		return repositories.Ticket{}, ErrStoryUnavailable
	}
	if !canViewStories(actor, main) {
		return repositories.Ticket{}, ErrTicketNotFound
	}

	return main, nil
}

func (s *Service) storyTicketForManage(number string, actor auth.Identity) (repositories.Ticket, error) {
	main, err := s.storyTicket(number, actor)
	if err != nil {
		return repositories.Ticket{}, err
	}
	if !canManageStories(actor) {
		return repositories.Ticket{}, ErrForbidden
	}

	return main, nil
}

func (s *Service) storyTicketForAdmin(number string, actor auth.Identity) (repositories.Ticket, error) {
	main, err := s.storyTicket(number, actor)
	if err != nil {
		return repositories.Ticket{}, err
	}
	if !actor.IsAdministrator() {
		return repositories.Ticket{}, ErrForbidden
	}

	return main, nil
}

func (s *Service) storyTicketForSign(number string, actor auth.Identity) (repositories.Ticket, error) {
	main, err := s.storyTicket(number, actor)
	if err != nil {
		return repositories.Ticket{}, err
	}
	if !isStorySigner(actor, main) {
		return repositories.Ticket{}, ErrForbidden
	}

	return main, nil
}

func canViewStories(actor auth.Identity, ticket repositories.Ticket) bool {
	if actor.IsAdministrator() {
		return true
	}
	if ticket.RequestType != "development" {
		return false
	}
	switch actor.Role {
	case auth.RoleSupport, auth.RoleDevelopment:
		return true
	case auth.RoleUser:
		return actor.ID == ticket.RequesterID
	default:
		return false
	}
}

func canManageStories(actor auth.Identity) bool {
	return actor.IsAdministrator() || actor.Role == auth.RoleDevelopment
}

func isStorySigner(actor auth.Identity, ticket repositories.Ticket) bool {
	if actor.ID == ticket.RequesterID {
		return true
	}
	return ticket.AssigneeID != nil && actor.ID == *ticket.AssigneeID
}

func (s *Service) missingStoryRoles(actor auth.Identity, ticket repositories.Ticket, current []repositories.StorySignature) []string {
	roles := make(map[string]bool)
	if actor.ID == ticket.RequesterID {
		roles[storyRoleRequester] = true
	}
	if ticket.AssigneeID != nil && actor.ID == *ticket.AssigneeID {
		roles[storyRoleDeveloper] = true
	}
	for _, signature := range current {
		delete(roles, signature.SignerRole)
	}

	missing := make([]string, 0, 2)
	for _, role := range []string{storyRoleRequester, storyRoleDeveloper} {
		if roles[role] {
			missing = append(missing, role)
		}
	}

	return missing
}

func storyRolesFor(actor auth.Identity, ticket repositories.Ticket) []string {
	roles := make([]string, 0, 2)
	if actor.ID == ticket.RequesterID {
		roles = append(roles, storyRoleRequester)
	}
	if ticket.AssigneeID != nil && actor.ID == *ticket.AssigneeID {
		roles = append(roles, storyRoleDeveloper)
	}

	return roles
}

// storyCode is the human-readable identifier: the ticket number and the per-ticket sequence.
func storyCode(ticketNumber string, sequence int) string {
	if sequence <= 0 {
		return ""
	}
	return fmt.Sprintf("%s-%02d", ticketNumber, sequence)
}

func buildStories(ticket repositories.Ticket, actor auth.Identity, stories []repositories.Story, documents []repositories.StoryDocument, signatures []repositories.StorySignature, accounts map[int64]auth.Account, administrator bool) []Story {
	documentsByStory := make(map[int64][]repositories.StoryDocument)
	for _, document := range documents {
		documentsByStory[document.StoryID] = append(documentsByStory[document.StoryID], document)
	}
	signaturesByDocument := make(map[int64][]repositories.StorySignature)
	for _, signature := range signatures {
		signaturesByDocument[signature.DocumentID] = append(signaturesByDocument[signature.DocumentID], signature)
	}

	open := ticket.State != repositories.StateClosed
	manage := actor.IsAdministrator() || actor.Role == auth.RoleDevelopment
	result := make([]Story, 0, len(stories))

	for _, story := range stories {
		storyDocuments := documentsByStory[story.ID]
		versions := make(map[int64]int, len(storyDocuments))
		var latest repositories.StoryDocument
		for _, document := range storyDocuments {
			versions[document.ID] = document.Version
			if document.Version > latest.Version {
				latest = document
			}
		}

		currentRoles := make(map[string]bool)
		locked := false
		output := Story{
			ID:                     story.ID,
			TicketID:               story.TicketID,
			Code:                   storyCode(ticket.Number, story.Sequence),
			Title:                  story.Title,
			Role:                   story.Role,
			Want:                   story.Want,
			Reason:                 story.Reason,
			AcceptanceCriteria:     story.AcceptanceCriteria,
			Done:                   story.Done,
			CurrentDocumentVersion: latest.Version,
			CreatedAt:              story.CreatedAt,
			UpdatedAt:              story.UpdatedAt,
			Signatures:             make([]StorySignature, 0),
		}

		for _, document := range storyDocuments {
			for _, signature := range signaturesByDocument[document.ID] {
				current := signature.RevokedAt == nil
				if current {
					locked = true
					if document.ID == latest.ID {
						currentRoles[signature.SignerRole] = true
					}
				}
				output.Signatures = append(output.Signatures, storySignatureOutput(signature, document.Version, ticket, actor, accounts))
			}
		}

		output.Locked = locked
		output.SignedByRequester = currentRoles[storyRoleRequester]
		output.SignedByDeveloper = currentRoles[storyRoleDeveloper]
		missing := sMissingRoles(actor, ticket, currentRoles)
		output.Capabilities = StoryCapabilities{
			CanEdit:       manage && open && !locked,
			CanDelete:     manage && open && len(storyDocuments) == 0,
			CanToggleDone: manage && open && !locked,
			CanSign:       open && len(missing) > 0,
			CanRevoke:     administrator && open && locked,
		}
		result = append(result, output)
	}

	return result
}

func sMissingRoles(actor auth.Identity, ticket repositories.Ticket, current map[string]bool) []string {
	roles := storyRolesFor(actor, ticket)
	missing := make([]string, 0, len(roles))
	for _, role := range roles {
		if !current[role] {
			missing = append(missing, role)
		}
	}

	return missing
}

func storySignatureOutput(signature repositories.StorySignature, documentVersion int, ticket repositories.Ticket, actor auth.Identity, accounts map[int64]auth.Account) StorySignature {
	var signer *auth.Account
	if account, exists := accounts[signature.SignerID]; exists {
		value := account
		signer = &value
	}
	var revokedBy *auth.Account
	if signature.RevokedByID != nil {
		if account, exists := accounts[*signature.RevokedByID]; exists {
			value := account
			revokedBy = &value
		}
	}
	comment := ""
	if signature.RevocationComment != nil {
		comment = *signature.RevocationComment
	}

	return StorySignature{
		ID:                    signature.ID,
		DocumentID:            signature.DocumentID,
		DocumentVersion:       documentVersion,
		Signer:                signer,
		SignerRole:            signature.SignerRole,
		CertificateSubject:    signature.CertificateSubject,
		CertificateIssuer:     signature.CertificateIssuer,
		CertificateSerial:     signature.CertificateSerial,
		CertificateThumbprint: signature.CertificateThumbprint,
		CertificateValidFrom:  signature.CertificateValidFrom,
		CertificateValidTo:    signature.CertificateValidTo,
		SignedAt:              signature.SignedAt,
		RevokedAt:             signature.RevokedAt,
		RevokedBy:             revokedBy,
		RevocationComment:     comment,
		CanDownload:           canDownloadSignedPDF(actor, ticket, signature),
	}
}

func canDownloadSignedPDF(actor auth.Identity, ticket repositories.Ticket, signature repositories.StorySignature) bool {
	if actor.IsAdministrator() {
		return true
	}
	if actor.ID == ticket.RequesterID {
		return true
	}
	if ticket.AssigneeID != nil && actor.ID == *ticket.AssigneeID {
		return true
	}

	return actor.ID == signature.SignerID
}

func validatedStoryInput(input StoryInput) (StoryInput, error) {
	input.Title = strings.TrimSpace(input.Title)
	if input.Title == "" {
		return StoryInput{}, ErrStoryTitleRequired
	}
	if utf8.RuneCountInString(input.Title) > maxStoryTitleRunes {
		return StoryInput{}, ErrStoryTitleTooLong
	}
	if utf8.RuneCountInString(input.Role) > maxStoryContentRunes ||
		utf8.RuneCountInString(input.Want) > maxStoryContentRunes ||
		utf8.RuneCountInString(input.Reason) > maxStoryContentRunes ||
		utf8.RuneCountInString(input.AcceptanceCriteria) > maxStoryContentRunes {
		return StoryInput{}, ErrStoryContentTooLong
	}

	return input, nil
}

func storyActorID(actor auth.Identity) *int64 {
	if actor.Factory || actor.ID == 0 {
		return nil
	}
	return &actor.ID
}

func storyFolderOf(ticket repositories.Ticket, storyID int64, version int) string {
	return path.Join(foldersOfTicket(ticket.NumberYear, ticket.Number), "stories", fmt.Sprintf("%d", storyID), fmt.Sprintf("v%d", version))
}

func (s *Service) saveGeneratedFile(data []byte, name, folder string) (string, string, error) {
	folderPath := filepath.Join(s.filesPath, filepath.FromSlash(folder))
	if err := os.MkdirAll(folderPath, 0o755); err != nil {
		return "", "", err
	}
	generated, err := nameGenerado(name)
	if err != nil {
		return "", "", err
	}
	stored := path.Join(folder, generated)
	if err := os.WriteFile(s.pathOf(stored), data, 0o600); err != nil {
		return "", "", err
	}

	return stored, hashBytes(data), nil
}

func (s *Service) storyLocation() *time.Location {
	if zone := s.timeZoneName(); zone != "" {
		if location, err := time.LoadLocation(zone); err == nil {
			return location
		}
	}
	return time.UTC
}

func (s *Service) timeZoneName() string {
	if s.timeZone != nil {
		if zone := strings.TrimSpace(s.timeZone.TimeZone()); zone != "" {
			if _, err := time.LoadLocation(zone); err == nil {
				return zone
			}
		}
	}
	return "UTC"
}
