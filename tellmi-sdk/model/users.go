package model

type RegisterReq struct {
	Username string `json:"username" binding:"required,min=3"`
	Password string `json:"password" binding:"required"`
	// Optional: accounts registered before this was collected have no address.
	Email string `json:"email" binding:"omitempty,email"`
}

type LoginReq struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// The complete desired profile, not a patch.
//
// A field sent empty is a request to clear it, so every field is required by
// presence rather than by value: the client always sends all three, and the
// service treats an empty email or bio as NULL. That is what lets a single form
// both change one field and remove another without a separate "clear" verb.
type UpdateUserReq struct {
	Username string `json:"username" binding:"required,min=3,max=32"`
	// Optional, and validated as an address only when non-empty. Empty clears it.
	Email string `json:"email" binding:"omitempty,email,max=254"`
	// Optional. Empty clears it. 254 is the longest address SMTP permits, which
	// is also the widest sensible unique index on a text column.
	Bio string `json:"bio" binding:"omitempty,max=500"`
}
