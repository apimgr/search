package database

import (
	"context"
	"testing"
	"time"
)

func TestConsumeTokenViewNonceIsOneUseAndCleanupExpiresRows(t *testing.T) {
	db := newInMemoryDB(t)
	if _, err := db.Exec(context.Background(), `CREATE TABLE token_view_nonces (nonce TEXT PRIMARY KEY, expires_at INTEGER NOT NULL)`); err != nil {
		t.Fatalf("create nonce table: %v", err)
	}

	expires := time.Now().UTC().Add(-time.Minute).Unix()
	consumed, err := db.ConsumeTokenViewNonce(context.Background(), "fixture-nonce", expires)
	if err != nil || !consumed {
		t.Fatalf("first nonce consumption = %v, %v; want true, nil", consumed, err)
	}
	consumed, err = db.ConsumeTokenViewNonce(context.Background(), "fixture-nonce", expires)
	if err != nil || consumed {
		t.Fatalf("replayed nonce consumption = %v, %v; want false, nil", consumed, err)
	}

	removed, err := db.CleanupExpiredTokenViewNonces(context.Background(), time.Now().UTC())
	if err != nil || removed != 1 {
		t.Fatalf("expired nonce cleanup = %d, %v; want 1, nil", removed, err)
	}
}
