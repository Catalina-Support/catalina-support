package services

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

// Reclassify is the only operation that changes a ticket's request type. It never edits the type of
// the existing row: it closes it and creates a new ticket with the target type and number, linked by
// previous_ticket_id. The original number is immutable.
type ReclassifyInput struct {
	RequestType   string
	Reason        string
	SystemID      *int64
	CategoryID    *int64
	SubcategoryID *int64
}

func (s *Service) Reclassify(number string, input ReclassifyInput, actor auth.Identity) (Ticket, error) {
	if !actor.IsAdministrator() {
		return Ticket{}, ErrReclassifyForbidden
	}
	razon := strings.TrimSpace(input.Reason)
	if razon == "" {
		return Ticket{}, ErrReclassifyReason
	}
	kind, err := s.TicketTypeByCode(strings.TrimSpace(input.RequestType))
	if err != nil {
		return Ticket{}, err
	}
	if !kind.Active {
		return Ticket{}, ErrTicketTypeInactive
	}
	var system *repositories.System
	var category repositories.TicketCategory
	if kind.Code == "development" {
		if input.SystemID == nil {
			return Ticket{}, ErrSystemRequired
		}
		elegido, err := s.systemActive(*input.SystemID)
		if err != nil {
			return Ticket{}, err
		}
		system = &elegido
	} else {
		if input.CategoryID == nil {
			return Ticket{}, ErrCategoryRequired
		}
		category, err = s.categoryToTicket(*input.CategoryID)
		if err != nil {
			return Ticket{}, err
		}
	}

	var nuevo repositories.Ticket
	var previous repositories.Ticket
	var filesCopiados []string
	err = s.tickets.DB().Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("number = ?", strings.TrimSpace(number)).First(&previous).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrTicketNotFound
			}
			return err
		}
		if previous.State == repositories.StateClosed {
			return ErrReclassifyClosed
		}
		if previous.RequestType == kind.Code {
			return ErrReclassifySameType
		}

		now := s.now()
		// The internal ticket of an Incident cannot remain alive under a closed main ticket.
		internal, there_isInternal, err := s.tickets.InternalByTicket(previous.ID)
		if err != nil {
			return err
		}
		if there_isInternal {
			previousInternal := internal.State
			if internal.State != repositories.StateResolved {
				internal.State = repositories.StateResolved
				internal.ResolvedAt = &now
				kind := "reclassified"
				internal.ResolutionKind = &kind
			}
			internal.ClosedAt = &now
			if err := s.tickets.UpdateInternal(tx, internal); err != nil {
				return err
			}
			if previousInternal != repositories.StateResolved {
				if err := s.conversation.AddHistory(tx, repositories.Anotar(
					repositories.DestinationOfInternal(internal.ID), &actor.ID, "reclassified",
					previousInternal, repositories.StateResolved, "el principal se reclasificó a "+kind.Code,
				)); err != nil {
					return err
				}
			}
		}

		// Close the old one: it is not a resolution, it is a reclassification.
		previous.State = repositories.StateClosed
		previous.ClosedAt = &now
		if err := s.tickets.UpdateTicket(tx, previous); err != nil {
			return err
		}

		year := s.now().Year()
		secuencia, compuesto, err := s.tickets.NextNumber(tx, kind.Code, year, kind.Prefix)
		if err != nil {
			return err
		}

		asignacion := AssignmentRoundRobin
		role := auth.RoleSupport
		internals := false
		if kind.Code == "development" {
			role = auth.RoleDevelopment
			internals = true
		}
		responsable, err := s.repartir(asignacion, role, internals)
		if err != nil {
			return err
		}

		tags, err := s.categories.TagsByTicket(previous.ID)
		if err != nil {
			return err
		}
		nuevo, err = s.tickets.CreateTicket(tx, repositories.CreateTicketInput{
			Number:           compuesto,
			RequestType:      kind.Code,
			PreviousTicketID: &previous.ID,
			NumberYear:       year,
			NumberSeq:        secuencia,
			Subject:          previous.Subject,
			Description:      previous.Description,
			State:            repositories.StateNew,
			Priority:         previous.Priority,
			CategoryID:       idOfCategoryPtr(category, kind.Code == "incident"),
			SystemID:         idOfSystem(system),
			SubcategoryID:    input.SubcategoryID,
			RequesterID:      previous.RequesterID,
			CreatedByID:      actor.ID,
			AssigneeID:       idOf(responsable),
		})
		if err != nil {
			return err
		}

		if len(tags) > 0 {
			if err := s.categories.ReplaceTags(tx, nuevo.ID, tags, actor.ID); err != nil {
				return err
			}
		}

		// Copy the description attachments, not the comment ones.
		attachments, err := s.conversation.Attachments(repositories.DestinationOfMain(previous.ID))
		if err != nil {
			return err
		}
		for _, attachment := range attachments {
			if attachment.CommentID != nil {
				continue
			}
			copiado, err := s.copiarAttachment(attachment, nuevo.Number, nuevo.NumberYear)
			if err != nil {
				return err
			}
			filesCopiados = append(filesCopiados, copiado.StoredName)
			newID := nuevo.ID
			if _, err := s.conversation.CreateAttachment(tx, repositories.Attachment{
				TicketID:     &newID,
				UploadedByID: actor.ID,
				Filename:     attachment.Filename,
				StoredName:   copiado.StoredName,
				ContentType:  attachment.ContentType,
				SizeBytes:    attachment.SizeBytes,
			}); err != nil {
				return err
			}
		}

		// The first private comment of the new ticket links to the previous one. It belongs to the Administrator who
		// reclassifies, because ticket_comments.author_id is mandatory.
		comment, err := s.conversation.CreateComment(tx, repositories.Comment{
			TicketID:   &nuevo.ID,
			AuthorID:   actor.ID,
			Body:       fmt.Sprintf(`Ticket anterior: <a href="/tickets/%s">%s</a>`, previous.Number, previous.Number),
			Visibility: VisibilityPrivate,
		})
		if err != nil {
			return err
		}

		if err := s.conversation.AddHistory(tx, repositories.Anotar(
			repositories.DestinationOfMain(nuevo.ID), &actor.ID, "created", "", repositories.StateNew, "",
		)); err != nil {
			return err
		}
		inputHistory := repositories.Anotar(
			repositories.DestinationOfMain(nuevo.ID), &actor.ID, "reclasificado_desde",
			"", repositories.StateNew, "viene del ticket "+previous.Number,
		)
		inputHistory.CommentID = &comment.ID
		if err := s.conversation.AddHistory(tx, inputHistory); err != nil {
			return err
		}
		if err := s.conversation.AddHistory(tx, repositories.Anotar(
			repositories.DestinationOfMain(previous.ID), &actor.ID, "reclassified",
			repositories.StateClosed, repositories.StateClosed,
			"reclasificado a "+nuevo.Number+": "+razon,
		)); err != nil {
			return err
		}
		return s.recordSLAMilestone(tx, previous, repositories.StateClosed, now)
	})
	if err != nil {
		for _, name := range filesCopiados {
			_ = os.Remove(s.pathOf(name))
		}
		return Ticket{}, err
	}

	// Notice to the requester: the new ticket already exists.
	s.avisarReclasificacion(previous, nuevo)
	s.requestToEngine(nuevo.Number, KindSummary, KindLastAction)
	detail, err := s.ByNumber(nuevo.Number, actor)
	if err != nil {
		return Ticket{}, err
	}
	return detail.Ticket, nil
}

