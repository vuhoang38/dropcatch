//go:build manual

// Run with: go test -tags manual -run TestSessionCookies ./internal/browser/
//
// Needs Google Chrome. It checks that a login kept in a session cookie, like
// Lazada's, survives Chrome restarting.
package browser

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

func fixedKey() ([]byte, error) { return testKey, nil }

// sessionSite sets a session cookie at /login, and /check says whether the
// browser sent it back.
func sessionSite(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/login" {
			http.SetCookie(w, &http.Cookie{Name: "sid", Value: "abc", Path: "/"})
		}
		if ck, err := r.Cookie("sid"); err == nil && ck.Value == "abc" {
			w.Write([]byte("<p>logged in</p>"))
			return
		}
		w.Write([]byte("<p>logged out</p>"))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func loggedIn(t *testing.T, c *Chrome, url string) bool {
	page, err := c.Load(context.Background(), url, nil)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Contains(page.HTML, "logged in")
}

func TestSessionCookiesSurviveRestart(t *testing.T) {
	srv := sessionSite(t)
	profile := t.TempDir()
	c := New(Config{ProfileDir: profile, Settle: time.Second, CookieKey: fixedKey})
	loggedIn(t, c, srv.URL+"/login")
	if !loggedIn(t, c, srv.URL+"/check") {
		t.Fatal("login didn't set the cookie")
	}
	c.Close()

	c = New(Config{ProfileDir: profile, Settle: time.Second, CookieKey: fixedKey})
	defer c.Close()
	if !loggedIn(t, c, srv.URL+"/check") {
		t.Fatal("logged out after Chrome restarted")
	}
}

func TestSessionCookiesSurviveCrash(t *testing.T) {
	srv := sessionSite(t)
	profile := t.TempDir()
	c := New(Config{ProfileDir: profile, Settle: time.Second, CookieKey: fixedKey})
	defer c.Close()
	loggedIn(t, c, srv.URL+"/login")
	if !loggedIn(t, c, srv.URL+"/check") {
		t.Fatal("login didn't set the cookie")
	}
	for pid := range chromePIDs(profile) {
		if p, err := os.FindProcess(pid); err == nil {
			_ = p.Signal(syscall.SIGKILL)
		}
	}
	time.Sleep(2 * time.Second)

	if !loggedIn(t, c, srv.URL+"/check") {
		t.Fatal("logged out after Chrome crashed")
	}
}

func TestSessionCookiesSurviveClosingLoginWindow(t *testing.T) {
	srv := sessionSite(t)
	profile := t.TempDir()
	c := New(Config{ProfileDir: profile, Settle: time.Second, CookieKey: fixedKey})
	defer c.Close()
	polls := 0
	err := c.OpenVisible(context.Background(), srv.URL+"/login", func(map[string]string) bool {
		// Leave one poll for the cookie to be saved, then close the window
		// the way you would.
		if polls++; polls == 2 {
			closeAllTabs(t, profile)
		}
		return false
	}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if !loggedIn(t, c, srv.URL+"/check") {
		t.Fatal("logged out after you closed the login window")
	}
}

func TestKeychainKey(t *testing.T) {
	const service, account = "Dropcatch test", "probe"
	t.Cleanup(func() { _ = exec.Command("security", "delete-generic-password", "-s", service, "-a", account).Run() })
	first, err := keychainKey(service, account)
	if err != nil {
		t.Fatal(err)
	}
	again, err := keychainKey(service, account)
	if err != nil || !bytes.Equal(first, again) || len(first) != 32 {
		t.Fatalf("second read gave %x, %v; want the same key %x", again, err, first)
	}
}
