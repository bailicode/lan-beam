package share

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
)

const authCookieName = "lanbeam_auth"

// Authenticator guards endpoints with an optional PIN using HMAC-signed HttpOnly cookies.
type Authenticator struct {
	pin    string
	secret []byte
	token  string
}

// NewAuthenticator creates an Authenticator. An empty PIN disables authentication.
func NewAuthenticator(pin string) (*Authenticator, error) {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return nil, err
	}
	a := &Authenticator{
		pin:    pin,
		secret: secret,
	}
	if pin != "" {
		mac := hmac.New(sha256.New, secret)
		mac.Write([]byte("lanbeam-session:"))
		mac.Write([]byte(pin))
		a.token = hex.EncodeToString(mac.Sum(nil))
	}
	return a, nil
}

// Enabled reports whether PIN authentication is active.
func (a *Authenticator) Enabled() bool {
	return a.pin != ""
}

// VerifyPIN compares candidate against the configured PIN in constant time.
func (a *Authenticator) VerifyPIN(candidate string) bool {
	if !a.Enabled() {
		return true
	}
	return subtle.ConstantTimeCompare([]byte(candidate), []byte(a.pin)) == 1
}

// Token returns the session token for the active PIN.
func (a *Authenticator) Token() string {
	return a.token
}

// IsAuthenticated checks session cookie, X-LanBeam-Pin header, and ?pin= query parameter.
func (a *Authenticator) IsAuthenticated(r *http.Request) bool {
	if !a.Enabled() {
		return true
	}
	if c, err := r.Cookie(authCookieName); err == nil {
		if subtle.ConstantTimeCompare([]byte(c.Value), []byte(a.token)) == 1 {
			return true
		}
	}
	if headerPIN := r.Header.Get("X-LanBeam-Pin"); headerPIN != "" {
		if a.VerifyPIN(headerPIN) {
			return true
		}
	}
	if queryPIN := r.URL.Query().Get("pin"); queryPIN != "" {
		if a.VerifyPIN(queryPIN) {
			return true
		}
	}
	return false
}

// SetCookie writes the authenticated HttpOnly cookie.
func (a *Authenticator) SetCookie(w http.ResponseWriter) {
	a.SetCookieForRequest(w, nil)
}

// SetCookieForRequest writes the authenticated HttpOnly cookie, marking Secure when served over TLS.
func (a *Authenticator) SetCookieForRequest(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     authCookieName,
		Value:    a.token,
		Path:     "/",
		HttpOnly: true,
		Secure:   r != nil && r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   86400 * 7,
	})
}

// ClearCookie removes the authentication cookie.
func (a *Authenticator) ClearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     authCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}
