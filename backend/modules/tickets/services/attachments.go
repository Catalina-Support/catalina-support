package services

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"mime/multipart"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"gorm.io/gorm"

	"catalina-support/backend/modules/tickets/repositories"
	"catalina-support/backend/shared/auth"
)

// AttachmentFile is an attachment ready to download: its data and how to read it.
//
// The file **is not loaded into memory**: it is returned open and whoever responds copies it to the response,
// so a 25 MB file does not take 25 MB of memory per download.
type AttachmentFile struct {
	Attachment
	// Inline says whether it can be previewed inside the ticket. What cannot, is always downloaded.
	Inline bool
	// Reader is the open file. Whoever requests it **must close it**.
	Reader io.ReadCloser
}

// Attach stores an attachment on a ticket.
//
// Attachments follow the same rule as comments: **if you can comment on a ticket, you can
// attach to it** (docs/modules/tickets.md, section 4). It is not a new permission.
func (s *Service) Attach(number string, file multipart.File, cabecera *multipart.FileHeader, commentID *int64, actor auth.Identity) (Attachment, error) {
	main, isInternal, _, err := s.byNumber(number)
	if err != nil {
		return Attachment{}, err
	}

	destination, convertido, err := s.destinationOf(main, isInternal, actor)
	if err != nil {
		return Attachment{}, err
	}

	var commentDestination *repositories.Comment
	if commentID != nil {
		comment, err := s.commentOfTicket(*commentID, destination)
		if err != nil {
			return Attachment{}, err
		}
		commentDestination = &comment
	}
	canAdjuntar := canComment(actor, convertido)
	if !isInternal && commentDestination != nil && commentDestination.Visibility == VisibilityPrivate && actor.Can(auth.RoleSupport, auth.RoleDevelopment) {
		canAdjuntar = true
	}
	if !canAdjuntar {
		return Attachment{}, ErrForbidden
	}

	closed := main.State == repositories.StateClosed
	// The number used to name the folder is **the real ticket's**, not what the
	// uploader wrote: the internal ticket has its own (`INT-…`) and the main ticket has its own.
	number = main.Number
	if isInternal {
		internal, _, err := s.tickets.InternalByTicket(main.ID)
		if err != nil {
			return Attachment{}, err
		}
		closed = internal.ClosedAt != nil || main.State == repositories.StateClosed
		number = internal.Number
	}
	if closed {
		return Attachment{}, ErrClosed
	}

	// **Each ticket has its folder**, and the internal ticket has its own with its own number: thus, looking at
	// the disk, one knows which ticket each file belongs to and what was uploaded in the internal conversation
	// (docs/modules/tickets.md, section 2.3).
	folder := foldersOfTicket(main.NumberYear, number)

	name := filepath.Base(cabecera.Filename)
	if !extensionAdmitida(name) {
		return Attachment{}, ErrAttachmentFormat
	}

	// The size is checked before writing anything: nginx cuts at 30 MB, and here the limit is 25.
	if cabecera.Size > MaxAttachmentBytes {
		return Attachment{}, ErrAttachmentTooBig
	}
	if s.attachmentScanner != nil {
		if err := s.attachmentScanner.Scan(file); err != nil {
			return Attachment{}, err
		}
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			return Attachment{}, ErrAttachmentScanUnavailable
		}
	}

	guardado, size, err := s.saveFile(file, name, folder)
	if err != nil {
		return Attachment{}, err
	}

	attachment := repositories.Attachment{
		TicketID:         destination.TicketID,
		InternalTicketID: destination.InternalTicketID,
		CommentID:        commentID,
		UploadedByID:     actor.ID,
		Filename:         name,
		StoredName:       guardado,
		ContentType:      kindOfFile(name),
		SizeBytes:        size,
	}

	var created repositories.Attachment
	err = s.tickets.DB().Transaction(func(tx *gorm.DB) error {
		var err error
		created, err = s.conversation.CreateAttachment(tx, attachment)
		return err
	})
	if err != nil {
		// If the row could not be saved, the file does not stay either: a file without an owner is
		// garbage nobody is going to clean up.
		s.deleteFile(guardado)
		return Attachment{}, err
	}

	return Attachment{
		ID:          created.ID,
		Filename:    created.Filename,
		ContentType: created.ContentType,
		Size:        created.SizeBytes,
		CommentID:   created.CommentID,
		UploadedBy:  accountOf(actor),
		CreatedAt:   created.CreatedAt,
	}, nil
}

