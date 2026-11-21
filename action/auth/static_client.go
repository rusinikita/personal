package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/url"
	"os"
	"strings"
)

// StaticClient is the one confidential client loaded from env vars at
// startup, for clients without CIMD support (Gemini). Nil when
// OAUTH_CLIENT_ID is not set.
type StaticClient struct {
	ClientID     string
	ClientSecret string
	RedirectURIs []string
}

// StaticOAuthClient is set by InitializeAuth from LoadStaticClient.
var StaticOAuthClient *StaticClient

// LoadStaticClient reads OAUTH_CLIENT_ID, OAUTH_CLIENT_SECRET and
// OAUTH_CLIENT_REDIRECT_URIS. All three unset returns nil; a partial or
// invalid configuration returns an error.
func LoadStaticClient() (*StaticClient, error) {
	id := os.Getenv("OAUTH_CLIENT_ID")
	secret := os.Getenv("OAUTH_CLIENT_SECRET")
	rawURIs := os.Getenv("OAUTH_CLIENT_REDIRECT_URIS")

	if id == "" && secret == "" && rawURIs == "" {
		return nil, nil
	}
	if id == "" || secret == "" || rawURIs == "" {
		return nil, errors.New("OAUTH_CLIENT_ID, OAUTH_CLIENT_SECRET and OAUTH_CLIENT_REDIRECT_URIS must be set together")
	}
	if strings.Contains(id, "://") {
		return nil, errors.New("OAUTH_CLIENT_ID must not be a URL")
	}

	var redirectURIs []string
	for _, raw := range strings.Split(rawURIs, ",") {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		u, err := url.Parse(raw)
		if err != nil || u.Scheme == "" || u.Host == "" || u.Fragment != "" {
			return nil, errors.New("OAUTH_CLIENT_REDIRECT_URIS must contain absolute URLs without fragments")
		}
		redirectURIs = append(redirectURIs, raw)
	}
	if len(redirectURIs) == 0 {
		return nil, errors.New("OAUTH_CLIENT_REDIRECT_URIS has no redirect URIs")
	}

	return &StaticClient{ClientID: id, ClientSecret: secret, RedirectURIs: redirectURIs}, nil
}

// isStaticClient reports whether clientID is the configured static client.
func isStaticClient(clientID string) bool {
	return StaticOAuthClient != nil && clientID == StaticOAuthClient.ClientID
}

// staticSecretMatches compares secret with the static client secret in constant time.
func staticSecretMatches(secret string) bool {
	return StaticOAuthClient != nil &&
		subtle.ConstantTimeCompare([]byte(secret), []byte(StaticOAuthClient.ClientSecret)) == 1
}

// resolveClient returns the static client as metadata, or fetches the CIMD
// document for any other client_id.
func resolveClient(ctx context.Context, clientID string) (*ClientMetadata, error) {
	if isStaticClient(clientID) {
		return &ClientMetadata{
			ClientID:                StaticOAuthClient.ClientID,
			RedirectURIs:            StaticOAuthClient.RedirectURIs,
			TokenEndpointAuthMethod: "client_secret_post",
		}, nil
	}
	return fetchClientMetadata(ctx, clientID)
}
