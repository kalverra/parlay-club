// Package config parses the server's configuration from the environment.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/rs/zerolog"
)

// Env returns the value of an environment variable, or "" when it is unset.
// os.Getenv satisfies it; tests pass a map lookup.
type Env func(key string) string

// Accepted APP_ENV values.
const (
	EnvDev  = "dev"
	EnvProd = "prod"
)

const (
	defaultPort       = 8080
	defaultDBPath     = "./data/parlay.db"
	defaultGitHubRepo = "kalverra/parlay-club"
	devSessionKey     = "dev-session-key-not-for-production"
	minSessionKeySize = 32

	// SandboxDBPath is the fixed database the local Sunday sandbox uses. It
	// never reads DB_PATH, so a sandbox run cannot touch the normal dev file.
	SandboxDBPath = "./data/sunday-sandbox.db"

	// HolidayPreviewThanksgiving forces the Thanksgiving theme in dev and sandbox.
	HolidayPreviewThanksgiving = "thanksgiving"
	// HolidayPreviewChristmas forces the Christmas theme in dev and sandbox.
	HolidayPreviewChristmas = "christmas"
)

// Config holds every value the app reads from the environment. LITESTREAM_BUCKET
// is absent on purpose: Litestream reads it, not the app.
type Config struct {
	AppEnv             string
	Port               int
	DBPath             string
	SessionKey         string
	GoogleClientID     string
	GoogleClientSecret string
	BaseURL            string
	OddsAPIKey         string
	TheOddsAPIKey      string
	GitHubToken        string
	GitHubRepo         string
	PrefillToken       string
	ReminderToken      string
	ReminderQueue      string
	RefreshToken       string
	RefreshQueue       string
	VAPIDPublicKey     string
	VAPIDPrivateKey    string
	LogLevel           zerolog.Level
	Sandbox            bool
	// CloneSandbox serves a frozen prod clone stage: a fixed clock, no ingest
	// clients, and no background refresh. It is dev-only, like Sandbox.
	CloneSandbox bool
	// CloneNow overrides the stage clock the clone database carries.
	CloneNow       string
	HolidayPreview string
	// EvalReportFile optionally points local dev and clone runs at a
	// SnapshotPayload JSON file produced by cmd/eval --format snapshot.
	EvalReportFile string
}

// Offline reports whether the server runs without any provider: the Sunday
// sandbox, or a prod clone stage. Neither may reach a paid API or send push.
func (c Config) Offline() bool { return c.Sandbox || c.CloneSandbox }

// IsProd reports whether production rules apply.
func (c Config) IsProd() bool { return c.AppEnv == EnvProd }

// PushEnabled reports whether Web Push is available. A key pair half is not
// enough: the app serves no push routes and sends nothing unless both keys are
// set.
func (c Config) PushEnabled() bool {
	return c.VAPIDPublicKey != "" && c.VAPIDPrivateKey != ""
}

