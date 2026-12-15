package dtos

import (
	"time"

	"catalina-support/backend/modules/tickets/services"
)

// StoryRequest creates or edits a story's documented content.
type StoryRequest struct {
	Title              string `json:"title"`
	Role               string `json:"role"`
	Want               string `json:"want"`
	Reason             string `json:"reason"`
	AcceptanceCriteria string `json:"acceptanceCriteria"`
}

// StoryDoneRequest marks a story as done or not done.
type StoryDoneRequest struct {
	Done bool `json:"done"`
}

// StoryRevokeRequest explains why the administrator revokes the current signatures.
type StoryRevokeRequest struct {
	Comment string `json:"comment"`
}

type StoryCapabilitiesResponse struct {
	CanEdit       bool `json:"canEdit"`
	CanDelete     bool `json:"canDelete"`
	CanToggleDone bool `json:"canToggleDone"`
	CanSign       bool `json:"canSign"`
	CanRevoke     bool `json:"canRevoke"`
}

type StorySignatureResponse struct {
	ID                    int64           `json:"id"`
	DocumentVersion       int             `json:"documentVersion"`
	Signer                *PersonResponse `json:"signer,omitempty"`
	SignerRole            string          `json:"signerRole"`
	CertificateSubject    string          `json:"certificateSubject"`
	CertificateIssuer     string          `json:"certificateIssuer"`
	CertificateSerial     string          `json:"certificateSerial"`
	CertificateThumbprint string          `json:"certificateThumbprint"`
	CertificateValidFrom  string          `json:"certificateValidFrom"`
	CertificateValidTo    string          `json:"certificateValidTo"`
	SignedAt              string          `json:"signedAt"`
	RevokedAt             *string         `json:"revokedAt,omitempty"`
	RevokedBy             *PersonResponse `json:"revokedBy,omitempty"`
	RevocationComment     string          `json:"revocationComment,omitempty"`
	CanDownload           bool            `json:"canDownload"`
}

type StoryResponse struct {
	ID                     int64                     `json:"id"`
	TicketID               int64                     `json:"ticketId"`
	Code                   string                    `json:"code"`
	Title                  string                    `json:"title"`
	Role                   string                    `json:"role"`
	Want                   string                    `json:"want"`
	Reason                 string                    `json:"reason"`
	AcceptanceCriteria     string                    `json:"acceptanceCriteria"`
	Done                   bool                      `json:"done"`
	Locked                 bool                      `json:"locked"`
	SignedByRequester      bool                      `json:"signedByRequester"`
	SignedByDeveloper      bool                      `json:"signedByDeveloper"`
	CurrentDocumentVersion int                       `json:"currentDocumentVersion"`
	CreatedAt              string                    `json:"createdAt"`
	UpdatedAt              string                    `json:"updatedAt"`
	Signatures             []StorySignatureResponse  `json:"signatures"`
	Capabilities           StoryCapabilitiesResponse `json:"capabilities"`
}

type StoriesEnvelope struct {
	Stories   []StoryResponse `json:"stories"`
	CanCreate bool            `json:"canCreate"`
}

type StoryEnvelope struct {
	Story StoryResponse `json:"story"`
}

// NewStoryResponse translates a story for the API.
func NewStoryResponse(story services.Story) StoryResponse {
	signatures := make([]StorySignatureResponse, 0, len(story.Signatures))
	for _, signature := range story.Signatures {
		signatures = append(signatures, NewStorySignatureResponse(signature))
	}

	return StoryResponse{
		ID:                     story.ID,
		TicketID:               story.TicketID,
		Code:                   story.Code,
		Title:                  story.Title,
		Role:                   story.Role,
		Want:                   story.Want,
		Reason:                 story.Reason,
		AcceptanceCriteria:     story.AcceptanceCriteria,
		Done:                   story.Done,
		Locked:                 story.Locked,
		SignedByRequester:      story.SignedByRequester,
		SignedByDeveloper:      story.SignedByDeveloper,
		CurrentDocumentVersion: story.CurrentDocumentVersion,
		CreatedAt:              story.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:              story.UpdatedAt.UTC().Format(time.RFC3339),
		Signatures:             signatures,
		Capabilities: StoryCapabilitiesResponse{
			CanEdit:       story.Capabilities.CanEdit,
			CanDelete:     story.Capabilities.CanDelete,
			CanToggleDone: story.Capabilities.CanToggleDone,
			CanSign:       story.Capabilities.CanSign,
			CanRevoke:     story.Capabilities.CanRevoke,
		},
	}
}

// NewStoriesResponse translates the list endpoint.
func NewStoriesResponse(list services.StoryList) StoriesEnvelope {
	result := make([]StoryResponse, 0, len(list.Stories))
	for _, story := range list.Stories {
		result = append(result, NewStoryResponse(story))
	}

	return StoriesEnvelope{Stories: result, CanCreate: list.CanCreate}
}

// NewStorySignatureResponse translates one signature.
func NewStorySignatureResponse(signature services.StorySignature) StorySignatureResponse {
	response := StorySignatureResponse{
		ID:                    signature.ID,
		DocumentVersion:       signature.DocumentVersion,
		Signer:                NewPersonResponse(signature.Signer),
		SignerRole:            signature.SignerRole,
		CertificateSubject:    signature.CertificateSubject,
		CertificateIssuer:     signature.CertificateIssuer,
		CertificateSerial:     signature.CertificateSerial,
		CertificateThumbprint: signature.CertificateThumbprint,
		CertificateValidFrom:  signature.CertificateValidFrom.UTC().Format(time.RFC3339),
		CertificateValidTo:    signature.CertificateValidTo.UTC().Format(time.RFC3339),
		SignedAt:              signature.SignedAt.UTC().Format(time.RFC3339),
		RevokedBy:             NewPersonResponse(signature.RevokedBy),
		RevocationComment:     signature.RevocationComment,
		CanDownload:           signature.CanDownload,
	}
	if signature.RevokedAt != nil {
		value := signature.RevokedAt.UTC().Format(time.RFC3339)
		response.RevokedAt = &value
	}

	return response
}
