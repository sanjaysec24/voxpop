package validators

import (
	"fmt"
	"net/mail"
	"regexp"
	"strings"
	"unicode/utf8"

	"voxpop/backend/internal/models"
)

const (
	MinNameLength     = 2
	MaxNameLength     = 60
	MaxEmailLength    = 254
	MinPasswordLength = 8
	MaxPasswordBytes  = 72
)

var emailRegex = regexp.MustCompile(`^[a-z0-9._%+\-]+@[a-z0-9.\-]+\.[a-z]{2,}$`)

// ValidationError represents a client-facing input validation failure.
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

// NormalizeEmail trims surrounding whitespace and converts an email address to lowercase.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// ValidateSignupRequest normalizes and validates signup fields.
func ValidateSignupRequest(req *models.SignupRequest) error {
	req.Name = strings.TrimSpace(req.Name)
	req.Email = NormalizeEmail(req.Email)

	if req.Name == "" {
		return &ValidationError{Message: "Name is required"}
	}
	nameLen := utf8.RuneCountInString(req.Name)
	if nameLen < MinNameLength || nameLen > MaxNameLength {
		return &ValidationError{
			Message: fmt.Sprintf("Name must be between %d and %d characters", MinNameLength, MaxNameLength),
		}
	}

	if err := validateEmail(req.Email); err != nil {
		return err
	}

	if err := validatePassword(req.Password, true); err != nil {
		return err
	}

	return nil
}

// ValidateLoginRequest normalizes and validates login fields.
func ValidateLoginRequest(req *models.LoginRequest) error {
	req.Email = NormalizeEmail(req.Email)

	if err := validateEmail(req.Email); err != nil {
		return err
	}

	if err := validatePassword(req.Password, false); err != nil {
		return err
	}

	return nil
}

func validateEmail(email string) error {
	if email == "" {
		return &ValidationError{Message: "Email is required"}
	}
	if len(email) > MaxEmailLength {
		return &ValidationError{Message: fmt.Sprintf("Email must not exceed %d characters", MaxEmailLength)}
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || !emailRegex.MatchString(email) {
		return &ValidationError{Message: "Please provide a valid email address"}
	}
	return nil
}

func validatePassword(password string, enforceMinLength bool) error {
	if password == "" {
		return &ValidationError{Message: "Password is required"}
	}
	if enforceMinLength && utf8.RuneCountInString(password) < MinPasswordLength {
		return &ValidationError{
			Message: fmt.Sprintf("Password must be at least %d characters long", MinPasswordLength),
		}
	}
	if len([]byte(password)) > MaxPasswordBytes {
		return &ValidationError{
			Message: fmt.Sprintf("Password must not exceed %d bytes", MaxPasswordBytes),
		}
	}
	return nil
}
