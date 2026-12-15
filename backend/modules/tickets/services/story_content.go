package services

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"catalina-support/backend/modules/tickets/repositories"
)

// StoryContent is the canonical content covered by a story signature. Workflow fields such as
// `done` and audit fields are deliberately excluded: the signature attests to what the story says.
type StoryContent struct {
	Code               string `json:"code"`
	Title              string `json:"title"`
	Role               string `json:"role"`
	Want               string `json:"want"`
	Reason             string `json:"reason"`
	AcceptanceCriteria string `json:"acceptanceCriteria"`
}

func storyContentOf(story repositories.Story, code string) StoryContent {
	return StoryContent{
		Code:               code,
		Title:              story.Title,
		Role:               story.Role,
		Want:               story.Want,
		Reason:             story.Reason,
		AcceptanceCriteria: story.AcceptanceCriteria,
	}
}

// contentSnapshot returns the canonical JSON and its SHA-256 hash. The same bytes are stored in
// `content_snapshot`, so the evidence keeps exactly what was signed.
func contentSnapshot(content StoryContent) (string, string, error) {
	raw, err := json.Marshal(content)
	if err != nil {
		return "", "", err
	}
	sum := sha256.Sum256(raw)

	return string(raw), hex.EncodeToString(sum[:]), nil
}

func contentOfSnapshot(raw string) (StoryContent, error) {
	var content StoryContent
	if err := json.Unmarshal([]byte(raw), &content); err != nil {
		return StoryContent{}, err
	}

	return content, nil
}

func hashBytes(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
