// Package app wires services, routes, middleware and job handlers. It is
// shared by cmd/api, cmd/worker and cmd/openapi (contract generation runs
// without a database: route registration never touches dependencies).
package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"

	"montra/backend/internal/admin"
	"montra/backend/internal/ai"
	"montra/backend/internal/ai/llm"
	"montra/backend/internal/analytics"
	"montra/backend/internal/auth"
	"montra/backend/internal/automation"
	"montra/backend/internal/budgets"
	"montra/backend/internal/cards"
	"montra/backend/internal/cashdrawer"
	"montra/backend/internal/categories"
	"montra/backend/internal/challenges"
	"montra/backend/internal/claims"
	"montra/backend/internal/communities"
	"montra/backend/internal/fairuse"
	"montra/backend/internal/files"
	"montra/backend/internal/finance"
	"montra/backend/internal/forecast"
	"montra/backend/internal/fx"
	"montra/backend/internal/giftregister"
	"montra/backend/internal/goals"
	"montra/backend/internal/groups"
	"montra/backend/internal/healthcheck"
	"montra/backend/internal/hisaab"
	"montra/backend/internal/imports"
	"montra/backend/internal/insights"
	"montra/backend/internal/insurance"
	"montra/backend/internal/integrations"
	"montra/backend/internal/investments"
	"montra/backend/internal/kitty"
	"montra/backend/internal/lendborrow"
	"montra/backend/internal/loans"
	"montra/backend/internal/moderation"
	"montra/backend/internal/moneymap"
	"montra/backend/internal/notifications"
	"montra/backend/internal/ownership"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/breaker"
	"montra/backend/internal/platform/config"
	"montra/backend/internal/platform/crypto"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/email"
	"montra/backend/internal/platform/filescan"
	"montra/backend/internal/platform/httpx"
	"montra/backend/internal/platform/identity"
	"montra/backend/internal/platform/jobs"
	"montra/backend/internal/platform/observability"
	"montra/backend/internal/platform/ratelimit"
	"montra/backend/internal/platform/storage"
	"montra/backend/internal/pricebook"
	"montra/backend/internal/privacy"
	"montra/backend/internal/productanalytics"
	"montra/backend/internal/quickadd"
	"montra/backend/internal/receipts"
	"montra/backend/internal/reconciliation"
	"montra/backend/internal/recurring"
	"montra/backend/internal/renewals"
	"montra/backend/internal/reports"
	"montra/backend/internal/search"
	"montra/backend/internal/shopping"
	"montra/backend/internal/social"
	"montra/backend/internal/splitwiseimport"
	"montra/backend/internal/subscriptions"
	"montra/backend/internal/support"
	"montra/backend/internal/taxsaver"
	"montra/backend/internal/thinktwice"
	"montra/backend/internal/users"
	"montra/backend/internal/weeklyreview"
	"montra/backend/internal/yearreview"
)

// Deps are process-level dependencies.
type Deps struct {
	Cfg     *config.Config
	DB      *database.DB // nil when generating the contract
	Metrics *observability.Metrics
	// AppDB is an RLS-enforcing (montra_app) pool for user-scoped reads in
	// the worker (report generation as the report owner). The API process
	// leaves it nil and uses DB, which is already the app role.
	AppDB *database.DB
	// Worker marks the worker process (DB is the RLS-bypassing worker role).
	Worker bool
}

