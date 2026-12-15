package identity

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

const (
	identityKey = "agent365_identity"
	UserIDKey   = "user_id"
	TenantIDKey = "tenant_id"
)

type Claims struct {
	UserID   uint64 `json:"user_id"`
	TenantID uint64 `json:"tenant_id"`
	Role     string `json:"role"`
	jwt.RegisteredClaims
}

type Identity struct {
	UserID   uint64 `json:"user_id"`
	TenantID uint64 `json:"tenant_id"`
	Role     string `json:"role"`
}

func issueToken(secret []byte, uid, tid uint64, role string) (string, time.Time, error) {
	now := time.Now()
	expiresAt := now.Add(12 * time.Hour)
	claims := Claims{
		UserID: uid, TenantID: tid, Role: role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "agent365-user",
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(secret)
	return signed, expiresAt, err
}

func AuthMiddleware(secret []byte) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if !strings.HasPrefix(header, "Bearer ") {
			writeError(c, http.StatusUnauthorized, "missing bearer token")
			c.Abort()
			return
		}

		raw := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
		if raw == "" {
			writeError(c, http.StatusUnauthorized, "missing bearer token")
			c.Abort()
			return
		}

		claims := &Claims{}
		token, err := jwt.ParseWithClaims(raw, claims, func(token *jwt.Token) (any, error) {
			if token.Method != jwt.SigningMethodHS256 {
				return nil, errors.New("unexpected signing method")
			}
			return secret, nil
		}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
		if err != nil || token == nil || !token.Valid || claims.UserID == 0 || claims.TenantID == 0 {
			writeError(c, http.StatusUnauthorized, "invalid or expired token")
			c.Abort()
			return
		}

		identity := Identity{UserID: claims.UserID, TenantID: claims.TenantID, Role: claims.Role}
		c.Set(identityKey, identity)
		// RBAC middleware consumes these two typed values.
		c.Set(UserIDKey, claims.UserID)
		c.Set(TenantIDKey, claims.TenantID)
		c.Next()
	}
}

func currentIdentity(c *gin.Context) (Identity, bool) {
	value, ok := c.Get(identityKey)
	if !ok {
		return Identity{}, false
	}
	identity, ok := value.(Identity)
	return identity, ok
}