// Load builds a Config from env. It reports every problem it finds, joined, so a
// misconfigured deploy shows all of them at once. The caller exits on error.
func Load(env Env) (Config, error) {
	var problems []error

	appEnv := valueOr(env, "APP_ENV", EnvDev)
	if appEnv != EnvDev && appEnv != EnvProd {
		problems = append(problems, fmt.Errorf("APP_ENV must be %q or %q, got %q", EnvDev, EnvProd, appEnv))
	}
	prod := appEnv == EnvProd
	port := portOr(env, &problems)
	sandbox := sandboxOr(env, prod, &problems)
	holidayPreview := holidayPreviewOr(env, prod, &problems)
	evalReportFile := evalReportFileOr(env, prod, &problems)

	dbPath := valueOr(env, "DB_PATH", defaultDBPath)
	if sandbox {
		dbPath = SandboxDBPath
	}

	cloneDB := strings.TrimSpace(env("PROD_CLONE_DB"))
	clone := cloneDB != ""
	cloneNow := strings.TrimSpace(env("PROD_CLONE_NOW"))
	switch {
	case prod && clone:
		problems = append(problems, errors.New("PROD_CLONE_DB is not allowed in prod"))
	case sandbox && clone:
		problems = append(problems, errors.New("PROD_CLONE_DB cannot be combined with SUNDAY_SANDBOX"))
	case clone:
		dbPath = cloneDB
		if cloneNow != "" {
			if _, err := time.Parse(time.RFC3339, cloneNow); err != nil {
				problems = append(problems, fmt.Errorf("PROD_CLONE_NOW must be an RFC 3339 time, got %q", cloneNow))
			}
		}
	}

	reminderQueue := strings.TrimSpace(env("REMINDER_QUEUE"))
	refreshQueue := strings.TrimSpace(env("REFRESH_QUEUE"))
	if refreshQueue == "" {
		refreshQueue = reminderQueue
	}

	cfg := Config{
		AppEnv:             appEnv,
		Port:               port,
		DBPath:             dbPath,
		SessionKey:         devDefault(env, "SESSION_KEY", devSessionKey, prod),
		GoogleClientID:     devDefault(env, "GOOGLE_CLIENT_ID", "", prod),
		GoogleClientSecret: devDefault(env, "GOOGLE_CLIENT_SECRET", "", prod),
		BaseURL:            baseURLOr(env, port, prod),
		OddsAPIKey:         oddsAPIKeyOr(env),
		TheOddsAPIKey:      theOddsAPIKeyOr(env),
		GitHubToken:        strings.TrimSpace(env("GITHUB_TOKEN")),
		GitHubRepo:         gitHubRepoOr(env),
		PrefillToken:       strings.TrimSpace(env("PREFILL_TOKEN")),
		ReminderToken:      strings.TrimSpace(env("REMINDER_TOKEN")),
		ReminderQueue:      reminderQueue,
		RefreshToken:       strings.TrimSpace(env("REFRESH_TOKEN")),
		RefreshQueue:       refreshQueue,
		VAPIDPublicKey:     strings.TrimSpace(env("VAPID_PUBLIC_KEY")),
		VAPIDPrivateKey:    strings.TrimSpace(env("VAPID_PRIVATE_KEY")),
		LogLevel:           levelOr(env, prod, &problems),
		Sandbox:            sandbox,
		CloneSandbox:       clone,
		CloneNow:           cloneNow,
		HolidayPreview:     holidayPreview,
		EvalReportFile:     evalReportFile,
	}

	if prod && len(cfg.SessionKey) < minSessionKeySize {
		problems = append(problems, fmt.Errorf("SESSION_KEY must be at least %d bytes in prod", minSessionKeySize))
	}
	if prod {
		problems = append(problems, requiredInProd(env, "GOOGLE_CLIENT_ID")...)
		problems = append(problems, requiredInProd(env, "GOOGLE_CLIENT_SECRET")...)
		problems = append(problems, requiredInProd(env, "BASE_URL")...)
	}
	if cfg.BaseURL != "" {
		if err := validateBaseURL(cfg.BaseURL); err != nil {
			problems = append(problems, err)
		}
	}

	return cfg, errors.Join(problems...)
}

// requiredInProd reports a missing required variable.
func requiredInProd(env Env, key string) []error {
	if strings.TrimSpace(env(key)) == "" {
		return []error{fmt.Errorf("%s is required in prod", key)}
	}
	return nil
}

// baseURLOr returns the public base URL without a trailing slash. Dev defaults
// to the local server; prod must set it.
func baseURLOr(env Env, port int, prod bool) string {
	if value := strings.TrimRight(strings.TrimSpace(env("BASE_URL")), "/"); value != "" {
		return value
	}
	if prod {
		return ""
	}
	return fmt.Sprintf("http://localhost:%d", port)
}

// validateBaseURL requires an absolute http or https URL with a host. BASE_URL
// builds OAuth redirects and invite links, so a bare hostname or a wrong scheme
// breaks sign-in for every user. http stays allowed so local dev and loopback
// smoke tests work without TLS.
func validateBaseURL(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("BASE_URL must be an http or https URL with a host, got %q", raw)
	}
	return nil
}

// valueOr returns the variable's value, or fallback when it is unset or empty.
func valueOr(env Env, key, fallback string) string {
	if value := env(key); value != "" {
		return value
	}
	return fallback
}

// devDefault applies a development default only outside prod, so prod must set
// the variable itself.
func devDefault(env Env, key, fallback string, prod bool) string {
	if prod {
		return env(key)
	}
	return valueOr(env, key, fallback)
}