// Services holds application services.
type Services struct {
	Keyring     *crypto.Keyring
	Auth        *auth.Service
	Users       *users.Service
	Store       storage.Store
	Files       *files.Service
	Notify      *notifications.Service
	Privacy     *privacy.Service
	Finance     *finance.Service
	Analytics   *analytics.Service
	Budgets     *budgets.Service
	Recurring   *recurring.Service
	Subs        *subscriptions.Service
	Goals       *goals.Service
	Imports     *imports.Service
	Receipts    *receipts.Service
	Recon       *reconciliation.Service
	FX          *fx.Service
	Reports     *reports.Service
	Social      *social.Service
	Groups      *groups.Service
	Communities *communities.Service
	Moderation  *moderation.Service
	Challenges  *challenges.Service
	AI          *ai.Service
	Insights    *insights.Service
	// Integrations has no provider adapters unless the owner registers one
	// with real credentials (ADR-016); the core works without them.
	Integrations *integrations.Service
	Search       *search.Service
	Support      *support.Service
	FairUse      *fairuse.Service
	Admin        *admin.Service
	// CashDrawer counts cash accounts and splits them into envelopes.
	CashDrawer *cashdrawer.Service
	// ProductAnalytics is consent-gated aggregate counters (PA-001).
	ProductAnalytics *productanalytics.Service
	// ThinkTwice is the cooling-off wishlist.
	ThinkTwice *thinktwice.Service
	// LendBorrow is one-to-one IOUs for money and things (ADR-052).
	LendBorrow *lendborrow.Service
	// GiftRegister is the Shagun & Gift Register (§3.37).
	GiftRegister *giftregister.Service
	// Ownership is Things I Own (§3.38).
	Ownership *ownership.Service
	// Kitty is Kitty — Group Pool (§3.36, ADR-055).
	Kitty *kitty.Service
	// PriceBook is My Price Book (§3.39).
	PriceBook *pricebook.Service
	// MoneyMap is Money Map & Trusted Contact (§3.40, ADR-054).
	MoneyMap *moneymap.Service
	// SplitwiseImport is Import from Splitwise (§3.46, ADR-063).
	SplitwiseImport *splitwiseimport.Service
	// Loans is Loans & EMI Planner (§3.42, ADR-059).
	Loans *loans.Service
	// Automation is Automation Rules (§3.41, ADR-058).
	Automation *automation.Service
	// Claims is Reimbursement Claims (§3.43, ADR-060).
	Claims *claims.Service
	// Investments is Investments & Net Worth (§3.45, ADR-062).
	Investments *investments.Service
	// Insurance is the Insurance Tracker (§3.50, ADR-070).
	Insurance *insurance.Service
	// Renewals is Renewals and Documents (§3.55).
	Renewals *renewals.Service
	// Hisaab is Household Help and Daily Hisaab (§3.56).
	Hisaab *hisaab.Service
	// Cards is Credit Card Manager (§3.44, ADR-061).
	Cards *cards.Service
	// TaxSaver is the Tax Saver Tracker (India) (§3.47, ADR-064).
	TaxSaver *taxsaver.Service
	// YearReview is Year in Review (§3.48, ADR-065).
	YearReview *yearreview.Service
	// Forecast is the Cash-flow Forecast & Safe to Spend (§3.49, ADR-069).
	Forecast *forecast.Service
	// QuickAdd is Quick Add: templates and pinned favourites (§3.51, ADR-071).
	QuickAdd *quickadd.Service
	// Shopping is Shopping Lists (§3.52, ADR-072).
	Shopping *shopping.Service
	// HealthCheck is the Money Health Check (§3.53, ADR-073).
	HealthCheck *healthcheck.Service
	// WeeklyReview is the Weekly Review (§3.54, ADR-074).
	WeeklyReview *weeklyreview.Service
}

