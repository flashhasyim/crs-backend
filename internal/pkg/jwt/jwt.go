package myjwt

import (
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	myerror "github.com/CRS-Project/crs-backend/internal/pkg/error"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	TokenPurposeAccess        = "access"
	TokenPurposePasswordReset = "password_reset"
	PasswordResetTokenTTL     = 15 * time.Minute
	MinimumSecretBytes        = 32
	ExpectedIssuer            = "CRS Backend 2025"
)

// ValidateConfig checks the JWT settings required by the REST API. It never
// includes configured values in errors so callers can safely log the result.
func ValidateConfig() error {
	if _, err := getSecretKey(); err != nil {
		return err
	}
	if _, err := getAudience(); err != nil {
		return err
	}
	return nil
}

func GenerateAccessToken(payload map[string]string, ExpiredAt time.Duration) (string, error) {
	claims := jwt.MapClaims{}
	for key, value := range payload {
		claims[key] = value
	}

	now := time.Now()
	claims["exp"] = now.Add(ExpiredAt).Unix()
	claims["iat"] = now.Unix()
	claims["iss"] = ExpectedIssuer
	audience, err := getAudience()
	if err != nil {
		return "", err
	}
	claims["aud"] = audience
	claims["purpose"] = TokenPurposeAccess

	key, err := getAccessKey()
	if err != nil {
		return "", err
	}
	return signClaims(claims, key)
}

func GeneratePasswordResetToken(userID, email string, ExpiredAt time.Duration) (string, error) {
	now := time.Now()
	claims := jwt.MapClaims{
		"user_id": userID,
		"email":   email,
		"exp":     now.Add(ExpiredAt).Unix(),
		"iat":     now.Unix(),
		"nbf":     now.Unix(),
		"iss":     ExpectedIssuer,
		"purpose": TokenPurposePasswordReset,
		"jti":     uuid.NewString(),
	}
	audience, err := getAudience()
	if err != nil {
		return "", err
	}
	claims["aud"] = audience

	key, err := getPasswordResetKey()
	if err != nil {
		return "", err
	}
	return signClaims(claims, key)
}

func GenerateToken(payload map[string]string, ExpiredAt time.Duration) (string, error) {
	return GenerateAccessToken(payload, ExpiredAt)
}

func ParseAccessToken(tokenString string) (map[string]string, error) {
	key, err := getAccessKey()
	if err != nil {
		return nil, err
	}
	return parseToken(tokenString, key, TokenPurposeAccess)
}

func ParsePasswordResetToken(tokenString string) (map[string]string, error) {
	key, err := getPasswordResetKey()
	if err != nil {
		return nil, err
	}
	payload, err := parseToken(tokenString, key, TokenPurposePasswordReset)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(payload["jti"]) == "" {
		return nil, myerror.New("token invalid", http.StatusUnauthorized)
	}

	return payload, nil
}

func GetPayloadInsideToken(tokenString string) (map[string]string, error) {
	return ParseAccessToken(tokenString)
}

func IsValid(tokenString string) (bool, error) {
	if _, err := ParseAccessToken(tokenString); err != nil {
		return false, err
	}

	return true, nil
}

func signClaims(claims jwt.MapClaims, key []byte) (string, error) {
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(key)
}

func parseToken(tokenString string, key []byte, expectedPurpose string) (map[string]string, error) {
	// Use the same trimmed value generators sign into the "aud" claim with
	// (getAudience), not a raw os.Getenv read: otherwise stray whitespace in
	// JWT_AUDIENCE makes every token fail audience validation.
	audience, err := getAudience()
	if err != nil {
		return nil, myerror.New("token invalid", http.StatusUnauthorized)
	}

	token, err := jwt.Parse(
		tokenString,
		func(token *jwt.Token) (interface{}, error) {
			if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok || token.Method.Alg() != jwt.SigningMethodHS256.Alg() {
				return nil, jwt.ErrSignatureInvalid
			}
			return key, nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
		jwt.WithIssuer(ExpectedIssuer),
		jwt.WithAudience(audience),
	)
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, myerror.New("token expired", http.StatusUnauthorized)
		}
		return nil, myerror.New("token invalid", http.StatusUnauthorized)
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok || !token.Valid {
		return nil, myerror.New("token invalid", http.StatusUnauthorized)
	}

	iat, ok := claims["iat"].(float64)
	if !ok || iat <= 0 {
		return nil, myerror.New("token invalid", http.StatusUnauthorized)
	}

	purpose, ok := claims["purpose"].(string)
	if !ok || purpose != expectedPurpose {
		return nil, myerror.New("token invalid", http.StatusUnauthorized)
	}

	payload := make(map[string]string)
	for key, value := range claims {
		if strValue, ok := value.(string); ok {
			payload[key] = strValue
		}
	}

	// Expose the issued-at timestamp as a string so callers (auth middleware,
	// password-reset flow) can reject tokens issued before a credential change
	// without re-parsing the token.
	payload["iat"] = strconv.FormatInt(int64(iat), 10)

	return payload, nil
}

func getAccessKey() ([]byte, error) {
	secret, err := getSecretKey()
	return []byte(secret), err
}

func getPasswordResetKey() ([]byte, error) {
	secret, err := getSecretKey()
	if err != nil {
		return nil, err
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("crs-backend:password-reset-token:v1"))
	return mac.Sum(nil), nil
}

func getSecretKey() (string, error) {
	secretKey := strings.TrimSpace(os.Getenv("JWT_SECRET"))
	if len([]byte(secretKey)) < MinimumSecretBytes || strings.EqualFold(secretKey, "template") || strings.EqualFold(secretKey, "secret") {
		return "", errors.New("JWT_SECRET must be configured with at least 32 bytes")
	}
	return secretKey, nil
}

func getAudience() (string, error) {
	audience := strings.TrimSpace(os.Getenv("JWT_AUDIENCE"))
	if audience == "" {
		return "", errors.New("JWT_AUDIENCE must be configured")
	}
	return audience, nil
}
