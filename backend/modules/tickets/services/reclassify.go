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

func (s *Service) Reclassify(number string, entrada ReclassifyInput, actor auth.Identity) (Ticket, error) {
	if !actor.IsAdministrator() {
		return Ticket{}, ErrReclassifyForbidden
	}
	razon := strings.TrimSpace(entrada.Reason)
	if razon == "" {
		return Ticket{}, ErrReclassifyReason
	}
	tipo, err := s.TicketTypeByCode(strings.TrimSpace(entrada.RequestType))
	if err != nil {
		return Ticket{}, err
	}
	if !tipo.Active {
		return Ticket{}, ErrTicketTypeInactive
	}
	var sistema *repositories.System
	var categoria repositories.TicketCategory
	if tipo.Code == "desarrollo" {
		if entrada.SystemID == nil {
			return Ticket{}, ErrSystemRequired
		}
		elegido, err := s.sistemaActivo(*entrada.SystemID)
		if err != nil {
			return Ticket{}, err
		}
		sistema = &elegido
	} else {
		if entrada.CategoryID == nil {
			return Ticket{}, ErrCategoryRequired
		}
		categoria, err = s.categoriaParaTicket(*entrada.CategoryID)
		if err != nil {
			return Ticket{}, err
		}
	}

	var nuevo repositories.Ticket
	var anterior repositories.Ticket
	var archivosCopiados []string
	err = s.tickets.DB().Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("number = ?", strings.TrimSpace(number)).First(&anterior).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrTicketNotFound
			}
			return err
		}
		if anterior.State == repositories.StateCerrado {
			return ErrReclassifyClosed
		}
		if anterior.RequestType == tipo.Code {
			return ErrReclassifySameType
		}

		ahora := s.now()
		// El interno de un Incidente no puede quedar vivo bajo un principal cerrado.
		interno, hayInterno, err := s.tickets.InternalByTicket(anterior.ID)
		if err != nil {
			return err
		}
		if hayInterno {
			anteriorInterno := interno.State
			if interno.State != repositories.StateResuelto {
				interno.State = repositories.StateResuelto
				interno.ResolvedAt = &ahora
				kind := "reclasificado"
				interno.ResolutionKind = &kind
			}
			interno.ClosedAt = &ahora
			if err := s.tickets.UpdateInternal(tx, interno); err != nil {
				return err
			}
			if anteriorInterno != repositories.StateResuelto {
				if err := s.conversation.AddHistory(tx, repositories.Anotar(
					repositories.DestinoDeInterno(interno.ID), &actor.ID, "reclasificado",
					anteriorInterno, repositories.StateResuelto, "el principal se reclasificó a "+tipo.Code,
				)); err != nil {
					return err
				}
			}
		}

		// Cerrar el viejo: no es una resolución, es una reclasificación.
		anterior.State = repositories.StateCerrado
		anterior.ClosedAt = &ahora
		if err := s.tickets.UpdateTicket(tx, anterior); err != nil {
			return err
		}

		year := s.now().Year()
		secuencia, compuesto, err := s.tickets.SiguienteNumero(tx, tipo.Code, year, tipo.Prefix)
		if err != nil {
			return err
		}

		asignacion := AssignmentRoundRobin
		papel := auth.RoleSoporte
		internos := false
		if tipo.Code == "desarrollo" {
			papel = auth.RoleDesarrollo
			internos = true
		}
		responsable, err := s.repartir(asignacion, papel, internos)
		if err != nil {
			return err
		}

		etiquetas, err := s.categories.TagsByTicket(anterior.ID)
		if err != nil {
			return err
		}
		nuevo, err = s.tickets.CreateTicket(tx, repositories.CreateTicketInput{
			Number:           compuesto,
			RequestType:      tipo.Code,
			PreviousTicketID: &anterior.ID,
			NumberYear:       year,
			NumberSeq:        secuencia,
			Subject:          anterior.Subject,
			Description:      anterior.Description,
			State:            repositories.StateNuevo,
			Priority:         anterior.Priority,
			CategoryID:       idDeCategoriaPtr(categoria, tipo.Code == "incidente"),
			SystemID:         idDeSistema(sistema),
			SubcategoryID:    entrada.SubcategoryID,
			RequesterID:      anterior.RequesterID,
			CreatedByID:      actor.ID,
			AssigneeID:       idDe(responsable),
		})
		if err != nil {
			return err
		}

		if len(etiquetas) > 0 {
			if err := s.categories.ReplaceTags(tx, nuevo.ID, etiquetas, actor.ID); err != nil {
				return err
			}
		}

		// Copiar los adjuntos de la descripción, no los de comentarios.
		adjuntos, err := s.conversation.Attachments(repositories.DestinoDePrincipal(anterior.ID))
		if err != nil {
			return err
		}
		for _, adjunto := range adjuntos {
			if adjunto.CommentID != nil {
				continue
			}
			copiado, err := s.copiarAdjunto(adjunto, nuevo.Number, nuevo.NumberYear)
			if err != nil {
				return err
			}
			archivosCopiados = append(archivosCopiados, copiado.StoredName)
			nuevoID := nuevo.ID
			if _, err := s.conversation.CreateAttachment(tx, repositories.Attachment{
				TicketID:     &nuevoID,
				UploadedByID: actor.ID,
				Filename:     adjunto.Filename,
				StoredName:   copiado.StoredName,
				ContentType:  adjunto.ContentType,
				SizeBytes:    adjunto.SizeBytes,
			}); err != nil {
				return err
			}
		}

		// El primer comentario privado del ticket nuevo enlaza al anterior. Es del Administrador que
		// reclasifica, porque ticket_comments.author_id es obligatorio.
		comentario, err := s.conversation.CreateComment(tx, repositories.Comment{
			TicketID:   &nuevo.ID,
			AuthorID:   actor.ID,
			Body:       fmt.Sprintf(`Ticket anterior: <a href="/tickets/%s">%s</a>`, anterior.Number, anterior.Number),
			Visibility: VisibilityPrivate,
		})
		if err != nil {
			return err
		}

		if err := s.conversation.AddHistory(tx, repositories.Anotar(
			repositories.DestinoDePrincipal(nuevo.ID), &actor.ID, "creado", "", repositories.StateNuevo, "",
		)); err != nil {
			return err
		}
		entradaHistorial := repositories.Anotar(
			repositories.DestinoDePrincipal(nuevo.ID), &actor.ID, "reclasificado_desde",
			"", repositories.StateNuevo, "viene del ticket "+anterior.Number,
		)
		entradaHistorial.CommentID = &comentario.ID
		if err := s.conversation.AddHistory(tx, entradaHistorial); err != nil {
			return err
		}
		if err := s.conversation.AddHistory(tx, repositories.Anotar(
			repositories.DestinoDePrincipal(anterior.ID), &actor.ID, "reclasificado",
			repositories.StateCerrado, repositories.StateCerrado,
			"reclasificado a "+nuevo.Number+": "+razon,
		)); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		for _, nombre := range archivosCopiados {
			_ = os.Remove(s.rutaDe(nombre))
		}
		return Ticket{}, err
	}

	// Aviso al solicitante: ya existe el ticket nuevo.
	s.avisarReclasificacion(anterior, nuevo)
	s.pedirAlMotor(nuevo.Number, TipoSummary, TipoUltimaAccion)
	detalle, err := s.ByNumber(nuevo.Number, actor)
	if err != nil {
		return Ticket{}, err
	}
	return detalle.Ticket, nil
}