// NewServices constructs all services.
func NewServices(d Deps) (*Services, error) {
	if d.Metrics != nil {
		m := d.Metrics
		database.OnPermissionDenied(func() { m.RLSDenials.Inc() })
		breaker.SetObserver(m)
	}
	keys := make([]crypto.Key, 0, len(d.Cfg.Security.DataEncryptionKeys))
	for _, k := range d.Cfg.Security.DataEncryptionKeys {
		keys = append(keys, crypto.Key{ID: k.ID, Key: k.Key})
	}
	kr, err := crypto.NewKeyring(keys)
	if err != nil {
		return nil, err
	}
	s := &Services{Keyring: kr}
	s.Auth = auth.NewService(d.DB, d.Cfg, kr, d.Metrics)
	s.Auth.Initializer = []auth.UserInitializer{categories.SeedStarter}
	s.Users = &users.Service{DB: d.DB, Auth: s.Auth}
	store, err := storage.New(d.Cfg.Storage, d.Cfg.Env)
	if err != nil {
		return nil, err
	}
	s.Store = store
	s.Files = &files.Service{DB: d.DB, Store: store, Cfg: d.Cfg, Signer: s.Auth.Signer, Metrics: d.Metrics,
		Scanner: filescan.FromConfig(d.Cfg.FileScan)}
	s.Notify = &notifications.Service{DB: d.DB, Cfg: d.Cfg, Keyring: kr, Metrics: d.Metrics, Signer: s.Auth.Signer}
	// Push channels need owner-provided credentials (ADR-014); invalid
	// configuration fails start-up instead of silently dropping pushes.
	if d.Cfg.Push.VAPIDPrivateKey != "" {
		wp, err := notifications.NewWebPush(d.Cfg.Push.VAPIDPublicKey, d.Cfg.Push.VAPIDPrivateKey, d.Cfg.Push.VAPIDSubject, nil)
		if err != nil {
			return nil, err
		}
		s.Notify.WebPush = wp
	}
	if d.Cfg.Push.FCMProjectID != "" && d.Cfg.Push.FCMCredentials != "" {
		fcm, err := notifications.NewFCM(d.Cfg.Push.FCMProjectID, d.Cfg.Push.FCMCredentials, "")
		if err != nil {
			return nil, err
		}
		s.Notify.FCM = fcm
	}
	s.Privacy = &privacy.Service{DB: d.DB, Cfg: d.Cfg, Store: store, Files: s.Files, IPSalt: s.Auth.IPSalt(), Metrics: d.Metrics}
	s.Finance = &finance.Service{DB: d.DB}
	s.Analytics = &analytics.Service{DB: d.DB}
	s.Budgets = &budgets.Service{DB: d.DB}
	s.Recurring = &recurring.Service{DB: d.DB, Finance: s.Finance}
	s.Subs = &subscriptions.Service{DB: d.DB, Finance: s.Finance}
	s.Goals = &goals.Service{DB: d.DB}
	s.Imports = &imports.Service{DB: d.DB, Finance: s.Finance, Files: s.Files, Metrics: d.Metrics}
	s.Receipts = &receipts.Service{DB: d.DB, Files: s.Files, Finance: s.Finance, Extractor: receipts.NotConfigured{}}
	s.Recon = &reconciliation.Service{DB: d.DB, Finance: s.Finance}
	s.FX = &fx.Service{DB: d.DB, Cfg: d.Cfg.FX, Breaker: fx.NewBreaker()}
	s.Reports = &reports.Service{DB: d.DB, Files: s.Files, Store: store, Cfg: d.Cfg}
	s.Social = &social.Service{DB: d.DB, Contacts: social.ContactsConfig{Enabled: d.Cfg.Social.ContactDiscoveryEnabled, Key: d.Cfg.Social.ContactHashKey}}
	s.Users.ContactHashSync = s.Social.SyncContactHashes // FRND-003: hashes follow the consent and phone number
	s.Groups = &groups.Service{DB: d.DB, Finance: s.Finance, Recurring: s.Recurring, WebAppURL: d.Cfg.HTTP.WebAppURL}
	s.Recurring.GroupPoster = s.Groups.PostDueRecurring
	s.Communities = &communities.Service{DB: d.DB, WebAppURL: d.Cfg.HTTP.WebAppURL}
	s.Moderation = &moderation.Service{DB: d.DB}
	s.Challenges = &challenges.Service{DB: d.DB}
	// AI is optional and off unless configured (ADR-012): every feature has
	// a deterministic path.
	var provider llm.Provider = llm.Disabled{}
	if d.Cfg.AI.Provider == config.AIAnthropic && d.Cfg.AI.APIKey != "" {
		provider = llm.WithBreaker(llm.NewAnthropic(llm.AnthropicConfig{APIKey: d.Cfg.AI.APIKey, Model: d.Cfg.AI.Model, Timeout: d.Cfg.AI.Timeout, Retries: 2}), nil)
	}
	s.AI = &ai.Service{DB: d.DB, Provider: provider, Analytics: s.Analytics,
		Planning: &analytics.Planning{Budgets: s.Budgets, Subs: s.Subs, Goals: s.Goals}, Finance: s.Finance, Subs: s.Subs,
		DailyCap: d.Cfg.AI.DailyRequestCap, MaxTokens: d.Cfg.AI.MaxOutputTokens, RefKey: []byte(s.Auth.IPSalt()), Metrics: d.Metrics}
	if provider.Configured() {
		s.Receipts.Extractor = ai.ReceiptExtractor{AI: s.AI}
	}
	s.Imports.PDF = ai.StatementReader{AI: s.AI}
	s.Insights = &insights.Service{DB: d.DB, Budgets: s.Budgets}
	s.Integrations = &integrations.Service{DB: d.DB, Finance: s.Finance, Keyring: kr, RedirectURL: d.Cfg.HTTP.WebAppURL}
	s.Privacy.Integrations = s.Integrations
	s.Search = &search.Service{DB: d.DB, Metrics: d.Metrics}
	s.FairUse = &fairuse.Service{DB: d.DB, Cfg: d.Cfg}
	s.Admin = &admin.Service{DB: d.DB}
	s.ProductAnalytics = &productanalytics.Service{DB: d.DB}
	s.CashDrawer = &cashdrawer.Service{DB: d.DB, Finance: s.Finance}
	wireCashDrawer(s)
	s.Support = &support.Service{DB: d.DB, Cfg: d.Cfg, Captcha: s.Auth.Captcha}
	s.ThinkTwice = &thinktwice.Service{DB: d.DB, Finance: s.Finance, Budgets: s.Budgets, Goals: s.Goals, Recurring: s.Recurring}
	s.LendBorrow = &lendborrow.Service{DB: d.DB, Finance: s.Finance, Groups: s.Groups}
	wireLendBorrow(s)
	s.GiftRegister = &giftregister.Service{DB: d.DB, Finance: s.Finance}
	wireGiftRegister(s)
	s.Ownership = &ownership.Service{DB: d.DB, Finance: s.Finance, Files: s.Files, Store: store, Cfg: d.Cfg}
	wireOwnership(s)
	s.Kitty = &kitty.Service{DB: d.DB, Finance: s.Finance, Groups: s.Groups}
	wireKitty(s)
	s.PriceBook = &pricebook.Service{DB: d.DB, Finance: s.Finance}
	wirePriceBook(s)
	wireSplitwiseImport(s)
	if err := wireMoneyMap(s, d); err != nil {
		return nil, err
	}
	s.Loans = &loans.Service{DB: d.DB}
	wireLoans(s)
	s.Automation = &automation.Service{DB: d.DB, Finance: s.Finance}
	wireAutomation(s)
	// User-scoped report reads must go through the RLS-enforcing app role:
	// the API's own pool, or the worker's separate app-role pool. Without one
	// the worker refuses to generate reports (fail closed).
	if readDB := d.AppDB; readDB != nil || !d.Worker {
		if readDB == nil {
			readDB = d.DB
		}
		s.Reports.Readers = &reports.Readers{Analytics: &analytics.Service{DB: readDB}, Budgets: &budgets.Service{DB: readDB},
			Subs: &subscriptions.Service{DB: readDB, Finance: &finance.Service{DB: readDB}}, Goals: &goals.Service{DB: readDB}}
	}
	s.Claims = &claims.Service{DB: d.DB, Finance: s.Finance, Files: s.Files, Store: store, Cfg: d.Cfg}
	wireClaims(s)
	wireInvestments(s, d)
	wireInsurance(s, d)
	wireRenewals(s, d)
	// Household Help and Daily Hisaab: payments and advances can record or link a transaction; nothing reads it back.
	s.Hisaab = &hisaab.Service{DB: d.DB, Finance: s.Finance}
	wireTaxSaver(s, d)
	s.Cards = &cards.Service{DB: d.DB, Finance: s.Finance}
	wireCards(s)
	wireYearReview(s, d)
	wireForecast(s, d)
	wireInsuranceForecast(s)
	wireQuickAdd(s, d)
	wireShopping(s, d)
	// After every feature a measure reads (accounts, analytics, budgets, bills, loans, cards, insurance).
	wireHealthCheck(s, d)
	// After every feature a task reads (transactions, receipts, insights, bills, budgets, subscriptions, goals,
	// Lend & Borrow, claims, forecast and analytics).
	wireWeeklyReview(s, d)
	return s, nil
}