func portOr(env Env, problems *[]error) int {
	raw := env("PORT")
	if raw == "" {
		return defaultPort
	}
	port, err := strconv.Atoi(raw)
	if err != nil || port < 1 || port > 65535 {
		*problems = append(*problems, fmt.Errorf("PORT must be a number from 1 to 65535, got %q", raw))
		return defaultPort
	}
	return port
}

func levelOr(env Env, prod bool, problems *[]error) zerolog.Level {
	name := valueOr(env, "LOG_LEVEL", "")
	if name == "" {
		if prod {
			name = "info"
		} else {
			name = "debug"
		}
	}
	level, err := zerolog.ParseLevel(name)
	if err != nil {
		*problems = append(*problems, fmt.Errorf("LOG_LEVEL is not a known level, got %q", name))
		return zerolog.InfoLevel
	}
	return level
}

// sandboxOr parses SUNDAY_SANDBOX. Sandbox mode is dev-only; prod rejects it
// instead of silently serving replay data.
func sandboxOr(env Env, prod bool, problems *[]error) bool {
	raw := strings.TrimSpace(env("SUNDAY_SANDBOX"))
	if raw == "" {
		return false
	}
	sandbox, err := strconv.ParseBool(raw)
	if err != nil {
		*problems = append(*problems, fmt.Errorf("SUNDAY_SANDBOX must be a boolean, got %q", raw))
		return false
	}
	if prod && sandbox {
		*problems = append(*problems, errors.New("SUNDAY_SANDBOX is not allowed in prod"))
	}
	return sandbox
}

// holidayPreviewOr parses HOLIDAY_PREVIEW. The preview is a development switch
// that forces a holiday theme on whatever the date; prod rejects it instead of
// showing an out-of-season theme to everyone.
func holidayPreviewOr(env Env, prod bool, problems *[]error) string {
	raw := strings.TrimSpace(env("HOLIDAY_PREVIEW"))
	if raw == "" {
		return ""
	}
	if raw != HolidayPreviewThanksgiving && raw != HolidayPreviewChristmas {
		*problems = append(
			*problems,
			fmt.Errorf(
				"HOLIDAY_PREVIEW must be %q or %q, got %q",
				HolidayPreviewThanksgiving,
				HolidayPreviewChristmas,
				raw,
			),
		)
		return ""
	}
	if prod {
		*problems = append(*problems, errors.New("HOLIDAY_PREVIEW is not allowed in prod"))
		return ""
	}
	return raw
}

// evalReportFileOr parses EVAL_REPORT_FILE. It is a local dev and clone
// inspection aid; prod reads versioned reports from GCS and rejects a local
// override instead of silently serving stale bytes.
func evalReportFileOr(env Env, prod bool, problems *[]error) string {
	raw := strings.TrimSpace(env("EVAL_REPORT_FILE"))
	if raw == "" {
		return ""
	}
	if prod {
		*problems = append(*problems, errors.New("EVAL_REPORT_FILE is not allowed in prod"))
		return ""
	}
	return raw
}

// oddsAPIKeyOr returns the Parlay API key. It checks PARLAY_API_KEY first,
// falling back to ODDS_API_KEY.
func oddsAPIKeyOr(env Env) string {
	if key := env("PARLAY_API_KEY"); key != "" {
		return key
	}
	return env("ODDS_API_KEY")
}

// theOddsAPIKeyOr returns The Odds API key. It checks THE_ODDS_API_KEY first;
// if unset and PARLAY_API_KEY is provided, it accepts ODDS_API_KEY as The Odds API key.
func theOddsAPIKeyOr(env Env) string {
	if key := env("THE_ODDS_API_KEY"); key != "" {
		return key
	}
	if env("PARLAY_API_KEY") != "" {
		return env("ODDS_API_KEY")
	}
	return ""
}

// gitHubRepoOr returns the target GitHub repository, defaulting to kalverra/parlay-club.
func gitHubRepoOr(env Env) string {
	if repo := strings.TrimSpace(env("GITHUB_REPO")); repo != "" {
		return repo
	}
	return defaultGitHubRepo
}
