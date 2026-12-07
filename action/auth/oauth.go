package auth

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"personal/domain"
	"personal/gateways"
)

const (
	accessTokenExpiry  = time.Hour
	refreshTokenExpiry = 30 * 24 * time.Hour
	refreshReuseWindow = 30 * time.Second
	authCodeExpiry     = 10 * time.Minute

	mcpPath = "/app/mcp"
)

var BaseAuthURL = "http://localhost:8081"

var jwtSecret []byte

// InitializeAuth initializes the JWT secret and base URL from environment variables.
// This function must be called before using any OAuth functionality.
func InitializeAuth() {
	BaseAuthURL = os.Getenv("BASE_URL")
	if BaseAuthURL == "" {
		log.Fatal("BASE_URL environment variable not set")
	}

	jwtSecretEnv := os.Getenv("JWT_SECRET")
	if jwtSecretEnv == "" {
		log.Fatal("JWT_SECRET environment variable not set")
	}
	jwtSecret = []byte(jwtSecretEnv)

	if err := InitializeScreenKeys(os.Getenv("SCREEN_KEY_ALPHABET")); err != nil {
		log.Fatal(err)
	}

	staticClient, err := LoadStaticClient()
	if err != nil {
		log.Fatalf("static OAuth client: %v", err)
	}
	StaticOAuthClient = staticClient
}

// MCPResourceURL is the protected resource: the audience of every access token.
func MCPResourceURL() string {
	return BaseAuthURL + mcpPath
}

func protectedResourceMetadataURL() string {
	return BaseAuthURL + "/.well-known/oauth-protected-resource" + mcpPath
}

// Claims are the custom JWT claims of both the OAuth access token and the
// web session cookie. UserName is only consumed by the web session flow
// (rendered into the shell's user menu, see webui-spec.md). Access tokens
// additionally set Audience to the MCP URL; session cookies leave it empty.
type Claims struct {
	UserID   int64  `json:"user_id"`
	UserName string `json:"username"`
	jwt.RegisteredClaims
}

// authenticateUser returns the user from the users table whose name and
// bcrypt password hash match, or nil if none match. Shared by the OAuth
// authorization-code flow and the web session login flow.
func authenticateUser(ctx context.Context, username, password string) (*domain.User, error) {
	db := gateways.DBFromContext(ctx)
	if db == nil {
		return nil, fmt.Errorf("database not available in context")
	}
	if username == "" {
		return nil, nil
	}
	user, err := db.GetUser(ctx, domain.UserFilter{Name: username})
	if err != nil || user == nil {
		return nil, err
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		return nil, nil
	}
	return user, nil
}

// authorizationServerMetadata is the RFC 8414 document.
type authorizationServerMetadata struct {
	Issuer                                     string   `json:"issuer"`
	AuthorizationEndpoint                      string   `json:"authorization_endpoint"`
	TokenEndpoint                              string   `json:"token_endpoint"`
	ResponseTypesSupported                     []string `json:"response_types_supported"`
	ResponseModesSupported                     []string `json:"response_modes_supported"`
	GrantTypesSupported                        []string `json:"grant_types_supported"`
	TokenEndpointAuthMethodsSupported          []string `json:"token_endpoint_auth_methods_supported"`
	CodeChallengeMethodsSupported              []string `json:"code_challenge_methods_supported"`
	ScopesSupported                            []string `json:"scopes_supported"`
	ClientIDMetadataDocumentSupported          bool     `json:"client_id_metadata_document_supported"`
	AuthorizationResponseISSParameterSupported bool     `json:"authorization_response_iss_parameter_supported"`
}

// WellKnownHandler serves `/.well-known/oauth-authorization-server`.
func WellKnownHandler(c *gin.Context) {
	authMethods := []string{"none"}
	if StaticOAuthClient != nil {
		authMethods = append(authMethods, "client_secret_post", "client_secret_basic")
	}
	c.JSON(http.StatusOK, authorizationServerMetadata{
		Issuer:                                     BaseAuthURL,
		AuthorizationEndpoint:                      BaseAuthURL + "/oauth/authorize",
		TokenEndpoint:                              BaseAuthURL + "/oauth/token",
		ResponseTypesSupported:                     []string{"code"},
		ResponseModesSupported:                     []string{"query"},
		GrantTypesSupported:                        []string{"authorization_code", "refresh_token"},
		TokenEndpointAuthMethodsSupported:          authMethods,
		CodeChallengeMethodsSupported:              []string{"S256"},
		ScopesSupported:                            []string{"offline_access"},
		ClientIDMetadataDocumentSupported:          true,
		AuthorizationResponseISSParameterSupported: true,
	})
}

// ProtectedResourceHandler serves the RFC 9728 document for the MCP endpoint.
func ProtectedResourceHandler(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"resource":                 MCPResourceURL(),
		"authorization_servers":    []string{BaseAuthURL},
		"bearer_methods_supported": []string{"header"},
		"scopes_supported":         []string{"offline_access"},
	})
}

// Middleware protects the MCP endpoint with a bearer access token.
func Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		challenge := `Bearer resource_metadata="` + protectedResourceMetadataURL() + `"`

		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.Header("WWW-Authenticate", challenge)
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error":             "invalid_request",
				"error_description": "Authorization header is missing",
			})
			return
		}

		tokenString, ok := strings.CutPrefix(authHeader, "Bearer ")
		if !ok {
			c.Header("WWW-Authenticate", challenge+`, error="invalid_request"`)
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error":             "invalid_request",
				"error_description": "Invalid authorization header format",
			})
			return
		}

		claims := &Claims{}
		token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
			return jwtSecret, nil
		},
			jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
			jwt.WithIssuer(BaseAuthURL),
			jwt.WithAudience(MCPResourceURL()),
			jwt.WithExpirationRequired(),
		)
		if err != nil || !token.Valid {
			c.Header("WWW-Authenticate", challenge+`, error="invalid_token"`)
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error":             "invalid_token",
				"error_description": "Invalid or expired token",
			})
			return
		}

		c.Request = c.Request.WithContext(gateways.WithUserID(c.Request.Context(), claims.UserID))

		c.Next()
	}
}
