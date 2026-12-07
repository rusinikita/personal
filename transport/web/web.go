// Package web wires every browser-facing route (the cookie-session login
// flow, the /web/* dashboards, and DB-backed /money/import) onto a gin
// router, the same way transport/mcp wires MCP tools onto an mcp.Server.
// main.go calls Register with the production database; cmd/webui-preview
// calls it with a local Postgres testcontainer seeded with fixtures.
package web

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"personal/action/achievements"
	"personal/action/auth"
	"personal/action/docs"
	"personal/action/files"
	"personal/action/ideas"
	"personal/action/learning"
	"personal/action/money"
	"personal/action/planning"
	"personal/action/profile"
	"personal/action/progress"
	"personal/action/webui"
	"personal/action/workout"
	"personal/gateways"
)

// Register mounts the web routes onto router. authDisabled mirrors the
// AUTH_DISABLED env var main.go already reads for /app/mcp: when true,
// webAuth is a no-op, otherwise it's the cookie-session middleware from
// action/auth. Callers are responsible for calling auth.InitializeAuth()
// themselves beforehand when authDisabled is false.
func Register(router gin.IRouter, db gateways.DB, fileStorage gateways.FileStorage, authDisabled bool) {
	webAuth := func(c *gin.Context) { c.Next() }
	screenAuth := func(c *gin.Context) { c.Next() }
	if !authDisabled {
		webAuth = auth.WebMiddleware()
		screenAuth = auth.ScreenMiddleware()
	}

	redirectToPlan := func(c *gin.Context) {
		c.Redirect(http.StatusFound, "/web/plan")
	}
	router.GET("/", redirectToPlan)
	router.GET("/web", redirectToPlan)
	router.GET("/web/", redirectToPlan)

	// Installable web app: public, no user data (webui-spec.md).
	router.GET("/manifest.webmanifest", webui.ManifestHandler)
	router.GET("/sw.js", webui.ServiceWorkerHandler)
	router.GET("/web/offline", webui.OfflinePageHandler)
	router.GET("/web/static/*filepath", webui.StaticHandler)

	router.GET("/web/login", auth.WebLoginPageHandler)
	router.POST("/web/login", dbMiddleware(db), auth.WebLoginHandler)
	router.GET("/web/logout", auth.WebLogoutHandler)

	// Screen pages for displays: opened by a personal ?key= link, no login.
	router.GET("/web/progress", dbMiddleware(db), screenAuth, progress.DashboardWebHandler)
	router.GET("/web/design-system", webAuth, webui.DesignSystemHandler)
	// The demo action bar's POST buttons land here and change nothing.
	router.POST("/web/design-system", webAuth, func(c *gin.Context) {
		c.Redirect(http.StatusSeeOther, "/web/design-system")
	})

	// Progress browse view — new, free-scrolling, full-color pages built on
	// the webui design system. Separate from /web/progress above, which
	// stays a purpose-built black-and-white screenshot dashboard.
	router.GET("/web/progress/browse", webAuth, dbMiddleware(db), progress.BrowseWebHandler)
	router.GET("/web/progress/browse/finished", webAuth, dbMiddleware(db), progress.BrowseFinishedWebHandler)
	router.GET("/web/progress/browse/future", webAuth, dbMiddleware(db), progress.BrowseFutureWebHandler)
	router.GET("/web/progress/browse/paused", webAuth, dbMiddleware(db), progress.BrowsePausedWebHandler)
	router.GET("/web/progress/browse/:id", webAuth, dbMiddleware(db), progress.BrowseDetailWebHandler)
	router.GET("/web/progress/browse/:id/points/new", webAuth, dbMiddleware(db), progress.BrowseNewPointWebHandler)
	router.POST("/web/progress/browse/:id/points", webAuth, dbMiddleware(db), progress.BrowseCreatePointWebHandler)

	// Workouts dashboard — read-only personal records list + per-exercise
	// drill-down, plus the sessions pages for logging sets, built on the
	// webui design system.
	router.GET("/web/workouts", webAuth, dbMiddleware(db), workout.PersonalRecordsWebHandler)
	router.GET("/web/workouts/sessions", webAuth, dbMiddleware(db), workout.SessionsWebHandler)
	router.GET("/web/workouts/sessions/new", webAuth, dbMiddleware(db), workout.NewSessionWebHandler)
	router.POST("/web/workouts/sessions/new/sets", webAuth, dbMiddleware(db), workout.CreateSessionSetWebHandler)
	router.GET("/web/workouts/sessions/:id", webAuth, dbMiddleware(db), workout.SessionWebHandler)
	router.POST("/web/workouts/sessions/:id/sets", webAuth, dbMiddleware(db), workout.AddSessionSetWebHandler)
	router.GET("/web/workouts/:id", webAuth, dbMiddleware(db), workout.ExerciseDetailWebHandler)

	// Money dashboard — read-only overview, transaction list, calendar, and
	// spending export, built on the webui design system. Adding/editing
	// transactions stays out of scope; see the CSV import routes below.
	router.GET("/web/money", webAuth, dbMiddleware(db), money.MoneyDashboardWebHandler)
	router.GET("/web/money/transactions", webAuth, dbMiddleware(db), money.TransactionsWebHandler)
	router.GET("/web/money/calendar", webAuth, dbMiddleware(db), money.CalendarWebHandler)
	router.GET("/web/money/export", webAuth, dbMiddleware(db), money.ExportWebHandler)
	router.GET("/web/money/export/download", webAuth, dbMiddleware(db), money.ExportDownloadWebHandler)

	// Achievements dashboard — every achievement type, read-mostly plus one Refresh write
	// route, built on the webui design system. Creating/editing achievements and
	// logging manual progress stay MCP-only.
	router.GET("/web/achievements", webAuth, dbMiddleware(db), achievements.DashboardWebHandler)
	router.POST("/web/achievements/refresh", webAuth, dbMiddleware(db), achievements.RefreshWebHandler)

	// Achievements e-ink dashboard — purpose-built fixed-viewport, black-and-white
	// screenshot page for a physical always-on display, opened by a screen
	// key like /web/progress above (see achievements.EinkDashboardWebHandler).
	router.GET("/web/achievements/eink", dbMiddleware(db), screenAuth, achievements.EinkDashboardWebHandler)
	// Pre-rename e-ink URL, kept because the physical display still points at
	// it; the redirect keeps the query string, so the screen key goes along.
	router.GET("/web/goals/eink", achievements.LegacyEinkRedirectWebHandler)

	// Plan — the plan of the period: the tablet page with done / skip on the
	// current block, and the e-ink screenshot page, opened by a screen key
	// like /web/achievements/eink. Creating and editing plans stays MCP-only.
	router.GET("/web/plan", webAuth, dbMiddleware(db), planning.PlanWebHandler)
	router.POST("/web/plan/blocks/:id/done", webAuth, dbMiddleware(db), planning.PlanBlockDoneWebHandler)
	router.GET("/web/plan/blocks/:id/done", webAuth, dbMiddleware(db), planning.PlanBlockDoneLinkWebHandler)
	router.GET("/web/plan/blocks/:id", webAuth, dbMiddleware(db), planning.PlanBlockPageWebHandler)
	router.POST("/web/plan/blocks/:id/raise", webAuth, dbMiddleware(db), planning.PlanBlockRaiseWebHandler)
	router.GET("/web/plan/types", webAuth, dbMiddleware(db), planning.PlanTypesWebHandler)
	router.POST("/web/plan/types", webAuth, dbMiddleware(db), planning.CreatePlanTypeWebHandler)
	router.POST("/web/plan/types/:id", webAuth, dbMiddleware(db), planning.SavePlanTypeWebHandler)
	router.POST("/web/plan/types/:id/delete", webAuth, dbMiddleware(db), planning.DeletePlanTypeWebHandler)
	router.GET("/web/plan/eink", dbMiddleware(db), screenAuth, planning.EinkWebHandler)
	// The plan as an .ics feed, subscribed by URL in calendar apps with the screen key.
	router.GET("/web/plan/feed.ics", dbMiddleware(db), screenAuth, planning.FeedWebHandler)

	// Ideas — quick capture form plus the inbox cards, the spike ideas, a
	// search over every status, and an edit page with body edit and drop;
	// other reviews and resolutions stay MCP-only.
	router.GET("/web/ideas", webAuth, dbMiddleware(db), ideas.IdeasWebHandler)
	router.POST("/web/ideas", webAuth, dbMiddleware(db), ideas.CreateIdeaWebHandler)
	router.GET("/web/ideas/spike", webAuth, dbMiddleware(db), ideas.SpikeIdeasWebHandler)
	router.GET("/web/ideas/search", webAuth, dbMiddleware(db), ideas.SearchIdeasWebHandler)
	router.GET("/web/ideas/:id", webAuth, dbMiddleware(db), ideas.EditIdeaWebHandler)
	router.POST("/web/ideas/:id", webAuth, dbMiddleware(db), ideas.SaveIdeaWebHandler)
	router.POST("/web/ideas/:id/drop", webAuth, dbMiddleware(db), ideas.DropIdeaWebHandler)

	// Docs — user-owned markdown documents stored in the database,
	// read and edited one chunk at a time on a single document page.
	router.GET("/web/docs", webAuth, dbMiddleware(db), docs.DocsWebHandler)
	router.GET("/web/docs/new", webAuth, dbMiddleware(db), docs.NewDocWebHandler)
	router.POST("/web/docs", webAuth, dbMiddleware(db), docs.CreateDocWebHandler)
	router.GET("/web/docs/:id", webAuth, dbMiddleware(db), docs.DocWebHandler)
	router.POST("/web/docs/:id", webAuth, dbMiddleware(db), docs.EditDocWebHandler)
	router.POST("/web/docs/:id/chunks", webAuth, dbMiddleware(db), docs.CreateDocChunkWebHandler)
	router.POST("/web/docs/:id/chunks/:chunk_id", webAuth, dbMiddleware(db), docs.SaveDocChunkWebHandler)
	router.POST("/web/docs/:id/chunks/:chunk_id/move", webAuth, dbMiddleware(db), docs.MoveDocChunkWebHandler)
	router.POST("/web/docs/:id/chunks/:chunk_id/revert", webAuth, dbMiddleware(db), docs.RevertDocChunkWebHandler)
	router.POST("/web/docs/:id/chunks/:chunk_id/delete", webAuth, dbMiddleware(db), docs.DeleteDocChunkWebHandler)

	// Learning — plans, exercise history, word reviews by mode and vocabulary; plans,
	// skills, exercises and planning stay MCP-only.
	router.GET("/web/learning", webAuth, dbMiddleware(db), learning.PlansWebHandler)
	router.GET("/web/learning/:id", webAuth, dbMiddleware(db), learning.PlanWebHandler)
	router.GET("/web/learning/:id/exercises", webAuth, dbMiddleware(db), learning.ExercisesWebHandler)
	router.GET("/web/learning/:id/review/:mode", webAuth, dbMiddleware(db), learning.ReviewWebHandler)
	router.POST("/web/learning/:id/review/:mode", webAuth, dbMiddleware(db), learning.RecordReviewWebHandler)
	router.GET("/web/learning/:id/vocabulary", webAuth, dbMiddleware(db), learning.VocabularyWebHandler)
	router.POST("/web/learning/:id/vocabulary", webAuth, dbMiddleware(db), learning.AddVocabularyWebHandler)
	router.GET("/web/learning/:id/vocabulary/:word_id", webAuth, dbMiddleware(db), learning.WordWebHandler)
	router.POST("/web/learning/:id/vocabulary/:word_id", webAuth, dbMiddleware(db), learning.EditWordWebHandler)
	router.POST("/web/learning/:id/vocabulary/:word_id/delete", webAuth, dbMiddleware(db), learning.DeleteWordWebHandler)

	// Profile — the user's settings, linked from the shell's user menu.
	router.GET("/web/profile", webAuth, dbMiddleware(db), profile.ProfileWebHandler)
	router.POST("/web/profile", webAuth, dbMiddleware(db), profile.SaveProfileWebHandler)
	router.POST("/web/profile/screen-key", webAuth, dbMiddleware(db), profile.NewScreenKeyWebHandler)

	// Money CSV import — protected by the shared web session cookie.
	moneyImport := router.Group("/money", webAuth, dbMiddleware(db))
	moneyImport.GET("/import", money.ImportGETHandler)
	moneyImport.POST("/import", money.ImportPOSTHandler)

	// Stored files for <img> and <audio> tags, scoped to the session user.
	router.GET("/web/files/*key", webAuth, fileStorageMiddleware(fileStorage), files.FileWebHandler)
}

func dbMiddleware(db gateways.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := gateways.WithDB(c.Request.Context(), db)
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}

func fileStorageMiddleware(fs gateways.FileStorage) gin.HandlerFunc {
	return func(c *gin.Context) {
		if fs != nil {
			c.Request = c.Request.WithContext(gateways.WithFileStorage(c.Request.Context(), fs))
		}
		c.Next()
	}
}