// RegisterRoutes mounts every API operation.
func RegisterRoutes(api huma.API, s *Services) {
	s.Auth.Routes(api)
	s.Users.Routes(api)
	s.Files.Routes(api)
	s.Notify.Routes(api)
	s.Privacy.Routes(api)
	s.Finance.Routes(api)
	s.Analytics.Routes(api, s.Finance)
	s.Analytics.CompareRoutes(api)
	s.Budgets.Routes(api, s.Finance)
	s.Recurring.Routes(api)
	s.Subs.Routes(api)
	s.Goals.Routes(api)
	s.Imports.Routes(api)
	s.Receipts.Routes(api)
	s.Recon.Routes(api)
	s.FX.Routes(api)
	s.Reports.Routes(api)
	s.Social.Routes(api)
	s.Groups.Routes(api)
	s.Communities.Routes(api)
	s.Moderation.Routes(api)
	s.Challenges.Routes(api)
	s.AI.Routes(api)
	s.Insights.Routes(api)
	s.Integrations.Routes(api)
	s.Search.Routes(api)
	s.FairUse.Routes(api)
	s.Admin.Routes(api)
	s.ProductAnalytics.Routes(api)
	s.CashDrawer.Routes(api)
	s.Support.Routes(api)
	s.ThinkTwice.Routes(api)
	s.LendBorrow.Routes(api)
	s.GiftRegister.Routes(api)
	s.Ownership.Routes(api)
	s.Kitty.Routes(api)
	s.PriceBook.Routes(api)
	s.MoneyMap.Routes(api)
	s.SplitwiseImport.Routes(api)
	s.Loans.Routes(api)
	s.Automation.Routes(api)
	s.Claims.Routes(api)
	s.Investments.Routes(api)
	s.Insurance.Routes(api)
	s.Renewals.Routes(api)
	s.Hisaab.Routes(api)
	s.Cards.Routes(api)
	s.TaxSaver.Routes(api)
	s.YearReview.Routes(api)
	s.Forecast.Routes(api)
	s.QuickAdd.Routes(api)
	s.Shopping.Routes(api)
	s.HealthCheck.Routes(api)
	s.WeeklyReview.Routes(api)
	s.Analytics.PlanningRoutes(api, &analytics.Planning{Budgets: s.Budgets, Subs: s.Subs, Goals: s.Goals})
	s.Analytics.PlanningCardRoutes(api, &analytics.PlanningCards{Budgets: s.Budgets, Goals: s.Goals, Recurring: s.Recurring, Groups: s.Groups})
}

