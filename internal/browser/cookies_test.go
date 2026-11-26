package browser

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/chromedp/cdproto/network"
)

var testKey = bytes.Repeat([]byte{7}, 32)

func testCookies() []*network.Cookie {
	return []*network.Cookie{
		{Name: "lzd_sid", Value: "secret-session", Domain: ".lazada.sg", Path: "/", Session: true, Secure: true, HTTPOnly: true, Priority: network.CookiePriorityMedium, SourceScheme: network.CookieSourceSchemeSecure, SourcePort: 443},
		{Name: "EGG_SESS", Value: "e1", Domain: "www.lazada.sg", Path: "/", Session: true, Priority: network.CookiePriorityMedium, SourceScheme: network.CookieSourceSchemeNonSecure, SourcePort: 80},
		{Name: "SPC_U", Value: "42", Domain: ".shopee.sg", Path: "/", Expires: 1830000000, Priority: network.CookiePriorityMedium, SourceScheme: network.CookieSourceSchemeSecure, SourcePort: 443},
	}
}

func TestSessionCookieFileKeepsOnlySessionCookies(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cookies")
	cs := testCookies()
	changed, err := writeSessionCookies(path, testKey, cs, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(changed) == 0 {
		t.Fatal("first write reported no change")
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("cookie file mode = %v, %v; want 0600", info.Mode().Perm(), err)
	}

	got, err := readSessionCookies(path, testKey)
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

	again, err := writeSessionCookies(path, testKey, cs, changed)
	if err != nil {
		t.Fatal(err)
	}
	if again != nil {
		t.Fatal("rewrote the file although nothing changed")
	}
}

func TestSessionCookieFileIsEncrypted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cookies")
	if _, err := writeSessionCookies(path, testKey, testCookies(), nil); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	for _, plain := range []string{"secret-session", "lzd_sid", "lazada"} {
		if bytes.Contains(b, []byte(plain)) {
			t.Fatalf("file holds %q in plain text", plain)
		}
	}

	wrong := bytes.Repeat([]byte{8}, 32)
	if got, err := readSessionCookies(path, wrong); err == nil {
		t.Fatalf("read with the wrong key: %+v", got)
	}

	// Two writes of the same cookies differ, so the file gives nothing away.
	other := filepath.Join(t.TempDir(), "cookies")
	_, _ = writeSessionCookies(other, testKey, testCookies(), nil)
	if b2, _ := os.ReadFile(other); bytes.Equal(b, b2) {
		t.Fatal("same cookies encrypted to the same bytes")
	}
}

// Before encryption the file was plain JSON. Read it once so you stay logged
// in across the update. The next save encrypts it.
func TestReadsOldPlainCookieFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cookies")
	if err := os.WriteFile(path, []byte(`[{"name":"lzd_sid","value":"s1","domain":".lazada.sg","path":"/","expires":-1,"size":9,"httpOnly":true,"secure":true,"session":true,"priority":"Medium","sourceScheme":"Secure","sourcePort":443,"partitionKeyOpaque":false}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := readSessionCookies(path, testKey)
	if err != nil || len(got) != 1 || got[0].Value != "s1" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestReadSessionCookiesWithoutFile(t *testing.T) {
	got, err := readSessionCookies(filepath.Join(t.TempDir(), "missing"), testKey)
	if err != nil || got != nil {
		t.Fatalf("got %v, %v; want nothing", got, err)
	}
}
