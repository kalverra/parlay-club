package web_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	webui "github.com/kalverra/parlay-club/internal/web"
)

func TestShellPages(t *testing.T) {
	t.Parallel()

	handler := newShell(t)

	tests := []struct {
		path    string
		heading string
	}{
		{"/", "Groups"},
		{"/build", "Build a slip"},
		{"/record", "Record Book"},
	}

	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			t.Parallel()

			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, test.path, nil))

			assert.Equal(t, http.StatusOK, recorder.Code)
			assert.Equal(t, "text/html; charset=utf-8", recorder.Header().Get("Content-Type"))
			assert.Regexp(
				t,
				`(?s)<h1[^>]*>`+regexp.QuoteMeta(test.heading)+"</h1>",
				recorder.Body.String(),
			)
		})
	}
}

func TestShellMarksTheCurrentTab(t *testing.T) {
	t.Parallel()

	handler := newShell(t)

	current := regexp.MustCompile(`<a\s+href="([^"]+)"[^>]*aria-current="page"`)

	home := httptest.NewRecorder()
	handler.ServeHTTP(home, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
	require.Equal(t, http.StatusOK, home.Code)
	assert.NotContains(t, home.Body.String(), `aria-current="page"`, "Groups is outside the slim bar")

	build := httptest.NewRecorder()
	handler.ServeHTTP(build, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/build", nil))
	require.Equal(t, http.StatusOK, build.Code)
	match := current.FindStringSubmatch(build.Body.String())
	require.Len(t, match, 2)
	assert.Equal(t, "/build", match[1])

	games := httptest.NewRecorder()
	handler.ServeHTTP(games, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/games", nil))
	assert.Equal(t, http.StatusSeeOther, games.Code, "Games redirects to the active group's week")
}

func TestShellServesStatic(t *testing.T) {
	t.Parallel()

	handler := newShell(t)

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		webui.AssetURL("app.css"),
		nil,
	))

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "public, max-age=31536000, immutable", recorder.Header().Get("Cache-Control"))
	assert.NotEmpty(t, recorder.Body.String())
}

func TestShellUnknownPath(t *testing.T) {
	t.Parallel()

	handler := newShell(t)

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/nope", nil))

	assert.Equal(t, http.StatusNotFound, recorder.Code)
}

func TestShellRendersSignedInUser(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		user db.User
		want []string
		deny []string
	}{
		{
			name: "initials",
			user: db.User{Name: "Adam Hamrick", AvatarColor: db.AvatarColor("sky")},
			want: []string{`href="/me"`, `title="Adam Hamrick"`, ">AH</span", "bg-sky-500"},
			deny: []string{"<img"},
		},
		{
			name: "picture",
			user: db.User{
				Name:        "Adam Hamrick",
				AvatarColor: db.AvatarColor("sky"),
				PictureURL:  "https://example.com/ada.png",
			},
			want: []string{
				`href="/me"`,
				`title="Adam Hamrick"`,
				`src="https://example.com/ada.png"`,
				`referrerpolicy="no-referrer"`,
			},
			deny: []string{">AH</span"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			handler := newShellWithUser(t, func(context.Context) (db.User, bool) {
				return test.user, true
			})

			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, httptest.NewRequestWithContext(
				t.Context(),
				http.MethodGet,
				"/",
				nil,
			))

			require.Equal(t, http.StatusOK, recorder.Code)
			body := recorder.Body.String()
			for _, want := range test.want {
				assert.Contains(t, body, want)
			}
			for _, deny := range test.deny {
				assert.NotContains(t, body, deny)
			}
		})
	}
}

// newShell builds the web routes the way the server does.
func newShell(t *testing.T) http.Handler {
	t.Helper()

	return newShellWithUser(t, nil)
}

// newShellWithUser builds the web routes with a stub user lookup.
func newShellWithUser(t *testing.T, userFrom webui.UserFrom) http.Handler {
	t.Helper()

	renderer, err := sharedTestRenderer()
	require.NoError(t, err)

	return webui.New(zerolog.Nop(), renderer, userFrom, nil)
}
