package browser

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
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
// The copy sits in the profile, next to Chrome's own cookies. It's encrypted
// with a key kept in your Keychain, so a backup or a copy of the file doesn't
// carry your logins.
const sessionCookieFile = "dropcatch-session-cookies"

// sealedMagic starts an encrypted cookie file. A file without it is the plain
// JSON written before encryption.
var sealedMagic = []byte("DCK1")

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
	key, err := c.cookieKey()
	if err != nil {
		return // never fall back to plain text
	}
	b, err := writeSessionCookies(c.cookiePath(), key, cs, c.savedCookies)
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
	// The plain file from before encryption. The next save encrypts it.
	old := filepath.Join(c.cfg.ProfileDir, "dropcatch-session-cookies.json")
	if _, err := os.Stat(c.cookiePath()); errors.Is(err, fs.ErrNotExist) {
		_ = os.Rename(old, c.cookiePath())
	}
	key, err := c.cookieKey()
	if err != nil {
		return
	}
	ps, err := readSessionCookies(c.cookiePath(), key)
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

// writeSessionCookies encrypts the session cookies in cs with key and writes
// them to path, readable only by you. It skips the write when the cookies
// match last, and returns the cookies as JSON, or nil when it skipped.
func writeSessionCookies(path string, key []byte, cs []*network.Cookie, last []byte) ([]byte, error) {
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
	sealed, err := seal(key, b)
	if err != nil {
		return nil, err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, sealed, 0o600); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, path); err != nil {
		return nil, err
	}
	return b, nil
}

// readSessionCookies decrypts the cookie file back into cookies Chrome can
// set. No file means nothing saved yet.
func readSessionCookies(path string, key []byte) ([]*network.CookieParam, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if bytes.HasPrefix(b, sealedMagic) {
		if b, err = open(key, b[len(sealedMagic):]); err != nil {
			return nil, err
		}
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

// seal encrypts b with AES-GCM under a fresh random nonce.
func seal(key, b []byte) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	out := append(bytes.Clone(sealedMagic), nonce...)
	return gcm.Seal(out, nonce, b, sealedMagic), nil
}

// open reverses seal. It fails if the key is wrong or the file was changed.
func open(key, sealed []byte) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	if len(sealed) < gcm.NonceSize() {
		return nil, errors.New("cookie file is cut short")
	}
	nonce, rest := sealed[:gcm.NonceSize()], sealed[gcm.NonceSize():]
	return gcm.Open(nil, nonce, rest, sealedMagic)
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
