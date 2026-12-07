package tests

// Covers the screen links from docs/functions/auth-spec.md: ScreenMiddleware
// in front of GET /web/progress, GET /web/achievements/eink and
// GET /web/plan/eink.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sqids/sqids-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"personal/action/achievements"
	"personal/action/auth"
	"personal/action/planning"
	"personal/action/progress"
	"personal/gateways"
)

const testScreenKeyAlphabet = "Qa7Wb1EcRd2TfYg3UhIj4OkPl5ZmXn6CoVpB8qNrMs9LtKuJ0vHwGxFyDzSiAe"

// screenRouter serves the screen pages behind ScreenMiddleware the same way
// transport/web does: the user comes only from the ?key= screen key.
func (s *IntegrationTestSuite) screenRouter() *gin.Engine {
	require.NoError(s.T(), auth.InitializeScreenKeys(testScreenKeyAlphabet))

	gin.SetMode(gin.TestMode)
	r := gin.New()
	withDB := func(c *gin.Context) {
		c.Request = c.Request.WithContext(gateways.WithDB(c.Request.Context(), s.Repo()))
		c.Next()
	}
	r.GET("/web/progress", withDB, auth.ScreenMiddleware(), progress.DashboardWebHandler)
	r.GET("/web/achievements/eink", withDB, auth.ScreenMiddleware(), achievements.EinkDashboardWebHandler)
	r.GET("/web/goals/eink", achievements.LegacyEinkRedirectWebHandler)
	r.GET("/web/plan/eink", withDB, auth.ScreenMiddleware(), planning.EinkWebHandler)
	r.GET("/web/plan/feed.ics", withDB, auth.ScreenMiddleware(), planning.FeedWebHandler)
	return r
}

// screenKey makes a new screen key for the user of ctx and returns its ?key= value.
func (s *IntegrationTestSuite) screenKey(ctx context.Context) string {
	require.NoError(s.T(), auth.InitializeScreenKeys(testScreenKeyAlphabet))
	key, err := auth.NewScreenKey(ctx, s.Repo(), gateways.UserIDFromContext(ctx))
	require.NoError(s.T(), err)
	encoded, err := auth.EncodeScreenKey(key)
	require.NoError(s.T(), err)
	return encoded
}

func encodeWith(t require.TestingT, alphabet string, numbers ...uint64) string {
	enc, err := sqids.New(sqids.Options{Alphabet: alphabet})
	require.NoError(t, err)
	key, err := enc.Encode(numbers)
	require.NoError(t, err)
	return key
}

func (s *IntegrationTestSuite) TestScreenKey_OpensScreenPagesOfItsUser() {
	ctx := s.Context()
	other := s.otherUserContext(ctx)
	r := s.screenRouter()
	endsAt := time.Now().AddDate(0, 0, 7).Format(time.RFC3339)
	s.createPlan(ctx, "Мой фокус", endsAt, planBlock(s.planActivity(ctx, "Греческий"), "Карточки", "vital"))
	s.createPlan(other, "Чужой фокус", endsAt, planBlock(s.planActivity(other, "Зал"), "Присед", "vital"))
	key := s.screenKey(ctx)
	otherKey := s.screenKey(other)

	for _, page := range auth.ScreenPages {
		w := serve(r, http.MethodGet, page+"?key="+key, nil)
		assert.Equal(s.T(), http.StatusOK, w.Code, page)
	}

	html := serve(r, http.MethodGet, "/web/plan/eink?key="+key, nil).Body.String()
	assert.Contains(s.T(), html, "Мой фокус")
	assert.NotContains(s.T(), html, "Чужой фокус")

	html = serve(r, http.MethodGet, "/web/plan/eink?key="+otherKey, nil).Body.String()
	assert.Contains(s.T(), html, "Чужой фокус")
	assert.NotContains(s.T(), html, "Мой фокус")
}

