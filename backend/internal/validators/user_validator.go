package validators

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"voxpop/backend/internal/models"
)

const (
	MaxRoleLength         = 40
	MaxHeadlineLength     = 120
	MaxDepartmentLength   = 100
	MaxBioLength          = 500
	MaxSkillsCount        = 12
	MaxSkillLength        = 32
	MaxProfileImageURLLen = 500
)

var (
	regNoRegex = regexp.MustCompile(`^[A-Za-z0-9_-]{4,32}$`)

	allowedAcademicYears = map[string]struct{}{
		"1st Year":     {},
		"2nd Year":     {},
		"3rd Year":     {},
		"4th Year":     {},
		"Postgraduate": {},
	}

	allowedResidentialStatuses = map[string]struct{}{
		"Not specified":        {},
		"Day Scholar":          {},
		"Hosteller":            {},
		"Off-Campus Residence": {},
	}

	allowedGenders = map[string]struct{}{
		"Male":              {},
		"Female":            {},
		"Non-binary":        {},
		"Prefer not to say": {},
	}
)

// ValidateUpdateProfileRequest normalizes and validates editable creator profile fields.
func ValidateUpdateProfileRequest(req *models.UpdateProfileRequest) error {
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		return &ValidationError{Message: "Name is required"}
	}
	nameLen := utf8.RuneCountInString(req.Name)
	if nameLen < MinNameLength || nameLen > MaxNameLength {
		return &ValidationError{
			Message: fmt.Sprintf("Name must be between %d and %d characters", MinNameLength, MaxNameLength),
		}
	}

	req.Role = strings.TrimSpace(req.Role)
	if req.Role == "" {
		req.Role = "Poll Creator"
	} else if utf8.RuneCountInString(req.Role) > MaxRoleLength {
		return &ValidationError{
			Message: fmt.Sprintf("Role must not exceed %d characters", MaxRoleLength),
		}
	}

	req.Headline = strings.TrimSpace(req.Headline)
	if utf8.RuneCountInString(req.Headline) > MaxHeadlineLength {
		return &ValidationError{
			Message: fmt.Sprintf("Headline must not exceed %d characters", MaxHeadlineLength),
		}
	}

	req.RegistrationNumber = strings.TrimSpace(req.RegistrationNumber)
	if req.RegistrationNumber != "" && !regNoRegex.MatchString(req.RegistrationNumber) {
		return &ValidationError{
			Message: "Registration number must be 4-32 alphanumeric, hyphen, or underscore characters",
		}
	}

	req.Department = strings.TrimSpace(req.Department)
	if utf8.RuneCountInString(req.Department) > MaxDepartmentLength {
		return &ValidationError{
			Message: fmt.Sprintf("Department must not exceed %d characters", MaxDepartmentLength),
		}
	}

	req.AcademicYear = strings.TrimSpace(req.AcademicYear)
	if req.AcademicYear != "" {
		if _, ok := allowedAcademicYears[req.AcademicYear]; !ok {
			return &ValidationError{Message: "Invalid academic year"}
		}
	}

	req.ResidentialStatus = strings.TrimSpace(req.ResidentialStatus)
	if req.ResidentialStatus != "" {
		if _, ok := allowedResidentialStatuses[req.ResidentialStatus]; !ok {
			return &ValidationError{Message: "Invalid residential status"}
		}
	}

	req.Gender = strings.TrimSpace(req.Gender)
	if req.Gender != "" {
		if _, ok := allowedGenders[req.Gender]; !ok {
			return &ValidationError{Message: "Invalid gender value"}
		}
	}

	req.Bio = strings.TrimSpace(req.Bio)
	if utf8.RuneCountInString(req.Bio) > MaxBioLength {
		return &ValidationError{
			Message: fmt.Sprintf("Bio must not exceed %d characters", MaxBioLength),
		}
	}

	if len(req.Skills) > MaxSkillsCount {
		return &ValidationError{
			Message: fmt.Sprintf("You can list up to %d skills", MaxSkillsCount),
		}
	}

	seenSkills := make(map[string]struct{}, len(req.Skills))
	cleanedSkills := make([]string, 0, len(req.Skills))
	for _, rawSkill := range req.Skills {
		trimmed := strings.TrimSpace(rawSkill)
		if trimmed == "" {
			return &ValidationError{Message: "Skill tags cannot be empty"}
		}
		if utf8.RuneCountInString(trimmed) > MaxSkillLength {
			return &ValidationError{
				Message: fmt.Sprintf("Each skill must not exceed %d characters", MaxSkillLength),
			}
		}
		lower := strings.ToLower(trimmed)
		if _, dup := seenSkills[lower]; dup {
			return &ValidationError{Message: "Duplicate skills are not allowed"}
		}
		seenSkills[lower] = struct{}{}
		cleanedSkills = append(cleanedSkills, trimmed)
	}
	req.Skills = cleanedSkills

	req.AvatarURL = strings.TrimSpace(req.AvatarURL)
	if err := validateHTTPImageURL(req.AvatarURL, "Avatar URL"); err != nil {
		return err
	}

	req.CoverURL = strings.TrimSpace(req.CoverURL)
	if err := validateHTTPImageURL(req.CoverURL, "Cover URL"); err != nil {
		return err
	}

	return nil
}

func validateHTTPImageURL(raw, fieldName string) error {
	if raw == "" {
		return nil
	}
	if len(raw) > MaxProfileImageURLLen {
		return &ValidationError{
			Message: fmt.Sprintf("%s must not exceed %d characters", fieldName, MaxProfileImageURLLen),
		}
	}
	parsed, err := url.ParseRequestURI(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return &ValidationError{
			Message: fmt.Sprintf("%s must be a valid http:// or https:// URL", fieldName),
		}
	}
	return nil
}
