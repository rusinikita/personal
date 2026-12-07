package auth

// Screen links: a personal ?key= link for the screen pages a display opens
// without a login. See docs/functions/auth-spec.md ("Screen links").

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sqids/sqids-go"

	"personal/domain"
	"personal/gateways"
)

// ScreenPages are the paths a screen key opens, in the order the profile page lists them.
var ScreenPages = []string{"/web/plan/eink", "/web/achievements/eink", "/web/progress", "/web/plan/feed.ics"}

const screenKeyAlphabetChars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

var screenKeys *sqids.Sqids

// InitializeScreenKeys sets the secret Sqids alphabet of screen keys; it
// must be a shuffle of a-zA-Z0-9.
func InitializeScreenKeys(alphabet string) error {
	if len(alphabet) != len(screenKeyAlphabetChars) || sortedChars(alphabet) != sortedChars(screenKeyAlphabetChars) {
		return errors.New("SCREEN_KEY_ALPHABET must be a shuffle of a-zA-Z0-9")
	}
	s, err := sqids.New(sqids.Options{Alphabet: alphabet})
	if err != nil {
		return fmt.Errorf("SCREEN_KEY_ALPHABET: %w", err)
	}
	screenKeys = s
	return nil
}

func sortedChars(s string) string {
	b := []byte(s)
	sort.Slice(b, func(i, j int) bool { return b[i] < b[j] })
	return string(b)
}

// NewScreenKey replaces the user's key with one with a new random secret,
// so links with the old key stop working.
func NewScreenKey(ctx context.Context, db gateways.DB, userID int64) (domain.UserKey, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return domain.UserKey{}, err
	}
	// [1, 2^62)
	secret := int64(binary.BigEndian.Uint64(b[:])>>2) | 1
	key := domain.UserKey{UserID: userID, Secret: secret, CreatedAt: time.Now().UTC()}
	if err := db.ReplaceUserKey(ctx, key); err != nil {
		return domain.UserKey{}, err
	}
	return key, nil
}

// EncodeScreenKey returns the `key` query value of a stored key: Sqids of [user_id, secret].
func EncodeScreenKey(key domain.UserKey) (string, error) {
	if screenKeys == nil {
		return "", errors.New("screen keys are not initialized")
	}
	return screenKeys.Encode([]uint64{uint64(key.UserID), uint64(key.Secret)})
}

// ScreenMiddleware reads the user only from the ?key= screen key: it must
// decode to exactly [user_id, secret], encode back to the same string and
// match the user's stored secret. Anything else is a plain 401, since a
// display can't log in.
func ScreenMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, ok := screenKeyUser(c)
		if !ok {
			c.Abort()
			c.String(http.StatusUnauthorized, "invalid or missing screen key")
			return
		}
		c.Request = c.Request.WithContext(gateways.WithUserID(c.Request.Context(), userID))
		c.Next()
	}
}

func screenKeyUser(c *gin.Context) (int64, bool) {
	raw := c.Query("key")
	if raw == "" || screenKeys == nil {
		return 0, false
	}
	numbers := screenKeys.Decode(raw)
	if len(numbers) != 2 {
		return 0, false
	}
	if again, err := screenKeys.Encode(numbers); err != nil || again != raw {
		return 0, false
	}
	userID, secret := numbers[0], numbers[1]
	if userID == 0 {
		return 0, false
	}

	db := gateways.DBFromContext(c.Request.Context())
	if db == nil {
		return 0, false
	}
	stored, err := db.GetUserKey(c.Request.Context(), int64(userID))
	if err != nil || stored == nil {
		return 0, false
	}
	want := []byte(strconv.FormatUint(uint64(stored.Secret), 10))
	got := []byte(strconv.FormatUint(secret, 10))
	if subtle.ConstantTimeCompare(want, got) != 1 {
		return 0, false
	}
	return int64(userID), true
}
