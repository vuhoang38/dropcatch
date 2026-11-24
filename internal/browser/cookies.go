package browser

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/storage"
	"github.com/chromedp/chromedp"
)

// Some sites keep your login in session cookies, which Chrome deletes when it
// quits. Lazada keeps lzd_sid and _tb_token_ that way. Chrome quits more often
// than you'd think: when Dropcatch restarts, when Chrome crashes, and when it
// stops answering and Dropcatch relaunches it. Each time logged you out of
// Lazada. So Dropcatch keeps its own copy of the session cookies, updated
// after every page load, and puts them back each time Chrome starts.
//
// The copy sits in the profile, next to Chrome's own cookies.
const sessionCookieFile = "dropcatch-session-cookies.json"

func (c *Chrome) cookiePath() string {
	return filepath.Join(c.cfg.ProfileDir, sessionCookieFile)
}

// saveSessionCookies copies Chrome's session cookies to the cookie file.
func (c *Chrome) saveSessionCookies() {
	ctx, cancel := context.WithTimeout(c.tab, 10*time.Second)
	defer cancel()
	var cs []*network.Cookie
	err := chromedp.Run(ctx, chromedp.ActionFunc(func(ctx context.Context) error {
		var err error
		cs, err = storage.GetCookies().Do(ctx)
		return err
	}))
	if err != nil {
		return // Chrome is in trouble; keep the last copy
	}
	b, err := writeSessionCookies(c.cookiePath(), cs, c.savedCookies)
	if err != nil {
		log.Printf("chrome: save session cookies: %v", err)
		return
	}
	if b != nil {
		c.savedCookies = b
	}
}

// restoreSessionCookies puts the saved session cookies back into a Chrome
// that just started.
func (c *Chrome) restoreSessionCookies(ctx context.Context) {
	ps, err := readSessionCookies(c.cookiePath())
	if err != nil {
		log.Printf("chrome: read session cookies: %v", err)
		return
	}
	if len(ps) == 0 {
		return
	}
	set, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := chromedp.Run(set, storage.SetCookies(ps)); err != nil {
		log.Printf("chrome: restore session cookies: %v", err)
	}
}

// writeSessionCookies writes the session cookies in cs to path, readable only
// by you, since they hold your logins. It skips the write when the result
// matches last, and returns what it wrote, or nil when it skipped.
func writeSessionCookies(path string, cs []*network.Cookie, last []byte) ([]byte, error) {
	keep := []*network.Cookie{}
	for _, ck := range cs {
		if ck.Session {
			keep = append(keep, ck)
		}
	}
	b, err := json.Marshal(keep)
	if err != nil {
		return nil, err
	}
	if bytes.Equal(b, last) {
		return nil, nil
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, path); err != nil {
		return nil, err
	}
	return b, nil
}

// readSessionCookies reads the cookie file back as cookies Chrome can set.
// No file means nothing saved yet.
func readSessionCookies(path string) ([]*network.CookieParam, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var cs []*network.Cookie
	if err := json.Unmarshal(b, &cs); err != nil {
		return nil, err
	}
	ps := make([]*network.CookieParam, 0, len(cs))
	for _, ck := range cs {
		p := &network.CookieParam{
			Name: ck.Name, Value: ck.Value, Path: ck.Path,
			Secure: ck.Secure, HTTPOnly: ck.HTTPOnly, SameSite: ck.SameSite,
			Priority: ck.Priority, PartitionKey: ck.PartitionKey,
		}
		// Chrome reports a host only cookie by its bare host and a domain
		// cookie with a leading dot. Setting a domain would turn a host only
		// cookie into a domain one, so set those by URL instead.
		if strings.HasPrefix(ck.Domain, ".") {
			p.Domain = ck.Domain
		} else {
			scheme := "http"
			if ck.Secure {
				scheme = "https"
			}
			p.URL = scheme + "://" + ck.Domain + ck.Path
		}
		ps = append(ps, p)
	}
	return ps, nil
}
