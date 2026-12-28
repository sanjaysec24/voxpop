package validators

import (
	"voxpop/backend/internal/models"
)

var (
	allowedDefaultDurations = map[string]struct{}{
		"1 Hour":   {},
		"6 Hours":  {},
		"12 Hours": {},
		"24 Hours": {},
		"3 Days":   {},
		"7 Days":   {},
	}

	allowedDefaultVisibilities = map[string]struct{}{
		"Real-time Results": {},
		"After Poll Ends":   {},
		"Creator Only":      {},
	}

	allowedDefaultPrivacies = map[string]struct{}{
		"Public":           {},
		"Anyone with Link": {},
		"Private":          {},
	}

	allowedDefaultMaxOptions = map[int]struct{}{
		2:  {},
		4:  {},
		6:  {},
		8:  {},
		10: {},
	}

	allowedDensities = map[string]struct{}{
		"comfortable": {},
		"compact":     {},
	}

	allowedAnimations = map[string]struct{}{
		"subtle":  {},
		"reduced": {},
	}
)

func ValidateUpdateSettingsRequest(req *models.UpdateSettingsRequest) error {
	if _, ok := allowedDefaultDurations[req.PollDefaults.DefaultDuration]; !ok {
		return &ValidationError{Message: "Invalid default poll duration"}
	}
	if _, ok := allowedDefaultVisibilities[req.PollDefaults.DefaultResultVisibility]; !ok {
		return &ValidationError{Message: "Invalid default result visibility"}
	}
	if _, ok := allowedDefaultPrivacies[req.PollDefaults.DefaultPrivacy]; !ok {
		return &ValidationError{Message: "Invalid default poll privacy"}
	}
	if _, ok := allowedDefaultMaxOptions[req.PollDefaults.DefaultMaxOptions]; !ok {
		return &ValidationError{Message: "Invalid default max options count"}
	}
	if _, ok := allowedDensities[req.Appearance.Density]; !ok {
		return &ValidationError{Message: "Invalid display density"}
	}
	if _, ok := allowedAnimations[req.Appearance.Animation]; !ok {
		return &ValidationError{Message: "Invalid animation preference"}
	}
	return nil
}

func ValidateChangePasswordRequest(req *models.ChangePasswordRequest) error {
	if req.CurrentPassword == "" {
		return &ValidationError{Message: "Current password is required"}
	}
	if len([]byte(req.CurrentPassword)) > MaxPasswordBytes {
		return &ValidationError{Message: "Current password is invalid"}
	}
	if err := validatePassword(req.NewPassword, true); err != nil {
		return err
	}
	if req.CurrentPassword == req.NewPassword {
		return &ValidationError{Message: "New password must be different from current password"}
	}
	return nil
}