// Attachment opens an attachment to download it, **checking that that person can see the ticket**.
//
// They are downloaded through the API and never through a static path: an internal ticket's attachment cannot be
// reachable by the requester, and that is only guaranteed if every download goes through here.
func (s *Service) Attachment(number string, attachmentID int64, actor auth.Identity) (AttachmentFile, error) {
	main, isInternal, _, err := s.byNumber(number)
	if err != nil {
		return AttachmentFile{}, err
	}

	destination, convertido, err := s.destinationOf(main, isInternal, actor)
	if err != nil {
		return AttachmentFile{}, err
	}

	if !canView(actor, convertido) {
		return AttachmentFile{}, ErrTicketNotFound
	}

	attachment, err := s.conversation.AttachmentByID(attachmentID)
	if err != nil {
		if err == repositories.ErrAttachmentNotFound {
			return AttachmentFile{}, ErrAttachmentMissing
		}

		return AttachmentFile{}, err
	}

	isOfEseTicket := (destination.TicketID != nil && attachment.TicketID != nil && *attachment.TicketID == *destination.TicketID) ||
		(destination.InternalTicketID != nil && attachment.InternalTicketID != nil && *attachment.InternalTicketID == *destination.InternalTicketID)
	if !isOfEseTicket {
		return AttachmentFile{}, ErrAttachmentMissing
	}
	if actor.Role == auth.RoleUser && attachment.CommentID != nil {
		comment, err := s.conversation.CommentByID(*attachment.CommentID)
		if err != nil || comment.Visibility == VisibilityPrivate {
			return AttachmentFile{}, ErrAttachmentMissing
		}
	}

	file, err := os.Open(s.pathOf(attachment.StoredName))
	if err != nil {
		return AttachmentFile{}, ErrAttachmentMissing
	}
	// The database size is metadata; the bytes on disk are the authority for Content-Length.
	// A mismatch (for example, a seed row copied with a different size) otherwise leaves the
	// client waiting for bytes that never arrive.
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return AttachmentFile{}, ErrAttachmentMissing
	}

	return AttachmentFile{
		Attachment: Attachment{
			ID:          attachment.ID,
			Filename:    attachment.Filename,
			ContentType: attachment.ContentType,
			Size:        info.Size(),
			CommentID:   attachment.CommentID,
			CreatedAt:   attachment.CreatedAt,
		},
		Inline: itselfCanPrevisualizar(attachment.Filename),
		Reader: file,
	}, nil
}

// saveFile writes the file to disk, inside its ticket's folder and with a generated
// name.
//
// The original name **is not used on disk**: it can repeat, contain accents, or try to escape
// the folder. A generated name is stored, and the original stays in the database to show it.
//
// What it returns is the **relative path** of the files folder (`2026/CS-2026-0042/ab12….png`),
// which is what is stored in `stored_name`.
func (s *Service) saveFile(file multipart.File, name, folder string) (string, int64, error) {
	folderCompleta := filepath.Join(s.filesPath, filepath.FromSlash(folder))
	if err := os.MkdirAll(folderCompleta, 0o755); err != nil {
		return "", 0, err
	}

	generado, err := nameGenerado(name)
	if err != nil {
		return "", 0, err
	}

	guardado := path.Join(folder, generado)

	destination, err := os.Create(s.pathOf(guardado))
	if err != nil {
		return "", 0, err
	}
	defer destination.Close()

	size, err := io.Copy(destination, io.LimitReader(file, MaxAttachmentBytes+1))
	if err != nil {
		s.deleteFile(generado)
		return "", 0, err
	}

	// The limit is also checked while copying: the header's `Size` is stated by the client, and
	// one does not trust a client.
	if size > MaxAttachmentBytes {
		s.deleteFile(guardado)
		return "", 0, ErrAttachmentTooBig
	}
	if size == 0 {
		s.deleteFile(guardado)
		return "", 0, ErrAttachmentInvalid
	}

	return guardado, size, nil
}

// foldersOfTicket builds the relative path where a ticket's attachments live: **the year and its
// number**, which is what makes the disk readable and understandable (docs/modules/tickets.md,
// section 2.3).
//
// It uses slashes, not the system separator, because that is what is stored in the database and what
// must work the same anywhere; when touching the disk it is translated.
//
// And it is cleaned: the number is composed by the system —prefix, year, and sequence—, but **nothing that comes from
// outside enters a path without passing through here**, which is the same reason why the file
// name is generated instead of using the original.
func foldersOfTicket(year int, number string) string {
	limpio := strings.Map(func(letra rune) rune {
		switch {
		case letra >= 'a' && letra <= 'z', letra >= 'A' && letra <= 'Z', letra >= '0' && letra <= '9':
			return letra
		case letra == '-':
			return letra
		default:
			return -1
		}
	}, number)

	return path.Join(strconv.Itoa(year), limpio)
}

// pathOf builds the full path of a stored file.
//
// `stored_name` is a **relative path** from the files folder: `2026/CS-2026-0042/ab12….png`.
// Attachments uploaded before folders existed store only their name, and still
// resolve the same: they stay where they are and are seen the same (docs/modules/tickets.md, section 2.3).
func (s *Service) pathOf(name string) string {
	return filepath.Join(s.filesPath, filepath.FromSlash(name))
}

