package console

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type sessionStore struct {
	key    []byte
	ttl    time.Duration
	cookie string
}

func newSessionStore(cfgPath string) *sessionStore {
	s := &sessionStore{
		ttl:    12 * time.Hour,
		cookie: "mrsf_session",
	}
	s.key = loadOrCreateSessionKey(cfgPath)
	return s
}

func loadOrCreateSessionKey(cfgPath string) []byte {
	dir := filepath.Dir(cfgPath)
	if dir == "" || dir == "." {
		b := make([]byte, 32)
		_, _ = rand.Read(b)
		return b
	}
	keyPath := filepath.Join(dir, "session.key")
	if b, err := os.ReadFile(keyPath); err == nil && len(b) >= 32 {
		return b[:32]
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic("session key: " + err.Error())
	}
	_ = os.MkdirAll(dir, 0755)
	_ = os.WriteFile(keyPath, b, 0600)
	return b
}

func (s *sessionStore) sign(payload string) []byte {
	mac := hmac.New(sha256.New, s.key)
	_, _ = mac.Write([]byte(payload))
	return mac.Sum(nil)
}

func (s *sessionStore) issue(w http.ResponseWriter) {
	exp := time.Now().Add(s.ttl).Unix()
	payload := strconv.FormatInt(exp, 10)
	sig := hex.EncodeToString(s.sign(payload))
	val := payload + "." + sig
	http.SetCookie(w, &http.Cookie{
		Name:     s.cookie,
		Value:    val,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(s.ttl.Seconds()),
	})
}

func (s *sessionStore) clear(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: s.cookie, Value: "", Path: "/", MaxAge: -1})
}

func (s *sessionStore) valid(r *http.Request) bool {
	c, err := r.Cookie(s.cookie)
	if err != nil || c.Value == "" {
		return false
	}
	parts := strings.SplitN(c.Value, ".", 2)
	if len(parts) != 2 {
		return false
	}
	want, err := hex.DecodeString(parts[1])
	if err != nil {
		return false
	}
	got := s.sign(parts[0])
	if subtle.ConstantTimeCompare(got, want) != 1 {
		return false
	}
	exp, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return false
	}
	return true
}

func passwordOK(want, got string) bool {
	if want == "" {
		return true
	}
	return subtle.ConstantTimeCompare([]byte(want), []byte(got)) == 1
}