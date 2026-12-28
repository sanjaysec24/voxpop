package validators

import (
	"strings"

	"voxpop/backend/internal/models"
)

// ValidateVoteSelection validates optionIds against the poll's options and selection rules.
func ValidateVoteSelection(poll *models.Poll, optionIDs []string) ([]string, error) {
	if len(optionIDs) == 0 {
		return nil, &ValidationError{Message: "At least one option must be selected"}
	}

	if !poll.AllowMultipleSelections && len(optionIDs) > 1 {
		return nil, &ValidationError{Message: "This poll allows selecting only one option"}
	}

	validOptions := make(map[string]struct{}, len(poll.Options))
	for _, opt := range poll.Options {
		validOptions[opt.ID] = struct{}{}
	}

	seen := make(map[string]struct{}, len(optionIDs))
	cleaned := make([]string, 0, len(optionIDs))
	for _, rawID := range optionIDs {
		id := strings.TrimSpace(rawID)
		if id == "" {
			return nil, &ValidationError{Message: "Option ID cannot be empty"}
		}
		if _, ok := validOptions[id]; !ok {
			return nil, &ValidationError{Message: "One or more selected options are invalid for this poll"}
		}
		if _, dup := seen[id]; dup {
			return nil, &ValidationError{Message: "Duplicate option selections are not allowed"}
		}
		seen[id] = struct{}{}
		cleaned = append(cleaned, id)
	}

	return cleaned, nil
}
