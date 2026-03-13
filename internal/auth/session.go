package auth

import (
	"crypto/rand"
	"encoding/base64"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/dbx"
)

const (
	SessionDuration   = 24 * time.Hour
	SessionExtendAt   = 12 * time.Hour
	SessionCollection = "sessions"
)

type SessionManager struct {
	app core.App
}

func NewSessionManager(app core.App) *SessionManager {
	return &SessionManager{app: app}
}

func (sm *SessionManager) CreateSession(userId string) (string, error) {
	token, err := generateToken()
	if err != nil {
		return "", err
	}
	csrfToken, err := generateToken()
	if err != nil {
		return "", err
	}

	collection, err := sm.app.FindCollectionByNameOrId(SessionCollection)
	if err != nil {
		return "", err
	}

	record := core.NewRecord(collection)
	record.Set("token", token)
	record.Set("user", userId)
	record.Set("expiresAt", time.Now().Add(SessionDuration))
	record.Set("csrfToken", csrfToken)

	if err := sm.app.Save(record); err != nil {
		return "", err
	}
	return token, nil
}

func (sm *SessionManager) ValidateSession(token string) (*core.Record, error) {
	session, err := sm.app.FindFirstRecordByFilter(
		SessionCollection,
		"token = {:token} && expiresAt > {:now}",
		dbx.Params{"token": token, "now": time.Now().UTC().Format(time.RFC3339)},
	)
	if err != nil {
		return nil, err
	}
	return sm.app.FindRecordById("users", session.GetString("user"))
}

func (sm *SessionManager) ExtendSession(token string) error {
	session, err := sm.app.FindFirstRecordByFilter(
		SessionCollection, "token = {:token}", dbx.Params{"token": token},
	)
	if err != nil {
		return err
	}
	session.Set("expiresAt", time.Now().Add(SessionDuration))
	return sm.app.Save(session)
}

func (sm *SessionManager) ShouldExtend(token string) (bool, error) {
	session, err := sm.app.FindFirstRecordByFilter(
		SessionCollection, "token = {:token}", dbx.Params{"token": token},
	)
	if err != nil {
		return false, err
	}
	remaining := time.Until(session.GetDateTime("expiresAt").Time())
	return remaining < SessionExtendAt, nil
}

func (sm *SessionManager) DeleteSession(token string) error {
	session, err := sm.app.FindFirstRecordByFilter(
		SessionCollection, "token = {:token}", dbx.Params{"token": token},
	)
	if err != nil {
		return err
	}
	return sm.app.Delete(session)
}

func (sm *SessionManager) DeleteUserSessions(userId string) error {
	sessions, err := sm.app.FindRecordsByFilter(
		SessionCollection, "user = {:userId}", "", 0, 0, dbx.Params{"userId": userId},
	)
	if err != nil {
		return err
	}
	for _, s := range sessions {
		if err := sm.app.Delete(s); err != nil {
			return err
		}
	}
	return nil
}

func (sm *SessionManager) CleanupExpired() error {
	sessions, err := sm.app.FindRecordsByFilter(
		SessionCollection, "expiresAt < {:now}", "", 0, 0,
		dbx.Params{"now": time.Now().UTC().Format(time.RFC3339)},
	)
	if err != nil {
		return err
	}
	for _, s := range sessions {
		if err := sm.app.Delete(s); err != nil {
			return err
		}
	}
	return nil
}

func (sm *SessionManager) GetCSRFToken(token string) (string, error) {
	session, err := sm.app.FindFirstRecordByFilter(
		SessionCollection, "token = {:token}", dbx.Params{"token": token},
	)
	if err != nil {
		return "", err
	}
	return session.GetString("csrfToken"), nil
}

func generateToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.URLEncoding.WithPadding(base64.NoPadding).EncodeToString(b), nil
}
