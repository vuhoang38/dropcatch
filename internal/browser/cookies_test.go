package browser

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/chromedp/cdproto/network"
)

func TestSessionCookieFileKeepsOnlySessionCookies(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cookies.json")
	cs := []*network.Cookie{
		{Name: "lzd_sid", Value: "s1", Domain: ".lazada.sg", Path: "/", Session: true, Secure: true, HTTPOnly: true, Priority: network.CookiePriorityMedium, SourceScheme: network.CookieSourceSchemeSecure, SourcePort: 443},
		{Name: "EGG_SESS", Value: "e1", Domain: "www.lazada.sg", Path: "/", Session: true, Priority: network.CookiePriorityMedium, SourceScheme: network.CookieSourceSchemeNonSecure, SourcePort: 80},
		{Name: "SPC_U", Value: "42", Domain: ".shopee.sg", Path: "/", Expires: 1830000000, Priority: network.CookiePriorityMedium, SourceScheme: network.CookieSourceSchemeSecure, SourcePort: 443},
	}
	changed, err := writeSessionCookies(path, cs, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(changed) == 0 {
		t.Fatal("first write reported no change")
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("cookie file mode = %v, %v; want 0600", info.Mode().Perm(), err)
	}

	got, err := readSessionCookies(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("read %d cookies, want the 2 session ones: %+v", len(got), got)
	}
	// A domain cookie keeps its domain. A host only cookie is set by URL,
	// so it doesn't spread to the site's other hosts.
	if p := got[0]; p.Name != "lzd_sid" || p.Domain != ".lazada.sg" || p.URL != "" || !p.Secure || !p.HTTPOnly || p.Expires != nil {
		t.Fatalf("lzd_sid = %+v", p)
	}
	if p := got[1]; p.Name != "EGG_SESS" || p.Domain != "" || p.URL != "http://www.lazada.sg/" {
		t.Fatalf("EGG_SESS = %+v", p)
	}

	again, err := writeSessionCookies(path, cs, changed)
	if err != nil {
		t.Fatal(err)
	}
	if again != nil {
		t.Fatal("rewrote the file although nothing changed")
	}
}

func TestReadSessionCookiesWithoutFile(t *testing.T) {
	got, err := readSessionCookies(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil || got != nil {
		t.Fatalf("got %v, %v; want nothing", got, err)
	}
}
