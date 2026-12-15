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
	Title              string `json:"title"`
	Description        string `json:"description"`
	AcceptanceCriteria string `json:"acceptanceCriteria"`
}

func storyContentOf(story repositories.Story) StoryContent {
	return StoryContent{
		Title:              story.Title,
		Description:        story.Description,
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
