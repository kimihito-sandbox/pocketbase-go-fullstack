package shared

import (
	"context"

	"github.com/pocketbase/pocketbase/core"
)

type contextKey string

const (
	userKey         contextKey = "user"
	sessionTokenKey contextKey = "sessionToken"
	csrfTokenKey    contextKey = "csrfToken"
)

func WithUser(ctx context.Context, user *core.Record) context.Context {
	return context.WithValue(ctx, userKey, user)
}

func UserFromContext(ctx context.Context) *core.Record {
	user, _ := ctx.Value(userKey).(*core.Record)
	return user
}

func WithSessionToken(ctx context.Context, token string) context.Context {
	return context.WithValue(ctx, sessionTokenKey, token)
}

func SessionTokenFromContext(ctx context.Context) string {
	token, _ := ctx.Value(sessionTokenKey).(string)
	return token
}

func WithCSRFToken(ctx context.Context, token string) context.Context {
	return context.WithValue(ctx, csrfTokenKey, token)
}

func CSRFTokenFromContext(ctx context.Context) string {
	token, _ := ctx.Value(csrfTokenKey).(string)
	return token
}
