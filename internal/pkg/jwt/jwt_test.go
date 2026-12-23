package myjwt

import (
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const jwtTestSecret = "jwt-test-secret-key-1234567890-abcdef"
const jwtTestAudience = "crs-backend-test"

func setJWTTestSecret(t *testing.T) {
	t.Helper()
	t.Setenv("JWT_SECRET", jwtTestSecret)
	t.Setenv("JWT_AUDIENCE", jwtTestAudience)
}

func testAccessKey(t *testing.T) []byte {
	t.Helper()
	key, err := getAccessKey()
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func testResetKey(t *testing.T) []byte {
	t.Helper()
	key, err := getPasswordResetKey()
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func TestAccessTokenValidAndCannotBeUsedAsResetToken(t *testing.T) {
	setJWTTestSecret(t)

	token, err := GenerateAccessToken(map[string]string{
		"user_id": "11111111-1111-1111-1111-111111111111",
		"email":   "reviewer@example.com",
		"role":    "REVIEWER",
	}, time.Hour)
	if err != nil {
		t.Fatalf("failed to generate access token: %v", err)
	}

	payload, err := ParseAccessToken(token)
	if err != nil {
		t.Fatalf("expected access token to parse: %v", err)
	}
	if payload["purpose"] != TokenPurposeAccess {
		t.Fatalf("expected purpose %q, got %q", TokenPurposeAccess, payload["purpose"])
	}
	if payload["role"] != "REVIEWER" {
		t.Fatalf("expected role REVIEWER, got %q", payload["role"])
	}

	if _, err := ParsePasswordResetToken(token); err == nil {
		t.Fatal("expected access token to be rejected by reset token parser")
	}
}

func TestPasswordResetTokenValidAndCannotBeUsedAsAccessToken(t *testing.T) {
	setJWTTestSecret(t)

	token, err := GeneratePasswordResetToken(
		"22222222-2222-2222-2222-222222222222",
		"user@example.com",
		PasswordResetTokenTTL,
	)
	if err != nil {
		t.Fatalf("failed to generate reset token: %v", err)
	}

	payload, err := ParsePasswordResetToken(token)
	if err != nil {
		t.Fatalf("expected reset token to parse: %v", err)
	}
	if payload["purpose"] != TokenPurposePasswordReset {
		t.Fatalf("expected purpose %q, got %q", TokenPurposePasswordReset, payload["purpose"])
	}
	if payload["email"] != "user@example.com" {
		t.Fatalf("unexpected email: %q", payload["email"])
	}
	if payload["jti"] == "" {
		t.Fatal("expected reset token to contain jti")
	}

	if _, err := ParseAccessToken(token); err == nil {
		t.Fatal("expected reset token to be rejected by access token parser")
	}

	parsed, err := jwt.Parse(token, func(token *jwt.Token) (interface{}, error) {
		return testResetKey(t), nil
	})
	if err != nil {
		t.Fatalf("failed to parse reset token claims: %v", err)
	}
	claims, ok := parsed.Claims.(jwt.MapClaims)
	if !ok {
		t.Fatal("expected MapClaims")
	}
	exp, _ := claims["exp"].(float64)
	iat, _ := claims["iat"].(float64)
	if int64(exp-iat) != int64((15 * time.Minute).Seconds()) {
		t.Fatalf("expected 15 minute TTL, got %v seconds", exp-iat)
	}
}

func TestTokenPurposeCannotBeForgedAcrossKeys(t *testing.T) {
	setJWTTestSecret(t)

	now := time.Now()
	forgedAccess := jwt.MapClaims{
		"purpose": TokenPurposePasswordReset,
		"exp":     now.Add(time.Hour).Unix(),
		"user_id": "user-id",
		"email":   "user@example.com",
	}
	accessKeyToken, err := signClaims(forgedAccess, testAccessKey(t))
	if err != nil {
		t.Fatalf("failed to sign forged access-key token: %v", err)
	}
	if _, err := ParsePasswordResetToken(accessKeyToken); err == nil {
		t.Fatal("expected token signed with access key to be rejected as reset token")
	}

	forgedReset := jwt.MapClaims{
		"purpose": TokenPurposeAccess,
		"exp":     now.Add(time.Hour).Unix(),
		"role":    "REVIEWER",
	}
	resetKeyToken, err := signClaims(forgedReset, testResetKey(t))
	if err != nil {
		t.Fatalf("failed to sign forged reset-key token: %v", err)
	}
	if _, err := ParseAccessToken(resetKeyToken); err == nil {
		t.Fatal("expected token signed with reset key to be rejected as access token")
	}
}

func TestExpiredAndInvalidSignatureTokensRejected(t *testing.T) {
	setJWTTestSecret(t)

	expiredAccess, err := GenerateAccessToken(map[string]string{
		"user_id": "user-id",
		"email":   "user@example.com",
		"role":    "REVIEWER",
	}, -time.Minute)
	if err != nil {
		t.Fatalf("failed to generate expired access token: %v", err)
	}
	if _, err := ParseAccessToken(expiredAccess); err == nil {
		t.Fatal("expected expired access token to be rejected")
	}

	expiredReset, err := GeneratePasswordResetToken("user-id", "user@example.com", -time.Minute)
	if err != nil {
		t.Fatalf("failed to generate expired reset token: %v", err)
	}
	if _, err := ParsePasswordResetToken(expiredReset); err == nil {
		t.Fatal("expected expired reset token to be rejected")
	}

	invalidClaims := jwt.MapClaims{
		"purpose": TokenPurposeAccess,
		"exp":     time.Now().Add(time.Hour).Unix(),
		"role":    "REVIEWER",
	}
	invalidAccess, err := signClaims(invalidClaims, []byte("wrong-signing-key"))
	if err != nil {
		t.Fatalf("failed to sign invalid access token: %v", err)
	}
	if _, err := ParseAccessToken(invalidAccess); err == nil {
		t.Fatal("expected invalid access token signature to be rejected")
	}

	invalidReset, err := signClaims(jwt.MapClaims{
		"purpose": TokenPurposePasswordReset,
		"exp":     time.Now().Add(time.Hour).Unix(),
		"user_id": "user-id",
		"email":   "user@example.com",
	}, []byte("wrong-signing-key"))
	if err != nil {
		t.Fatalf("failed to sign invalid reset token: %v", err)
	}
	if _, err := ParsePasswordResetToken(invalidReset); err == nil {
		t.Fatal("expected invalid reset token signature to be rejected")
	}
}

func validAccessClaims(now time.Time) jwt.MapClaims {
	return jwt.MapClaims{
		"iss":     ExpectedIssuer,
		"aud":     jwtTestAudience,
		"purpose": TokenPurposeAccess,
		"user_id": "user-id",
		"email":   "user@example.com",
		"role":    "REVIEWER",
		"exp":     now.Add(time.Hour).Unix(),
		"iat":     now.Unix(),
	}
}

func validResetPasswordClaims(now time.Time) jwt.MapClaims {
	return jwt.MapClaims{
		"iss":     ExpectedIssuer,
		"aud":     jwtTestAudience,
		"purpose": TokenPurposePasswordReset,
		"user_id": "user-id",
		"email":   "user@example.com",
		"exp":     now.Add(PasswordResetTokenTTL).Unix(),
		"iat":     now.Unix(),
		"nbf":     now.Unix(),
		"jti":     "test-jti",
	}
}

func signClaimsWithMethod(t *testing.T, method jwt.SigningMethod, claims jwt.MapClaims, key []byte) string {
	t.Helper()

	token := jwt.NewWithClaims(method, claims)
	signed, err := token.SignedString(key)
	if err != nil {
		t.Fatalf("failed to sign token with %s: %v", method.Alg(), err)
	}
	return signed
}

func TestJWTValidationHardening(t *testing.T) {
	setJWTTestSecret(t)
	now := time.Now()

	t.Run("HS256 valid access token accepted", func(t *testing.T) {
		token := signClaimsWithMethod(t, jwt.SigningMethodHS256, validAccessClaims(now), testAccessKey(t))
		if _, err := ParseAccessToken(token); err != nil {
			t.Fatalf("expected valid HS256 access token to be accepted: %v", err)
		}
	})

	t.Run("HS256 valid reset token accepted", func(t *testing.T) {
		token := signClaimsWithMethod(t, jwt.SigningMethodHS256, validResetPasswordClaims(now), testResetKey(t))
		if _, err := ParsePasswordResetToken(token); err != nil {
			t.Fatalf("expected valid HS256 reset token to be accepted: %v", err)
		}
	})

	t.Run("access token without exp rejected", func(t *testing.T) {
		claims := validAccessClaims(now)
		delete(claims, "exp")
		token := signClaimsWithMethod(t, jwt.SigningMethodHS256, claims, testAccessKey(t))
		if _, err := ParseAccessToken(token); err == nil {
			t.Fatal("expected access token without exp to be rejected")
		}
	})

	t.Run("reset token without exp rejected", func(t *testing.T) {
		claims := validResetPasswordClaims(now)
		delete(claims, "exp")
		token := signClaimsWithMethod(t, jwt.SigningMethodHS256, claims, testResetKey(t))
		if _, err := ParsePasswordResetToken(token); err == nil {
			t.Fatal("expected reset token without exp to be rejected")
		}
	})

	t.Run("access token without iat rejected", func(t *testing.T) {
		claims := validAccessClaims(now)
		delete(claims, "iat")
		token := signClaimsWithMethod(t, jwt.SigningMethodHS256, claims, testAccessKey(t))
		if _, err := ParseAccessToken(token); err == nil {
			t.Fatal("expected access token without iat to be rejected")
		}
	})

	t.Run("reset token without iat rejected", func(t *testing.T) {
		claims := validResetPasswordClaims(now)
		delete(claims, "iat")
		token := signClaimsWithMethod(t, jwt.SigningMethodHS256, claims, testResetKey(t))
		if _, err := ParsePasswordResetToken(token); err == nil {
			t.Fatal("expected reset token without iat to be rejected")
		}
	})

	t.Run("access token with future iat rejected", func(t *testing.T) {
		claims := validAccessClaims(now)
		claims["iat"] = now.Add(5 * time.Minute).Unix()
		token := signClaimsWithMethod(t, jwt.SigningMethodHS256, claims, testAccessKey(t))
		if _, err := ParseAccessToken(token); err == nil {
			t.Fatal("expected access token with future iat to be rejected")
		}
	})

	t.Run("reset token with future iat rejected", func(t *testing.T) {
		claims := validResetPasswordClaims(now)
		claims["iat"] = now.Add(5 * time.Minute).Unix()
		token := signClaimsWithMethod(t, jwt.SigningMethodHS256, claims, testResetKey(t))
		if _, err := ParsePasswordResetToken(token); err == nil {
			t.Fatal("expected reset token with future iat to be rejected")
		}
	})

	t.Run("reset token with future nbf rejected", func(t *testing.T) {
		claims := validResetPasswordClaims(now)
		claims["nbf"] = now.Add(5 * time.Minute).Unix()
		token := signClaimsWithMethod(t, jwt.SigningMethodHS256, claims, testResetKey(t))
		if _, err := ParsePasswordResetToken(token); err == nil {
			t.Fatal("expected reset token with future nbf to be rejected")
		}
	})

	t.Run("access token with future nbf rejected", func(t *testing.T) {
		claims := validAccessClaims(now)
		claims["nbf"] = now.Add(5 * time.Minute).Unix()
		token := signClaimsWithMethod(t, jwt.SigningMethodHS256, claims, testAccessKey(t))
		if _, err := ParseAccessToken(token); err == nil {
			t.Fatal("expected access token with future nbf to be rejected")
		}
	})

	t.Run("HS384 access token rejected", func(t *testing.T) {
		token := signClaimsWithMethod(t, jwt.SigningMethodHS384, validAccessClaims(now), testAccessKey(t))
		if _, err := ParseAccessToken(token); err == nil {
			t.Fatal("expected HS384 access token to be rejected")
		}
	})

	t.Run("HS512 access token rejected", func(t *testing.T) {
		token := signClaimsWithMethod(t, jwt.SigningMethodHS512, validAccessClaims(now), testAccessKey(t))
		if _, err := ParseAccessToken(token); err == nil {
			t.Fatal("expected HS512 access token to be rejected")
		}
	})

	t.Run("HS384 reset token rejected", func(t *testing.T) {
		token := signClaimsWithMethod(t, jwt.SigningMethodHS384, validResetPasswordClaims(now), testResetKey(t))
		if _, err := ParsePasswordResetToken(token); err == nil {
			t.Fatal("expected HS384 reset token to be rejected")
		}
	})

	t.Run("HS512 reset token rejected", func(t *testing.T) {
		token := signClaimsWithMethod(t, jwt.SigningMethodHS512, validResetPasswordClaims(now), testResetKey(t))
		if _, err := ParsePasswordResetToken(token); err == nil {
			t.Fatal("expected HS512 reset token to be rejected")
		}
	})

	t.Run("reset token with empty jti rejected", func(t *testing.T) {
		claims := validResetPasswordClaims(now)
		claims["jti"] = ""
		token := signClaimsWithMethod(t, jwt.SigningMethodHS256, claims, testResetKey(t))
		if _, err := ParsePasswordResetToken(token); err == nil {
			t.Fatal("expected reset token with empty jti to be rejected")
		}
	})

	t.Run("reset token without jti rejected", func(t *testing.T) {
		claims := validResetPasswordClaims(now)
		delete(claims, "jti")
		token := signClaimsWithMethod(t, jwt.SigningMethodHS256, claims, testResetKey(t))
		if _, err := ParsePasswordResetToken(token); err == nil {
			t.Fatal("expected reset token without jti to be rejected")
		}
	})
}

func TestLegacyGenerateTokenProducesAccessPurposeToken(t *testing.T) {
	setJWTTestSecret(t)

	token, err := GenerateToken(map[string]string{
		"user_id": "user-id",
		"email":   "user@example.com",
		"role":    "REVIEWER",
	}, time.Hour)
	if err != nil {
		t.Fatalf("failed to generate token: %v", err)
	}

	if _, err := ParseAccessToken(token); err != nil {
		t.Fatalf("expected legacy GenerateToken result to be valid access token: %v", err)
	}
	if _, err := ParsePasswordResetToken(token); err == nil {
		t.Fatal("expected legacy GenerateToken result to be rejected as reset token")
	}
}

// TestAudienceWithWhitespaceIsAccepted guards against a regression where
// parseToken compared the "aud" claim to a raw, untrimmed JWT_AUDIENCE env
// value while token generation signed the trimmed value, causing every
// token to fail audience validation whenever JWT_AUDIENCE had surrounding
// whitespace (e.g. "JWT_AUDIENCE= crs-backend" as shown in .env.example).
func TestAudienceWithWhitespaceIsAccepted(t *testing.T) {
	t.Setenv("JWT_SECRET", jwtTestSecret)
	t.Setenv("JWT_AUDIENCE", "  "+jwtTestAudience+"  ")

	accessToken, err := GenerateAccessToken(map[string]string{
		"user_id": "user-id",
		"email":   "user@example.com",
		"role":    "REVIEWER",
	}, time.Hour)
	if err != nil {
		t.Fatalf("failed to generate access token: %v", err)
	}
	if _, err := ParseAccessToken(accessToken); err != nil {
		t.Fatalf("expected access token to be accepted despite whitespace in JWT_AUDIENCE: %v", err)
	}

	resetToken, err := GeneratePasswordResetToken("user-id", "user@example.com", PasswordResetTokenTTL)
	if err != nil {
		t.Fatalf("failed to generate reset token: %v", err)
	}
	if _, err := ParsePasswordResetToken(resetToken); err != nil {
		t.Fatalf("expected reset token to be accepted despite whitespace in JWT_AUDIENCE: %v", err)
	}
}

func TestJWTConfigValidation(t *testing.T) {
	t.Run("rejects empty and short secrets", func(t *testing.T) {
		for _, secret := range []string{"", "   ", "short", "Template", "secret"} {
			t.Setenv("JWT_SECRET", secret)
			t.Setenv("JWT_AUDIENCE", jwtTestAudience)
			if err := ValidateConfig(); err == nil || strings.Contains(err.Error(), secret) && secret != "" {
				t.Fatalf("expected generic validation error for configured secret")
			}
		}
	})
	t.Run("accepts a 32 byte secret and audience", func(t *testing.T) {
		t.Setenv("JWT_SECRET", "12345678901234567890123456789012")
		t.Setenv("JWT_AUDIENCE", jwtTestAudience)
		if err := ValidateConfig(); err != nil {
			t.Fatalf("expected valid config: %v", err)
		}
	})
	t.Run("rejects missing audience", func(t *testing.T) {
		t.Setenv("JWT_SECRET", jwtTestSecret)
		t.Setenv("JWT_AUDIENCE", "  ")
		if err := ValidateConfig(); err == nil {
			t.Fatal("expected missing audience to fail")
		}
	})
}

func TestIssuerAndAudienceAreRequired(t *testing.T) {
	setJWTTestSecret(t)
	now := time.Now()
	for _, tc := range []struct {
		name, claim string
		value       any
	}{
		{"missing issuer", "iss", nil},
		{"wrong issuer", "iss", "another-issuer"},
		{"missing audience", "aud", nil},
		{"wrong audience", "aud", "another-service"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			claims := validAccessClaims(now)
			if tc.value == nil {
				delete(claims, tc.claim)
			} else {
				claims[tc.claim] = tc.value
			}
			token := signClaimsWithMethod(t, jwt.SigningMethodHS256, claims, testAccessKey(t))
			if _, err := ParseAccessToken(token); err == nil {
				t.Fatal("expected invalid issuer/audience to be rejected")
			}
		})
	}
}
