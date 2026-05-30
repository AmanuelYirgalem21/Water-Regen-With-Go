package auth

import (
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type UserClaims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

type JWTAuthenticator struct {
	secret string
	exp    time.Duration
}

func NewJWTAuthenticator(secret string, exp time.Duration) *JWTAuthenticator {
	return &JWTAuthenticator{secret, exp}
}

// Pass explicit values instead of a generic interface to avoid type casting panics
func (a *JWTAuthenticator) GenerateToken(userID string, role string) (string, error) {
	claims := UserClaims{
		Role: role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:  userID,
			IssuedAt: jwt.NewNumericDate(time.Now()),
			//  Safely computes and sets the expiration using jwt.NewNumericDate
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(a.exp)),
		},
	}

	// Create the token with your specific structure
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

	// Sign the token cleanly
	return token.SignedString([]byte(a.secret))
}

func (a *JWTAuthenticator) ValidateToken(token string) (*jwt.Token, error) {
	return jwt.Parse(token, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method %v", t.Header["alg"])
		}

		return []byte(a.secret), nil
	},
		jwt.WithExpirationRequired(),
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Name}),
	)
}