func (s *IntegrationTestSuite) TestScreenKey_Rejected() {
	ctx := s.Context()
	r := s.screenRouter()
	userID := uint64(gateways.UserIDFromContext(ctx))
	key := s.screenKey(ctx)
	stored, err := s.Repo().GetUserKey(ctx, int64(userID))
	require.NoError(s.T(), err)
	require.NotNil(s.T(), stored)
	secret := uint64(stored.Secret)

	withoutKey := gateways.UserIDFromContext(s.otherUserContext(ctx))
	otherAlphabet := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

	cases := map[string]string{
		"no key":                       "",
		"malformed key":                "!!!",
		"one number":                   encodeWith(s.T(), testScreenKeyAlphabet, userID),
		"three numbers":                encodeWith(s.T(), testScreenKeyAlphabet, userID, secret, 1),
		"another alphabet":             encodeWith(s.T(), otherAlphabet, userID, secret),
		"user without a stored key":    encodeWith(s.T(), testScreenKeyAlphabet, uint64(withoutKey), secret),
		"right user, wrong secret":     encodeWith(s.T(), testScreenKeyAlphabet, userID, secret+1),
		"valid key with an extra char": key + "x",
	}
	for name, k := range cases {
		s.Run(name, func() {
			for _, page := range auth.ScreenPages {
				w := serve(r, http.MethodGet, page+"?key="+k, nil)
				assert.Equal(s.T(), http.StatusUnauthorized, w.Code, page)
			}
		})
	}

	s.Run("a valid session cookie without a key", func() {
		s.setupWebSessionAuth(gateways.UserIDFromContext(ctx))
		cookie := s.loginCookie()
		req := httptest.NewRequest(http.MethodGet, "/web/plan/eink", nil)
		req.AddCookie(cookie)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		assert.Equal(s.T(), http.StatusUnauthorized, w.Code)
	})

	s.Run("the valid key itself works", func() {
		assert.Equal(s.T(), http.StatusOK, serve(r, http.MethodGet, "/web/plan/eink?key="+key, nil).Code)
	})
}

func (s *IntegrationTestSuite) TestScreenKey_NewKeyRevokesOld() {
	ctx := s.Context()
	r := s.screenRouter()
	oldKey := s.screenKey(ctx)
	newKey := s.screenKey(ctx)
	require.NotEqual(s.T(), oldKey, newKey)

	assert.Equal(s.T(), http.StatusUnauthorized, serve(r, http.MethodGet, "/web/plan/eink?key="+oldKey, nil).Code)
	assert.Equal(s.T(), http.StatusOK, serve(r, http.MethodGet, "/web/plan/eink?key="+newKey, nil).Code)

	stored, err := s.Repo().GetUserKey(ctx, gateways.UserIDFromContext(ctx))
	require.NoError(s.T(), err)
	encoded, err := auth.EncodeScreenKey(*stored)
	require.NoError(s.T(), err)
	assert.Equal(s.T(), newKey, encoded)
	s.assertOneUserKey(ctx)
}

func (s *IntegrationTestSuite) TestScreenKey_LegacyGoalsURLKeepsKey() {
	ctx := s.Context()
	r := s.screenRouter()
	key := s.screenKey(ctx)

	w := serve(r, http.MethodGet, "/web/goals/eink?key="+key, nil)
	assert.Equal(s.T(), http.StatusMovedPermanently, w.Code)
	location := w.Header().Get("Location")
	assert.Equal(s.T(), "/web/achievements/eink?key="+key, location)
	assert.Equal(s.T(), http.StatusOK, serve(r, http.MethodGet, location, nil).Code)
}

// assertOneUserKey checks the user of ctx has exactly one row in user_keys.
func (s *IntegrationTestSuite) assertOneUserKey(ctx context.Context) {
	var count int
	require.NoError(s.T(), s.conn.QueryRow(context.Background(),
		`SELECT count(*) FROM user_keys WHERE user_id = $1`, gateways.UserIDFromContext(ctx)).Scan(&count))
	assert.Equal(s.T(), 1, count)
}

// loginCookie logs alice in through the web login form and returns the session cookie.
func (s *IntegrationTestSuite) loginCookie() *http.Cookie {
	r := s.webSessionRouter()
	csrfCookie, csrf := doLoginGET(s.T(), r, "")
	form := url.Values{"username": {"alice"}, "password": {"s3cret"}, "csrf_token": {csrf}}
	req := httptest.NewRequest(http.MethodPost, "/web/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(csrfCookie)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	session := sessionCookie(w.Result())
	require.NotNil(s.T(), session)
	return session
}
