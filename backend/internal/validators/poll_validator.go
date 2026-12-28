package validators

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"voxpop/backend/internal/models"
)

const (
	MaxQuestionLength    = 200
	MaxDescriptionLength = 1000
	MinPollOptions       = 2
	MaxPollOptions       = 10
	MaxOptionTextLength  = 100
)

// ValidateCreatePollRequest trims and validates poll creation input.
func ValidateCreatePollRequest(req *models.CreatePollRequest) error {
	return validatePollFields(
		&req.Question,
		&req.Description,
		req.Options,
		req.ExpiresAt,
	)
}

// ValidateUpdatePollRequest trims and validates poll update input.
func ValidateUpdatePollRequest(req *models.UpdatePollRequest) error {
	return validatePollFields(
		&req.Question,
		&req.Description,
		req.Options,
		req.ExpiresAt,
	)
}

func validatePollFields(
	question *string,
	description *string,
	options []models.PollOptionInput,
	expiresAt *time.Time,
) error {
	*question = strings.TrimSpace(*question)
	if *question == "" {
		return &ValidationError{Message: "Question is required"}
	}
	if utf8.RuneCountInString(*question) > MaxQuestionLength {
		return &ValidationError{
			Message: fmt.Sprintf("Question must not exceed %d characters", MaxQuestionLength),
		}
	}

	*description = strings.TrimSpace(*description)
	if utf8.RuneCountInString(*description) > MaxDescriptionLength {
		return &ValidationError{
			Message: fmt.Sprintf("Description must not exceed %d characters", MaxDescriptionLength),
		}
	}

	if len(options) < MinPollOptions {
		return &ValidationError{
			Message: fmt.Sprintf("At least %d options are required", MinPollOptions),
		}
	}
	if len(options) > MaxPollOptions {
		return &ValidationError{
			Message: fmt.Sprintf("A poll cannot have more than %d options", MaxPollOptions),
		}
	}

	seen := make(map[string]struct{}, len(options))
	for i := range options {
		trimmed := strings.TrimSpace(options[i].Text)
		if trimmed == "" {
			return &ValidationError{Message: "Option text cannot be empty"}
		}
		if utf8.RuneCountInString(trimmed) > MaxOptionTextLength {
			return &ValidationError{
				Message: fmt.Sprintf("Option text must not exceed %d characters", MaxOptionTextLength),
			}
		}

		normalized := strings.ToLower(trimmed)
		if _, exists := seen[normalized]; exists {
			return &ValidationError{Message: "Duplicate options are not allowed"}
		}
		seen[normalized] = struct{}{}
		options[i].Text = trimmed
	}

	if expiresAt != nil && !expiresAt.UTC().After(time.Now().UTC()) {
		return &ValidationError{Message: "Expiration time must be in the future"}
	}

	return nil
}

// ValidatePollStatusFilter validates optional status query parameters for creator poll listings.
func ValidatePollStatusFilter(raw string) (models.PollStatus, error) {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if trimmed == "" {
		return "", nil
	}

	status := models.PollStatus(trimmed)
	switch status {
	case models.PollStatusDraft, models.PollStatusPublished, models.PollStatusClosed:
		return status, nil
	default:
		return "", &ValidationError{Message: "Invalid status filter; allowed values are draft, published, closed"}
	}
}
