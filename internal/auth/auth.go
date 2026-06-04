package auth

type Authenticator interface {
	GenerateToken(userID string, role string) (string, error)
	ValidateToken(token string) (*UserClaims, error)
}
