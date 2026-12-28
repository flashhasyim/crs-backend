package middleware

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/CRS-Project/crs-backend/internal/entity"
	myerror "github.com/CRS-Project/crs-backend/internal/pkg/error"
	myjwt "github.com/CRS-Project/crs-backend/internal/pkg/jwt"
	"github.com/CRS-Project/crs-backend/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

const (
	MESSAGE_FAILED_VERIFY_TOKEN = "failed to verify token"
	MESSAGE_USER_NOT_AUTHORIZED = "user not authorized"
	MESSAGE_API_IS_LOCKED       = "api is now locked"
)

var (
	ErrTokenInvalid    = myerror.New("token invalid", http.StatusUnauthorized)
	ErrTokenNotFound   = myerror.New("token not found", http.StatusUnauthorized)
	ErrTokenExpired    = myerror.New("token expired", http.StatusUnauthorized)
	ErrRoleNotAllowed  = myerror.New("role not allowed", http.StatusForbidden)
	ErrTokenNotAllowed = myerror.New("token not allowed", http.StatusUnauthorized)
)

func (m Middleware) OnlyAllow(roles ...string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		roleValue, exists := ctx.Get("role")
		userRole, ok := roleValue.(string)
		if !exists || !ok || strings.TrimSpace(userRole) == "" {
			res := response.NewFailed(MESSAGE_FAILED_VERIFY_TOKEN, ErrTokenNotAllowed)
			res.SendWithAbort(ctx)
			return
		}

		for _, role := range roles {
			if userRole == role {
				ctx.Next()
				return
			}
		}

		res := response.NewFailed(MESSAGE_USER_NOT_AUTHORIZED, ErrRoleNotAllowed)
		res.SendWithAbort(ctx)
	}
}

func (m Middleware) Authenticate() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		authHeader := ctx.GetHeader("Authorization")
		if authHeader == "" {
			res := response.NewFailed(MESSAGE_FAILED_VERIFY_TOKEN, ErrTokenNotFound)
			res.SendWithAbort(ctx)
			return
		}

		if !strings.Contains(authHeader, "Bearer ") {
			res := response.NewFailed(MESSAGE_FAILED_VERIFY_TOKEN, ErrTokenInvalid)
			res.SendWithAbort(ctx)
			return
		}

		authHeader = strings.Replace(authHeader, "Bearer ", "", -1)

		idToken, err := myjwt.ParseAccessToken(authHeader)
		if err != nil {
			if err.Error() == "token expired" {
				res := response.NewFailed(MESSAGE_FAILED_VERIFY_TOKEN, ErrTokenExpired)
				res.SendWithAbort(ctx)
				return
			}

			res := response.NewFailed(MESSAGE_FAILED_VERIFY_TOKEN, ErrTokenInvalid)
			res.SendWithAbort(ctx)
			return
		}

		role, ok := idToken["role"]
		if !ok || strings.TrimSpace(role) == "" {
			res := response.NewFailed(MESSAGE_FAILED_VERIFY_TOKEN, ErrTokenNotAllowed)
			res.SendWithAbort(ctx)
			return
		}

		// Stateful validation against the database: a token is only accepted
		// while the user still exists (not soft-deleted) and the token was
		// issued at or after the user's last credential change. This revokes
		// stolen/old access tokens once the account is deleted or its
		// password/email is changed. Skipped when no DB is wired (unit tests).
		if m.db != nil {
			var user entity.User
			if err := m.db.WithContext(ctx.Request.Context()).
				Select("id", "password_changed_at").
				Take(&user, "id = ?", idToken["user_id"]).Error; err != nil {
				response.NewFailed(MESSAGE_FAILED_VERIFY_TOKEN, ErrTokenInvalid).SendWithAbort(ctx)
				return
			}

			if user.PasswordChangedAt != nil {
				iatUnix, perr := strconv.ParseInt(idToken["iat"], 10, 64)
				if perr != nil || iatUnix < user.PasswordChangedAt.Unix() {
					response.NewFailed(MESSAGE_FAILED_VERIFY_TOKEN, ErrTokenInvalid).SendWithAbort(ctx)
					return
				}
			}
		}

		ctx.Set("token", authHeader)
		ctx.Set("payload", idToken)
		ctx.Set("user_id", idToken["user_id"])
		ctx.Set("email", idToken["email"])
		ctx.Set("role", role)
		ctx.Next()
	}
}
