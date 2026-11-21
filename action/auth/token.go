package auth

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"personal/domain"
	"personal/gateways"
)

// TokenHandler serves `POST /oauth/token`: the authorization_code and
// refresh_token grants. CIMD clients are public; the static client must
// authenticate with its secret.
func TokenHandler(c *gin.Context) {
	c.Header("Cache-Control", "no-store")

	clientID, ok := authenticateClient(c)
	if !ok {
		return
	}

	switch c.PostForm("grant_type") {
	case "authorization_code":
		exchangeAuthorizationCode(c, clientID)
	case "refresh_token":
		exchangeRefreshToken(c, clientID)
	default:
		tokenError(c, http.StatusBadRequest, "unsupported_grant_type", "grant_type must be authorization_code or refresh_token")
	}
}

// authenticateClient returns the client_id of the request. The static client
// must send its secret via client_secret_post or client_secret_basic; any
// other client must send none. On failure it writes invalid_client.
func authenticateClient(c *gin.Context) (string, bool) {
	clientID, secret := c.PostForm("client_id"), c.PostForm("client_secret")
	if basicID, basicSecret, hasBasic := c.Request.BasicAuth(); hasBasic {
		if secret != "" {
			c.Header("WWW-Authenticate", `Basic realm="oauth"`)
			tokenError(c, http.StatusUnauthorized, "invalid_client", "conflicting client credentials")
			return "", false
		}
		// RFC 6749 2.3.1: Basic credentials are form-urlencoded first.
		if id, err := url.QueryUnescape(basicID); err == nil {
			basicID = id
		}
		if sec, err := url.QueryUnescape(basicSecret); err == nil {
			basicSecret = sec
		}
		if clientID != "" && clientID != basicID {
			c.Header("WWW-Authenticate", `Basic realm="oauth"`)
			tokenError(c, http.StatusUnauthorized, "invalid_client", "conflicting client credentials")
			return "", false
		}
		clientID, secret = basicID, basicSecret
	}

	if isStaticClient(clientID) {
		if !staticSecretMatches(secret) {
			c.Header("WWW-Authenticate", `Basic realm="oauth"`)
			tokenError(c, http.StatusUnauthorized, "invalid_client", "invalid client secret")
			return "", false
		}
		return clientID, true
	}
	if secret != "" {
		tokenError(c, http.StatusUnauthorized, "invalid_client", "this client is public and must not send a secret")
		return "", false
	}
	return clientID, true
}

func exchangeAuthorizationCode(c *gin.Context, clientID string) {
	ctx := c.Request.Context()
	db := gateways.DBFromContext(ctx)

	code, err := db.ConsumeOAuthCode(ctx, HashToken(c.PostForm("code")))
	if err != nil {
		tokenError(c, http.StatusInternalServerError, "server_error", "failed to read authorization code")
		return
	}
	if code == nil {
		tokenError(c, http.StatusBadRequest, "invalid_grant", "invalid or expired authorization code")
		return
	}
	if clientID != code.ClientID {
		tokenError(c, http.StatusBadRequest, "invalid_grant", "authorization code was issued to another client")
		return
	}
	if c.PostForm("redirect_uri") != code.RedirectURI {
		tokenError(c, http.StatusBadRequest, "invalid_grant", "redirect_uri does not match")
		return
	}
	if !verifyPKCE(c.PostForm("code_verifier"), code.CodeChallenge) {
		tokenError(c, http.StatusBadRequest, "invalid_grant", "invalid code_verifier")
		return
	}
	if resource := c.PostForm("resource"); resource != "" && resource != code.Resource {
		tokenError(c, http.StatusBadRequest, "invalid_target", "resource does not match")
		return
	}

	issueTokens(c, code.ClientID, code.UserID, code.Resource, uuid.New(), "")
}

