package auth_test

import (
	"testing"

	_ "github.com/kimihito-sandbox/pocketbase-go-fullstack/migrations"

	"github.com/kimihito-sandbox/pocketbase-go-fullstack/internal/auth"
	"github.com/kimihito-sandbox/pocketbase-go-fullstack/testutil"
)

func TestSessionManager_CreateSession(t *testing.T) {
	app := testutil.NewTestApp(t)
	defer app.Cleanup()

	user := testutil.CreateTestUser(t, app, "session-test@example.com", "password123456", "Test User")
	sm := auth.NewSessionManager(app)

	token, err := sm.CreateSession(user.Id)
	if err != nil {
		t.Fatalf("CreateSession failed: %v", err)
	}
	if token == "" {
		t.Fatal("expected non-empty token")
	}
	if len(token) < 32 {
		t.Fatalf("token too short: %d chars", len(token))
	}
}

func TestSessionManager_ValidateSession(t *testing.T) {
	app := testutil.NewTestApp(t)
	defer app.Cleanup()

	user := testutil.CreateTestUser(t, app, "session-test@example.com", "password123456", "Test User")
	sm := auth.NewSessionManager(app)
	token, _ := sm.CreateSession(user.Id)

	t.Run("valid token returns user", func(t *testing.T) {
		record, err := sm.ValidateSession(token)
		if err != nil {
			t.Fatalf("ValidateSession failed: %v", err)
		}
		if record.Id != user.Id {
			t.Fatalf("expected user %s, got %s", user.Id, record.Id)
		}
	})

	t.Run("invalid token returns error", func(t *testing.T) {
		_, err := sm.ValidateSession("invalid-token")
		if err == nil {
			t.Fatal("expected error for invalid token")
		}
	})
}

func TestSessionManager_DeleteSession(t *testing.T) {
	app := testutil.NewTestApp(t)
	defer app.Cleanup()

	user := testutil.CreateTestUser(t, app, "session-test@example.com", "password123456", "Test User")
	sm := auth.NewSessionManager(app)
	token, _ := sm.CreateSession(user.Id)

	if err := sm.DeleteSession(token); err != nil {
		t.Fatalf("DeleteSession failed: %v", err)
	}
	if _, err := sm.ValidateSession(token); err == nil {
		t.Fatal("session should be invalid after deletion")
	}
}

func TestSessionManager_DeleteUserSessions(t *testing.T) {
	app := testutil.NewTestApp(t)
	defer app.Cleanup()

	user := testutil.CreateTestUser(t, app, "session-test@example.com", "password123456", "Test User")
	sm := auth.NewSessionManager(app)
	t1, _ := sm.CreateSession(user.Id)
	t2, _ := sm.CreateSession(user.Id)

	if err := sm.DeleteUserSessions(user.Id); err != nil {
		t.Fatalf("DeleteUserSessions failed: %v", err)
	}
	if _, err := sm.ValidateSession(t1); err == nil {
		t.Fatal("session 1 should be invalid")
	}
	if _, err := sm.ValidateSession(t2); err == nil {
		t.Fatal("session 2 should be invalid")
	}
}
