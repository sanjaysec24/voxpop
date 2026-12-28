package services

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
)

// VoterIdentityManager issues and verifies HMAC-signed anonymous browser voter IDs.
type VoterIdentityManager struct {
	signingKey []byte
}

// NewVoterIdentityManager derives a domain-separated HMAC key from the application secret.
func NewVoterIdentityManager(secret string) (*VoterIdentityManager, error) {
	if strings.TrimSpace(secret) == "" {
		return nil, errors.New("voter identity secret cannot be empty")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("voxpop-anonymous-voter-v1"))
	return &VoterIdentityManager{
		signingKey: mac.Sum(nil),
	}, nil
}

// NewSignedVoterID generates a cryptographically random voter ID and its signed cookie value.
func (m *VoterIdentityManager) NewSignedVoterID() (voterID string, cookieValue string, err error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	voterID = hex.EncodeToString(buf)
	sig := m.sign(voterID)
	return voterID, voterID + "." + sig, nil
}

// VerifyCookieValue validates a signed cookie value and returns the underlying voter ID.
func (m *VoterIdentityManager) VerifyCookieValue(value string) (string, bool) {
	parts := strings.Split(strings.TrimSpace(value), ".")
	if len(parts) != 2 {
		return "", false
	}
	voterID, providedSig := parts[0], parts[1]
	if len(voterID) != 32 || providedSig == "" {
		return "", false
	}
	if _, err := hex.DecodeString(voterID); err != nil {
		return "", false
	}

	expectedSig := m.sign(voterID)
	if !hmac.Equal([]byte(providedSig), []byte(expectedSig)) {
		return "", false
	}
	return voterID, true
}

func (m *VoterIdentityManager) sign(voterID string) string {
	mac := hmac.New(sha256.New, m.signingKey)
	mac.Write([]byte(voterID))
	return hex.EncodeToString(mac.Sum(nil))
}