// NewRouter builds the HTTP handler: global middleware, health, metrics and
// the versioned API.
func NewRouter(d Deps, s *Services) (http.Handler, huma.API) {
	cfg := d.Cfg
	r := chi.NewRouter()
	r.Use(httpx.RequestID)
	r.Use(httpx.ClientContext(cfg.HTTP.TrustProxyHeaders))
	r.Use(httpx.Recoverer)
	r.Use(httpx.AccessLog(d.Metrics))
	r.Use(httpx.SecurityHeaders(cfg.IsProduction()))
	r.Use(httpx.CORS(cfg.HTTP.CORSAllowedOrigins))
	r.Use(httpx.BodyLimit(cfg.Storage.MaxUploadBytes + (1 << 20)))
	r.Use(httpx.Timeout(cfg.HTTP.RequestTimeout, "/api/v1/files/"))

	r.Get("/health/live", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
	})
	r.Get("/health/ready", readiness(d))
	if d.Metrics != nil {
		r.Handle("/metrics", d.Metrics.Handler(cfg.HTTP.MetricsToken))
	}
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, r, apperr.NotFound("route"))
	})
	// chi's default 405 has an empty body; answer in the error envelope and
	// keep the Allow header (RFC 9110) by asking the router what does match.
	r.MethodNotAllowed(func(w http.ResponseWriter, req *http.Request) {
		for _, m := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
			if r.Match(chi.NewRouteContext(), m, req.URL.Path) {
				w.Header().Add("Allow", m)
			}
		}
		httpx.WriteError(w, req, apperr.New(apperr.CodeBadRequest, http.StatusMethodNotAllowed, "This method is not supported for this route."))
	})

	var api huma.API
	httpx.SetCursorKey(cfg.Security.URLSigningKey)
	r.Route("/api/v1", func(sub chi.Router) {
		sub.Use(httpx.NoStore)
		sub.Use(httpx.SingleQueryValues)
		sub.Use(s.Auth.Authenticate)
		api = httpx.NewAPI(sub, cfg.HTTP.EnableDocs)
		var overrides []ratelimit.Policy
		if n := cfg.Auth.DevAuthRatePerMinute; n > 0 && cfg.IsDevelopmentLike() {
			overrides = append(overrides, ratelimit.Policy{Name: ratelimit.Auth.Name, Every: time.Minute / time.Duration(n), Burst: n})
		}
		limiter := ratelimit.New(overrides...)
		api.UseMiddleware(ratelimit.Middleware(api, limiter, rateSubject, func(ctx huma.Context, retry time.Duration) {
			ctx.SetHeader("Retry-After", httpx.RetryAfter(retry))
			e := apperr.RateLimited()
			_ = huma.WriteErr(api, ctx, e.Status, e.Message, e)
		}))
		api.UseMiddleware(s.Auth.RequireAuth(api))
		RegisterRoutes(api, s)
		// Development/test-only hooks for end-to-end tests (configuration
		// refuses TEST_HOOKS_ENABLED outside development and test).
		if cfg.TestHooksEnabled && cfg.IsDevelopmentLike() {
			s.ThinkTwice.TestHookRoutes(api)
		}
		httpx.DocumentConventions(api)
	})
	return r, api
}