// deleteFile removes a file that was left without a row.
//
// If its ticket's folder is left empty with it, it is removed too: a folder with nothing inside says
// nothing to whoever looks at the disk.
func (s *Service) deleteFile(name string) {
	path := s.pathOf(name)

	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		// Nothing more can be done: the file is left orphaned and the backup will include it.
		return
	}

	if folder := filepath.Dir(path); folder != s.filesPath {
		// `os.Remove` does not delete a folder with something inside, so this does not take anything down with it.
		_ = os.Remove(folder)
	}
}

// nameGenerado invents the file's name on disk: the original with a random prefix, and without
// anything that can escape the folder.
func nameGenerado(original string) (string, error) {
	azar := make([]byte, 16)
	if _, err := rand.Read(azar); err != nil {
		return "", err
	}

	extension := strings.ToLower(filepath.Ext(original))

	return hex.EncodeToString(azar) + extension, nil
}

// extensionAdmitida says whether the file is in the closed list of extensions.
//
// What is not in the list **is rejected**: “anything” is not accepted and then checked.
func extensionAdmitida(name string) bool {
	extension := strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
	if extension == "" {
		return false
	}

	return extensionesAdmitidas[extension]
}

// itselfCanPrevisualizar says whether that file can be served inline inside the ticket: images,
// videos, and PDF, which is what is seen inside the text and what the viewer shows.
//
// **`svg` never**: even if it is an image, it can carry code inside and the browser executes it when
// opening it inline (docs/modules/tickets.md, section 4).
func itselfCanPrevisualizar(name string) bool {
	// Images and videos are seen inside the text, and PDF is shown by the viewer: all three go
	// inline. Everything else is always downloaded.
	switch strings.ToLower(strings.TrimPrefix(filepath.Ext(name), ".")) {
	case "png", "jpg", "jpeg", "gif", "webp",
		"mp4", "webm", "mov", "avi",
		"pdf":
		return true
	default:
		return false
	}
}

// kindOfFile guesses the type by extension, with a default that forces a download.
func kindOfFile(name string) string {
	switch strings.ToLower(strings.TrimPrefix(filepath.Ext(name), ".")) {
	case "png":
		return "image/png"
	case "jpg", "jpeg":
		return "image/jpeg"
	case "gif":
		return "image/gif"
	case "webp":
		return "image/webp"
	case "pdf":
		return "application/pdf"
	// The four video ones, with their type so the browser player knows what is arriving.
	case "mp4":
		return "video/mp4"
	case "webm":
		return "video/webm"
	case "mov":
		return "video/quicktime"
	case "avi":
		return "video/x-msvideo"
	// **Text and code are stored with their text type**, which is what the API says they are and what
	// the attachment view shows. **The download is the same for all those not previewed**
	// —`application/octet-stream` and `attachment`, in `ServirWith`—: here it is not decided how a
	// file is served, but what it is.
	case "txt", "log", "md", "css", "csv",
		"sql", "json", "xml", "yml", "yaml", "ini", "conf", "cnf",
		"sh", "bash", "bat", "ps1", "py", "js", "ts", "java", "php", "go", "cs", "rb", "pl",
		"kt", "rs", "swift", "c", "h", "cpp", "hpp", "vue", "jsx", "tsx",
		"htaccess", "env", "properties", "diff", "patch", "bak", "old":
		return "text/plain; charset=utf-8"
	case "svg":
		return "image/svg+xml"
	case "zip":
		return "application/zip"
	case "rar":
		return "application/vnd.rar"
	case "tar":
		return "application/x-tar"
	case "gz", "tgz":
		return "application/gzip"
	case "7z":
		return "application/x-7z-compressed"
	case "doc":
		return "application/msword"
	case "docx":
		return "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	case "xls":
		return "application/vnd.ms-excel"
	case "xlsx":
		return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	case "ppt":
		return "application/vnd.ms-powerpoint"
	case "pptx":
		return "application/vnd.openxmlformats-officedocument.presentationml.presentation"
	case "odt":
		return "application/vnd.oasis.opendocument.text"
	case "ods":
		return "application/vnd.oasis.opendocument.spreadsheet"
	case "odp":
		return "application/vnd.oasis.opendocument.presentation"
	default:
		// Everything else is served as a download, which is what prevents a file from opening by itself.
		return "application/octet-stream"
	}
}

// ServirWith defines how an attachment is served: inline what can be viewed, and download everything else.
func ServirWith(name string, inline bool) (contentType, disposicion string) {
	kind := kindOfFile(name)
	if inline && itselfCanPrevisualizar(name) {
		return kind, "inline"
	}

	return "application/octet-stream", "attachment"
}