// copiarAdjunto duplica el archivo en la carpeta del ticket nuevo con un stored_name nuevo.
func (s *Service) copiarAdjunto(adjunto repositories.Attachment, numero string, year int) (repositories.Attachment, error) {
	origen, err := os.Open(s.rutaDe(adjunto.StoredName))
	if err != nil {
		return repositories.Attachment{}, ErrAttachmentMissing
	}
	defer origen.Close()

	carpeta := carpetasDelTicket(year, numero)
	carpetaCompleta := filepath.Join(s.filesPath, filepath.FromSlash(carpeta))
	if err := os.MkdirAll(carpetaCompleta, 0o755); err != nil {
		return repositories.Attachment{}, err
	}
	generado, err := nombreGenerado(adjunto.Filename)
	if err != nil {
		return repositories.Attachment{}, err
	}
	guardado := path.Join(carpeta, generado)
	destino, err := os.Create(s.rutaDe(guardado))
	if err != nil {
		return repositories.Attachment{}, err
	}
	defer destino.Close()
	if _, err := io.Copy(destino, origen); err != nil {
		_ = os.Remove(s.rutaDe(guardado))
		return repositories.Attachment{}, err
	}
	return repositories.Attachment{Filename: adjunto.Filename, StoredName: guardado, ContentType: adjunto.ContentType, SizeBytes: adjunto.SizeBytes}, nil
}