func rateSubject(ctx huma.Context) string {
	if p, ok := identity.From(ctx.Context()); ok {
		return "u:" + p.UserID.String()
	}
	return "ip:" + httpx.Client(ctx.Context()).IP
}

// RegisterJobs registers worker job handlers.
func RegisterJobs(reg *jobs.Registry, s *Services, sender email.Sender) {
	s.Auth.RegisterJobs(reg, sender)
	s.Files.RegisterJobs(reg)
	s.Notify.RegisterJobs(reg, sender)
	s.Privacy.Sender = sender
	s.Privacy.RegisterJobs(reg)
	s.Budgets.RegisterJobs(reg)
	s.Recurring.RegisterJobs(reg)
	s.Subs.RegisterJobs(reg)
	s.Goals.RegisterJobs(reg)
	s.Imports.RegisterJobs(reg)
	s.Receipts.RegisterJobs(reg)
	s.FX.RegisterJobs(reg)
	s.Reports.RegisterJobs(reg)
	s.Social.RegisterJobs(reg)
	s.Groups.RegisterJobs(reg)
	s.Communities.RegisterJobs(reg)
	s.Moderation.RegisterJobs(reg)
	s.Challenges.RegisterJobs(reg)
	s.Insights.RegisterJobs(reg)
	s.Integrations.RegisterJobs(reg)
	s.Support.RegisterJobs(reg, sender)
	s.Analytics.RegisterJobs(reg)
	s.Search.RegisterJobs(reg)
	s.Recon.RegisterJobs(reg)
	s.CashDrawer.RegisterJobs(reg)
	s.ThinkTwice.RegisterJobs(reg)
	s.LendBorrow.RegisterJobs(reg)
	s.GiftRegister.RegisterJobs(reg)
	s.Ownership.RegisterJobs(reg)
	s.Kitty.RegisterJobs(reg)
	s.MoneyMap.RegisterJobs(reg)
	s.Loans.RegisterJobs(reg)
	s.Automation.RegisterJobs(reg)
	s.Claims.RegisterJobs(reg)
	s.Investments.RegisterJobs(reg)
	s.Insurance.RegisterJobs(reg)
	s.Renewals.RegisterJobs(reg)
	s.Cards.RegisterJobs(reg)
	s.TaxSaver.RegisterJobs(reg)
	s.YearReview.RegisterJobs(reg)
	s.Forecast.RegisterJobs(reg)
	s.Shopping.RegisterJobs(reg)
	s.HealthCheck.RegisterJobs(reg)
	s.WeeklyReview.RegisterJobs(reg)
}