func exchangeRefreshToken(c *gin.Context, clientID string) {
	ctx := c.Request.Context()
	db := gateways.DBFromContext(ctx)

	token, err := db.GetOAuthRefreshToken(ctx, HashToken(c.PostForm("refresh_token")))
	if err != nil {
		tokenError(c, http.StatusInternalServerError, "server_error", "failed to read refresh token")
		return
	}
	if token == nil || !token.ExpiresAt.After(time.Now()) || clientID != token.ClientID {
		tokenError(c, http.StatusBadRequest, "invalid_grant", "invalid, expired or revoked refresh token")
		return
	}
	if resource := c.PostForm("resource"); resource != "" && resource != token.Resource {
		tokenError(c, http.StatusBadRequest, "invalid_target", "resource does not match")
		return
	}

	if token.UsedAt != nil {
		if time.Since(*token.UsedAt) > refreshReuseWindow {
			if err := db.DeleteOAuthRefreshTokenFamily(ctx, token.FamilyID); err != nil {
				tokenError(c, http.StatusInternalServerError, "server_error", "failed to revoke refresh token")
				return
			}
			tokenError(c, http.StatusBadRequest, "invalid_grant", "invalid, expired or revoked refresh token")
			return
		}
		issueTokens(c, token.ClientID, token.UserID, token.Resource, token.FamilyID, "")
		return
	}

	issueTokens(c, token.ClientID, token.UserID, token.Resource, token.FamilyID, token.TokenHash)
}

// issueTokens signs an access token and stores a new refresh token in the
// family; with rotateHash set, that token is marked used in the same transaction.
func issueTokens(c *gin.Context, clientID string, userID int64, resource string, familyID uuid.UUID, rotateHash string) {
	ctx := c.Request.Context()
	db := gateways.DBFromContext(ctx)

	user, err := db.GetUser(ctx, domain.UserFilter{ID: userID})
	if err != nil {
		tokenError(c, http.StatusInternalServerError, "server_error", "failed to load user")
		return
	}
	if user == nil {
		tokenError(c, http.StatusBadRequest, "invalid_grant", "user no longer exists")
		return
	}

	now := time.Now()
	claims := &Claims{
		UserID:   user.ID,
		UserName: user.Name,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    BaseAuthURL,
			Subject:   strconv.FormatInt(user.ID, 10),
			Audience:  jwt.ClaimStrings{resource},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(accessTokenExpiry)),
		},
	}
	accessToken, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(jwtSecret)
	if err != nil {
		tokenError(c, http.StatusInternalServerError, "server_error", "failed to sign access token")
		return
	}

	refreshToken, err := generateRandomToken()
	if err != nil {
		tokenError(c, http.StatusInternalServerError, "server_error", "failed to generate refresh token")
		return
	}
	next := domain.OAuthRefreshToken{
		TokenHash: HashToken(refreshToken),
		FamilyID:  familyID,
		ClientID:  clientID,
		UserID:    user.ID,
		Resource:  resource,
		ExpiresAt: now.Add(refreshTokenExpiry),
	}
	if rotateHash != "" {
		err = db.RotateOAuthRefreshToken(ctx, rotateHash, next)
	} else {
		err = db.CreateOAuthRefreshToken(ctx, next)
	}
	if err != nil {
		tokenError(c, http.StatusInternalServerError, "server_error", "failed to store refresh token")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"access_token":  accessToken,
		"token_type":    "Bearer",
		"expires_in":    int(accessTokenExpiry.Seconds()),
		"refresh_token": refreshToken,
	})
}

func verifyPKCE(verifier, challenge string) bool {
	if len(verifier) < 43 || len(verifier) > 128 {
		return false
	}
	sum := sha256.Sum256([]byte(verifier))
	expected := base64.RawURLEncoding.EncodeToString(sum[:])
	return subtle.ConstantTimeCompare([]byte(expected), []byte(challenge)) == 1
}

func tokenError(c *gin.Context, status int, code, description string) {
	c.JSON(status, gin.H{"error": code, "error_description": description})
}
