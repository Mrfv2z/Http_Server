package auth

import (
	"encoding/hex"
	"testing"
)

func TestMakeRefreshToken(t *testing.T) {
	token1 := MakeRefreshToken()
	token2 := MakeRefreshToken()

	// Test that the token is not empty.
	if token1 == "" {
		t.Fatal("refresh token should not be empty")
	}

	// Test that the token contains exactly 64 characters.
	if len(token1) != 64 {
		t.Fatalf("expected 64 characters, got %d", len(token1))
	}

	// Test that the token is valid hexadecimal.
	decoded, err := hex.DecodeString(token1)
	if err != nil {
		t.Fatalf("refresh token is not valid hexadecimal: %v", err)
	}

	// Test that the token contains 32 bytes (256 bits).
	if len(decoded) != 32 {
		t.Fatalf("expected 32 bytes, got %d", len(decoded))
	}

	// Test that two generated tokens are different.
	if token1 == token2 {
		t.Fatal("expected two different refresh tokens")
	}
}
