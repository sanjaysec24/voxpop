package middleware

import (
	"net/http"

	"voxpop/backend/internal/services"

	"github.com/gin-gonic/gin"
)

const (
	VoterCookieName   = "voxpop_voter"
	voterCookieMaxAge = 365 * 24 * 60 * 60
)

// ResolveVoterID validates the signed anonymous voter cookie or issues a new one.
// This enforces one vote per browser identity (not one human, one vote).
func ResolveVoterID(c *gin.Context, mgr *services.VoterIdentityManager, isProduction bool) (string, error) {
	if rawCookie, err := c.Cookie(VoterCookieName); err == nil {
		if voterID, ok := mgr.VerifyCookieValue(rawCookie); ok {
			return voterID, nil
		}
	}

	voterID, signedVal, err := mgr.NewSignedVoterID()
	if err != nil {
		return "", err
	}

	sameSite := http.SameSiteLaxMode
	if isProduction {
		sameSite = http.SameSiteNoneMode
	}

	http.SetCookie(c.Writer, &http.Cookie{
		Name:     VoterCookieName,
		Value:    signedVal,
		Path:     "/",
		MaxAge:   voterCookieMaxAge,
		HttpOnly: true,
		Secure:   isProduction,
		SameSite: sameSite,
	})

	return voterID, nil
}
