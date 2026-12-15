// Package reqmeta membawa asal request sampai ke pencatat audit.
package reqmeta

import (
	"context"
	"encoding/json"
)

type key struct{}

type meta struct {
	IP        string `json:"ip,omitempty"`
	UserAgent string `json:"user_agent,omitempty"`
}

func With(ctx context.Context, ip, userAgent string) context.Context {
	return context.WithValue(ctx, key{}, meta{ip, userAgent})
}

// JSON mengembalikan isi kolom metadata; "{}" bila tidak ada request.
func JSON(ctx context.Context) string {
	m, _ := ctx.Value(key{}).(meta)
	raw, _ := json.Marshal(m)
	return string(raw)
}
