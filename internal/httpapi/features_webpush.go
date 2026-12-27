package httpapi

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"phleet/internal/model"
	"phleet/internal/secrets"
)

const settingVAPID = "vapid_key"

func (s *Server) ensureVAPIDKey() (*ecdsa.PrivateKey, string, error) {
	if raw, err := s.st.GetSetting(settingVAPID); err == nil && raw != "" {
		dec, err := secrets.Decrypt(s.cfg.SessionKey, strings.TrimPrefix(raw, encryptedSettingPfx))
		if err == nil {
			if priv, err := x509.ParseECPrivateKey(dec); err == nil {
				pub := elliptic.Marshal(elliptic.P256(), priv.PublicKey.X, priv.PublicKey.Y)
				return priv, base64.RawURLEncoding.EncodeToString(pub), nil
			}
		}
	}
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, "", err
	}
	der, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		return nil, "", err
	}
	enc, err := secrets.Encrypt(s.cfg.SessionKey, der)
	if err != nil {
		return nil, "", err
	}
	if err := s.st.SetSetting(settingVAPID, encryptedSettingPfx+enc); err != nil {
		return nil, "", err
	}
	pub := elliptic.Marshal(elliptic.P256(), priv.PublicKey.X, priv.PublicKey.Y)
	return priv, base64.RawURLEncoding.EncodeToString(pub), nil
}

func (s *Server) handleGetVAPIDKey(w http.ResponseWriter, _ *http.Request) {
	_, pub, err := s.ensureVAPIDKey()
	if err != nil {
		apiErr(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"publicKey": pub})
}

func (s *Server) handlePushSubscribe(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Endpoint string `json:"endpoint"`
		Keys     struct {
			P256DH string `json:"p256dh"`
			Auth   string `json:"auth"`
		} `json:"keys"`
	}
	if err := readJSON(r, &body, 32<<10); err != nil {
		apiErr(w, 400, err)
		return
	}
	if err := validateNotifyURL("endpoint", strings.TrimSpace(body.Endpoint)); err != nil || body.Endpoint == "" {
		apiErr(w, 400, errors.New("valid push endpoint URL is required"))
		return
	}
	sub := model.PushSubscription{
		ID:       uuid.NewString(),
		Endpoint: strings.TrimSpace(body.Endpoint),
		P256DH:   strings.TrimSpace(body.Keys.P256DH),
		Auth:     strings.TrimSpace(body.Keys.Auth),
	}
	if err := s.st.UpsertPushSubscription(sub); err != nil {
		apiErr(w, 500, err)
		return
	}
	writeJSON(w, 201, map[string]any{"ok": true, "id": sub.ID})
}

func (s *Server) handlePushUnsubscribe(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Endpoint string `json:"endpoint"`
	}
	if err := readJSON(r, &body, 16<<10); err != nil {
		apiErr(w, 400, err)
		return
	}
	_ = s.st.DeletePushSubscription(strings.TrimSpace(body.Endpoint))
	writeJSON(w, 200, map[string]any{"ok": true})
}

func signVAPIDJWT(priv *ecdsa.PrivateKey, audience, subject string) (string, error) {
	hdr := base64.RawURLEncoding.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`))
	claimsBytes, _ := json.Marshal(map[string]any{
		"aud": audience,
		"exp": time.Now().Add(12 * time.Hour).Unix(),
		"sub": subject,
	})
	claims := base64.RawURLEncoding.EncodeToString(claimsBytes)
	signingInput := hdr + "." + claims
	hash := sha256.Sum256([]byte(signingInput))
	r, sVal, err := ecdsa.Sign(rand.Reader, priv, hash[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	sVal.FillBytes(sig[32:])
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// sendWebPushAlerts sends a VAPID-signed wake-up ping to every registered PWA
// subscription so the service worker displays the latest alert without leaking
// alert bodies through third-party push relays.
func (s *Server) sendWebPushAlerts() {
	subs, err := s.st.ListPushSubscriptions()
	if err != nil || len(subs) == 0 {
		return
	}
	priv, pub, err := s.ensureVAPIDKey()
	if err != nil {
		return
	}
	subject := "mailto:alerts@localhost"
	if publicURL, _ := s.Edge(); publicURL != "" {
		subject = publicURL
	}
	for _, sub := range subs {
		u, err := url.Parse(sub.Endpoint)
		if err != nil {
			continue
		}
		aud := u.Scheme + "://" + u.Host
		jwt, err := signVAPIDJWT(priv, aud, subject)
		if err != nil {
			continue
		}
		req, err := http.NewRequest(http.MethodPost, sub.Endpoint, bytes.NewReader(nil))
		if err != nil {
			continue
		}
		req.Header.Set("TTL", "300")
		req.Header.Set("Authorization", "vapid t="+jwt+", k="+pub)
		resp, err := sharedNotifyClient.Do(req)
		if err != nil {
			continue
		}
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusGone || resp.StatusCode == http.StatusNotFound {
			_ = s.st.DeletePushSubscription(sub.Endpoint)
		}
	}
}