// Periodic lists scheduler jobs (ADR-008).
func Periodic() []jobs.Periodic {
	return []jobs.Periodic{
		{Name: "retention.cleanup", Every: time.Hour, JobType: JobRetentionCleanup, Priority: 200},
		{Name: "files.cleanup", Every: time.Hour, JobType: files.JobCleanup, Priority: 200},
		{Name: "privacy.deletion_due", Every: 15 * time.Minute, JobType: privacy.JobDeletionDue, Priority: 60},
		{Name: "recurring.generate", Every: 15 * time.Minute, JobType: recurring.JobGenerate, Priority: 50},
		{Name: "subscriptions.renewals", Every: time.Hour, JobType: subscriptions.JobRenewals, Priority: 120},
		{Name: "subscriptions.detect_all", Every: 24 * time.Hour, JobType: subscriptions.JobDetectAll, Priority: 190},
		{Name: "goals.reminders", Every: 6 * time.Hour, JobType: goals.JobReminders, Priority: 150},
		{Name: "fx.refresh", Every: 6 * time.Hour, JobType: fx.JobRefresh, Priority: 170},
		{Name: "reports.schedules", Every: time.Hour, JobType: reports.JobSchedules, Priority: 160},
		{Name: "insights.generate_all", Every: 24 * time.Hour, JobType: insights.JobGenerateAll, Priority: 195},
		{Name: "notifications.digest_scan", Every: time.Hour, JobType: notifications.JobDigestScan, Priority: 165},
		{Name: "integrations.schedule", Every: 30 * time.Minute, JobType: integrations.JobSchedule, Priority: 140},
		{Name: "support.notify_staff", Every: time.Hour, JobType: support.JobNotifyStaff, Priority: 150},
		{Name: "groups.trip_reminders", Every: time.Hour, JobType: groups.JobTripReminders, Priority: 160},
		{Name: "analytics.rollup", Every: time.Hour, JobType: analytics.JobRollup, Priority: 180},
		{Name: "search.index", Every: time.Hour, JobType: search.JobIndex, Priority: 185},
		{Name: "reconciliation.candidates", Every: time.Hour, JobType: reconciliation.JobCandidates, Priority: 185},
		{Name: "cash_drawer.reminders", Every: time.Hour, JobType: cashdrawer.JobReminders, Priority: 160},
		{Name: "cash_drawer.envelope_resets", Every: time.Hour, JobType: cashdrawer.JobEnvelopeResets, Priority: 170},
		{Name: "think_twice.scan", Every: 15 * time.Minute, JobType: thinktwice.JobScan, Priority: 120},
		{Name: "lend_borrow.promise_reminders", Every: time.Hour, JobType: lendborrow.JobPromiseReminders, Priority: 150},
		{Name: "gift_register.reminders", Every: time.Hour, JobType: giftregister.JobReminders, Priority: 150},
		{Name: "ownership.reminders", Every: time.Hour, JobType: ownership.JobReminders, Priority: 150},
		{Name: "kitty.sweep", Every: time.Hour, JobType: kitty.JobSweep, Priority: 150},
		{Name: "money_map.scan", Every: time.Hour, JobType: moneymap.JobScan, Priority: 90},
		{Name: "money_map.review", Every: 24 * time.Hour, JobType: moneymap.JobReview, Priority: 170},
		{Name: "money_map.purge", Every: 24 * time.Hour, JobType: moneymap.JobPurge, Priority: 190},
		{Name: "loans.reminders", Every: time.Hour, JobType: loans.JobReminders, Priority: 150},
		{Name: "claims.reminders", Every: time.Hour, JobType: claims.JobReminders, Priority: 150},
		{Name: "investments.reminders", Every: time.Hour, JobType: investments.JobReminders, Priority: 150},
		{Name: "insurance.reminders", Every: time.Hour, JobType: insurance.JobReminders, Priority: 150},
		{Name: "renewals.reminders", Every: time.Hour, JobType: renewals.JobReminders, Priority: 150},
		{Name: "cards.reminders", Every: time.Hour, JobType: cards.JobReminders, Priority: 150},
		{Name: "tax_saver.reminders", Every: time.Hour, JobType: taxsaver.JobReminders, Priority: 160},
		{Name: "year_review.notify", Every: time.Hour, JobType: yearreview.JobNotify, Priority: 165},
		{Name: "investments.net_worth_snapshots", Every: time.Hour, JobType: investments.JobSnapshots, Priority: 175},
		{Name: "forecast.alerts", Every: time.Hour, JobType: forecast.JobAlerts, Priority: 170},
		{Name: "health_check.snapshots", Every: time.Hour, JobType: healthcheck.JobSnapshots, Priority: 175},
		{Name: "weekly_review.reminders", Every: 15 * time.Minute, JobType: weeklyreview.JobReminders, Priority: 160},
	}
}

