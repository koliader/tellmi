package token

import (
	"time"

	"github.com/golang-jwt/jwt"
	"github.com/google/uuid"
)

// RoleAdmin is the role allowed to act on content it does not own.
const RoleAdmin = "ADMIN"

// IsAdmin reports whether the payload belongs to an administrator.
func IsAdmin(p *Payload) bool {
	return p != nil && p.Role == RoleAdmin
}

// Owns reports whether the payload belongs to the given user.
func (p *Payload) Owns(userID uuid.UUID) bool {
	return p != nil && p.ID == userID
}

// CanModify reports whether the payload may edit or delete content owned by
// userID: either it is that user, or it is an administrator.
func (p *Payload) CanModify(userID uuid.UUID) bool {
	return p.Owns(userID) || IsAdmin(p)
}

type Payload struct {
	ID        uuid.UUID `json:"id"`
	Role      string    `json:"role"`
	IssuedAt  time.Time `json:"issued_at"`
	ExpiredAt time.Time `json:"expired_at"`
}

func NewPayload(id uuid.UUID, role string, duration time.Duration) (*Payload, error) {
	payload := &Payload{
		ID:        id,
		Role:      role,
		IssuedAt:  time.Now(),
		ExpiredAt: time.Now().Add(duration),
	}
	return payload, nil
}

func (p *Payload) Valid() error {
	if time.Now().After(p.ExpiredAt) {
		return jwt.NewValidationError("token is expired", jwt.ValidationErrorExpired)
	}
	return nil
}
