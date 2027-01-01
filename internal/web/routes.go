package web

import (
	"context"
	"net/http"
	"time"

	"github.com/rs/zerolog"

	"github.com/kalverra/parlay-club/internal/bankroll"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/eval"
	"github.com/kalverra/parlay-club/internal/live"
	"github.com/kalverra/parlay-club/internal/push"
	"github.com/kalverra/parlay-club/internal/record"
	"github.com/kalverra/parlay-club/internal/replay"
	"github.com/kalverra/parlay-club/internal/research"
	"github.com/kalverra/parlay-club/internal/slips"
)

// UserFrom returns the signed-in user for a request. The server passes
// auth.UserFrom; tests pass a stub.
type UserFrom func(context.Context) (db.User, bool)

// GroupsFrom returns the groups to offer in the top bar's switcher, with the
// active one marked. The server passes groups.Options, which reads what the
// group scope put on the context; tests may pass nil.
type GroupsFrom func(context.Context) []GroupOption

// GroupFrom returns the active group for a request. The server passes
// groups.From; tests pass a stub.
type GroupFrom func(context.Context) (db.Group, bool)

// SetGroup makes a group the browser's active one. The server passes
// cookies.SetGroup; tests record the choice.
type SetGroup func(http.ResponseWriter, int64)

// Refresher describes on-demand sync for game props and pick-time odds.
type Refresher interface {
	SyncGameProps(ctx context.Context, gameID string) error
	KickGameProps(ctx context.Context, gameID string)
	KickPickLines(ctx context.Context, weekID int64)
	KickPickGame(ctx context.Context, weekID int64, gameID string)
	KickSlipExportEnrich(ctx context.Context, slipID int64)
	ForcePickRefresh(ctx context.Context, weekID int64, gameID string) error
	ForceLiveRefresh(ctx context.Context, slipID, weekID int64) error
}

// ReminderScheduler reconciles kickoff reminder tasks. A nil scheduler skips
// scheduling.
type ReminderScheduler interface {
	SyncNow(ctx context.Context) error
}

// Dependencies are the services the app's routes need. A nil store or slip
// service leaves the slip screen in its placeholder state, which keeps the
// shell's own tests small.
type Dependencies struct {
	Logger      zerolog.Logger
	Renderer    *Renderer
	UserFrom    UserFrom
	GroupsFrom  GroupsFrom
	GroupFrom   GroupFrom
	SetGroup    SetGroup
	Store       *db.Store
	Board       *board.Loader
	Slips       *slips.Service
	Stream      *live.Stream
	Refresh     Refresher
	Reminders   ReminderScheduler
	ReplayCache *replay.Cache
	Record      *record.Service
	Research    *research.Service
	Bankroll    *bankroll.Service
	EvalCache   *eval.ReportCache
	// Push stores browser subscriptions and sends notifications. A nil or
	// disabled service leaves the profile card hidden and the push routes 404.
	Push *push.Service
	// Now supplies the app's clock. A nil Now uses time.Now; the sandbox passes
	// its scenario clock so pickers, exports, and freshness agree with refresh.
	Now func() time.Time
	// SandboxChrome supplies the header sandbox trigger state when
	// SUNDAY_SANDBOX=1. A nil function leaves Page.Sandbox nil.
	SandboxChrome func(context.Context) *SandboxChrome
}

// now returns the app clock, defaulting to real time.
func (d Dependencies) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

// New returns the shell's routes with no slip data. It is the small constructor
// the shell tests use; the server calls NewWithDeps.
func New(
	logger zerolog.Logger,
	renderer *Renderer,
	userFrom UserFrom,
	groupsFrom GroupsFrom,
) http.Handler {
	return NewWithDeps(Dependencies{
		Logger:     logger,
		Renderer:   renderer,
		UserFrom:   userFrom,
		GroupsFrom: groupsFrom,
	})
}

// NewWithDeps returns the app's routes: the tab pages, the slip screen, and
// /static. Handlers stay thin; rules live in internal/slips.
func NewWithDeps(deps Dependencies) http.Handler {
	if deps.Board == nil && deps.Store != nil {
		deps.Board = board.NewLoader(deps.Store)
	}
	if deps.ReplayCache == nil {
		deps.ReplayCache = replay.NewCache()
	}
	if deps.Record == nil && deps.Store != nil {
		deps.Record = record.New(deps.Store, deps.ReplayCache, deps.Logger)
	}
	if deps.Research == nil && deps.Store != nil {
		deps.Research = research.New(deps.Store, deps.Now, deps.Logger).WithBoard(deps.Board)
	}
	if deps.Bankroll == nil && deps.Store != nil {
		deps.Bankroll = bankroll.New(deps.Store)
	}
	if deps.EvalCache == nil {
		deps.EvalCache = eval.NewReportCache(nil)
	}

	mux := http.NewServeMux()
	mux.Handle("GET /static/{path...}", StaticHandler())

	base := baseHandlers{deps: deps}
	homeRoutes := &homeHandlers{baseHandlers: base}
	homeRoutes.Routes(mux)
	docsRoutes := &docsHandlers{baseHandlers: base}
	docsRoutes.Routes(mux)
	recordRoutes := &recordHandlers{baseHandlers: base}
	recordRoutes.Routes(mux)
	profileRoutes := &profileHandlers{baseHandlers: base}
	profileRoutes.Routes(mux)
	scheduleRoutes := &scheduleHandlers{baseHandlers: base}
	scheduleRoutes.Routes(mux)
	pickRoutes := &pickHandlers{baseHandlers: base}
	pickRoutes.Routes(mux)
	slipRoutes := &slipHandlers{baseHandlers: base}
	slipRoutes.Routes(mux)
	bankrollRoutes := &bankrollHandlers{deps: deps}
	bankrollRoutes.Routes(mux)
	liveRoutes := &liveHandlers{deps: deps}
	liveRoutes.Routes(mux)
	gameRoutes := &gameHandlers{deps: deps}
	gameRoutes.Routes(mux)
	pickEmRoutes := &pickEmHandlers{deps: deps}
	pickEmRoutes.Routes(mux)
	researchRoutes := &researchHandlers{deps: deps}
	researchRoutes.Routes(mux)
	playerRoutes := &playerHandlers{deps: deps}
	playerRoutes.Routes(mux)
	searchRoutes := &searchHandlers{deps: deps}
	searchRoutes.Routes(mux)
	pushRoutes := &pushHandlers{deps: deps}
	pushRoutes.Routes(mux)
	timingRoutes := &clientTimingHandlers{deps: deps}
	timingRoutes.Routes(mux)
	engagementRoutes := &engagementHandlers{deps: deps}
	engagementRoutes.Routes(mux)

	return RecordMuxRoute(mux)
}

// NewUser maps a stored user to the identity the top bar draws.
func NewUser(user db.User) User {
	return User{
		Name:        user.Name,
		Initials:    Initials(user.Name),
		AvatarClass: user.AvatarColor.Class(),
		PictureURL:  user.PictureURL,
	}
}