// copiarAttachment duplicates the file in the new ticket's folder with a new stored_name.
func (s *Service) copiarAttachment(attachment repositories.Attachment, number string, year int) (repositories.Attachment, error) {
	origin, err := os.Open(s.pathOf(attachment.StoredName))
	if err != nil {
		return repositories.Attachment{}, ErrAttachmentMissing
	}
	defer origin.Close()

	folder := foldersOfTicket(year, number)
	folderCompleta := filepath.Join(s.filesPath, filepath.FromSlash(folder))
	if err := os.MkdirAll(folderCompleta, 0o755); err != nil {
		return repositories.Attachment{}, err
	}
	generado, err := nameGenerado(attachment.Filename)
	if err != nil {
		return repositories.Attachment{}, err
	}
	guardado := path.Join(folder, generado)
	destination, err := os.Create(s.pathOf(guardado))
	if err != nil {
		return repositories.Attachment{}, err
	}
	defer destination.Close()
	if _, err := io.Copy(destination, origin); err != nil {
		_ = os.Remove(s.pathOf(guardado))
		return repositories.Attachment{}, err
	}
	return repositories.Attachment{Filename: attachment.Filename, StoredName: guardado, ContentType: attachment.ContentType, SizeBytes: attachment.SizeBytes}, nil
}
