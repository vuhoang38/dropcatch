package browser

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os/exec"
	"strings"
)

// Where the session cookie key lives in your login Keychain.
const (
	keychainService = "Dropcatch"
	keychainAccount = "session-cookies"
)

// KeychainKey returns the 32 byte key for the session cookie file, making one
// on first use. It goes through Apple's security tool, so the item trusts
// that tool and Dropcatch reads it without a prompt. That also means any
// program running as you can read it. It still keeps the file useless on its
// own, in a backup or a copy.
func KeychainKey() ([]byte, error) {
	return keychainKey(keychainService, keychainAccount)
}

func keychainKey(service, account string) ([]byte, error) {
	key, err := findKey(service, account)
	if !errors.Is(err, errNoKey) {
		return key, err
	}
	key = make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	// Pass the key on stdin, so it never shows in the process list.
	cmd := exec.Command("security", "-i")
	cmd.Stdin = strings.NewReader(fmt.Sprintf("add-generic-password -s %q -a %q -w %s\n", service, account, hex.EncodeToString(key)))
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("keychain: add key: %v: %s", err, out)
	}
	// Read it back, in case another Dropcatch added one first.
	return findKey(service, account)
}

var errNoKey = errors.New("keychain: no key yet")

func findKey(service, account string) ([]byte, error) {
	var stderr bytes.Buffer
	cmd := exec.Command("security", "find-generic-password", "-s", service, "-a", account, "-w")
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 44 { // item not found
		return nil, errNoKey
	}
	if err != nil {
		return nil, fmt.Errorf("keychain: read key: %v: %s", err, strings.TrimSpace(stderr.String()))
	}
	key, err := hex.DecodeString(strings.TrimSpace(string(out)))
	if err != nil || len(key) != 32 {
		return nil, fmt.Errorf("keychain: %s %s isn't a 32 byte hex key", service, account)
	}
	return key, nil
}

// cookieKey returns the session cookie key, asking the Keychain until it
// answers. It logs a failure once, not on every page load.
func (c *Chrome) cookieKey() ([]byte, error) {
	if c.key != nil {
		return c.key, nil
	}
	key, err := c.cfg.CookieKey()
	if err != nil {
		if msg := err.Error(); msg != c.keyErr {
			log.Printf("chrome: no key for session cookies, so logins won't survive a restart: %v", err)
			c.keyErr = msg
		}
		return nil, err
	}
	c.key, c.keyErr = key, ""
	return key, nil
}
