package auth

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func TestMakeAndValidateJWT(t *testing.T) {
	userID := uuid.New()
	secret := "test-secret"

	token, err := MakeJWT(userID, secret, time.Hour)
	if err != nil {
		t.Fatalf("MakeJWT returned an error: %v", err)
	}
	if token == "" {
		t.Fatal("MakeJWT returned an empty token")
	}

	got, err := ValidateJWT(token, secret)
	if err != nil {
		t.Fatalf("ValidateJWT returned an error for a valid token: %v", err)
	}
	if got != userID {
		t.Errorf("expected user ID %v, got %v", userID, got)
	}
}

func TestJWTClaims(t *testing.T) {
	userID := uuid.New()
	secret := "test-secret"
	expiresIn := time.Hour

	tokenString, err := MakeJWT(userID, secret, expiresIn)
	if err != nil {
		t.Fatalf("MakeJWT returned an error: %v", err)
	}

	claims := &jwt.RegisteredClaims{}
	_, err = jwt.ParseWithClaims(tokenString, claims, func(t *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	})
	if err != nil {
		t.Fatalf("could not parse the token: %v", err)
	}

	if claims.Issuer != "chirpy-access" {
		t.Errorf("expected issuer %q, got %q", "chirpy-access", claims.Issuer)
	}
	if claims.Subject != userID.String() {
		t.Errorf("expected subject %q, got %q", userID.String(), claims.Subject)
	}
	if claims.IssuedAt == nil || claims.ExpiresAt == nil {
		t.Fatal("expected both IssuedAt and ExpiresAt to be set")
	}
	if !claims.ExpiresAt.After(claims.IssuedAt.Time) {
		t.Error("expected ExpiresAt to be after IssuedAt")
	}
}

func TestExpiredJWTIsRejected(t *testing.T) {
	secret := "test-secret"

	// A negative duration produces a token that is already expired.
	token, err := MakeJWT(uuid.New(), secret, -time.Minute)
	if err != nil {
		t.Fatalf("MakeJWT returned an error: %v", err)
	}

	if _, err := ValidateJWT(token, secret); err == nil {
		t.Error("expected an error for an expired token, got nil")
	}
}

func TestJWTWithWrongSecretIsRejected(t *testing.T) {
	token, err := MakeJWT(uuid.New(), "correct-secret", time.Hour)
	if err != nil {
		t.Fatalf("MakeJWT returned an error: %v", err)
	}

	if _, err := ValidateJWT(token, "wrong-secret"); err == nil {
		t.Error("expected an error for a token signed with a different secret, got nil")
	}
}

func TestJWTWithWrongSigningMethodIsRejected(t *testing.T) {
	secret := "test-secret"

	// Same secret and valid claims, but signed with HS512 instead of HS256.
	token := jwt.NewWithClaims(jwt.SigningMethodHS512, jwt.RegisteredClaims{
		Issuer:    "chirpy-access",
		IssuedAt:  jwt.NewNumericDate(time.Now().UTC()),
		ExpiresAt: jwt.NewNumericDate(time.Now().UTC().Add(time.Hour)),
		Subject:   uuid.New().String(),
	})
	tokenString, err := token.SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("could not sign the test token: %v", err)
	}

	if _, err := ValidateJWT(tokenString, secret); err == nil {
		t.Error("expected an error for a token signed with HS512, got nil")
	}
}

func TestInvalidJWTStringsAreRejected(t *testing.T) {
	tests := []struct {
		name  string
		token string
	}{
		{"empty string", ""},
		{"not a jwt", "this-is-not-a-token"},
		{"three parts but garbage", "aaa.bbb.ccc"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ValidateJWT(tc.token, "test-secret"); err == nil {
				t.Errorf("expected an error for %q, got nil", tc.token)
			}
		})
	}
}
