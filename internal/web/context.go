package web

import "context"

type ctxKey int

const (
	ctxSessionToken ctxKey = iota + 1
	ctxCSRF
	ctxUserID
	ctxUserEmail
)

func WithSession(ctx context.Context, token, csrf string, userID int64, email string) context.Context {
	ctx = context.WithValue(ctx, ctxSessionToken, token)
	ctx = context.WithValue(ctx, ctxCSRF, csrf)
	ctx = context.WithValue(ctx, ctxUserID, userID)
	ctx = context.WithValue(ctx, ctxUserEmail, email)
	return ctx
}

func SessionToken(ctx context.Context) string {
	v, _ := ctx.Value(ctxSessionToken).(string)
	return v
}

func CSRFToken(ctx context.Context) string {
	v, _ := ctx.Value(ctxCSRF).(string)
	return v
}

func UserID(ctx context.Context) int64 {
	v, _ := ctx.Value(ctxUserID).(int64)
	return v
}

func UserEmail(ctx context.Context) string {
	v, _ := ctx.Value(ctxUserEmail).(string)
	return v
}