// Job types owned by the app package.
const (
	JobRetentionCleanup = "platform.retention_cleanup"
)

func readiness(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		checks := map[string]any{}
		status := http.StatusOK
		if d.DB == nil {
			checks["database"] = "not_configured"
			status = http.StatusServiceUnavailable
		} else {
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()
			if err := d.DB.Ping(ctx); err != nil {
				checks["database"] = "unavailable"
				status = http.StatusServiceUnavailable
			} else {
				checks["database"] = "ok"
			}
		}
		checks["storage"] = storageStatus(d.Cfg)
		checks["email"] = d.Cfg.Email.Provider
		checks["ai"] = d.Cfg.AI.Provider
		checks["file_scan"] = filescan.Status(d.Cfg.FileScan)
		checks["environment"] = d.Cfg.Env
		label := "ok"
		if status != http.StatusOK {
			label = "unavailable"
		}
		writeJSON(w, status, map[string]any{"status": label, "version": d.Cfg.Version, "checks": checks})
	}
}

func storageStatus(cfg *config.Config) string {
	switch cfg.Storage.Provider {
	case config.StorageLocalDisk:
		return "local_disk (development only — not Appwrite)"
	case config.StorageAppwrite:
		return "appwrite (configured; live connectivity verified only in hosted environments)"
	default:
		return "disabled"
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		_, _ = fmt.Fprint(w, `{"status":"error"}`)
	}
}
