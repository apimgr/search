package database

import (
	"context"
	"fmt"
	"time"
)

// ConsumeTokenViewNonce atomically reserves a signed token-view nonce.
func (db *DB) ConsumeTokenViewNonce(ctx context.Context, nonce string, expiresAt int64) (bool, error) {
	if nonce == "" || expiresAt <= 0 {
		return false, fmt.Errorf("token-view nonce and expiry are required")
	}
	query := `INSERT INTO ` + ServerTableName(db, "token_view_nonces") + ` (nonce, expires_at) VALUES (?, ?) ON CONFLICT(nonce) DO NOTHING`
	result, err := db.ExecWithTimeout(ctx, TimeoutWrite, query, nonce, expiresAt)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows == 1, err
}

// CleanupExpiredTokenViewNonces removes consumed one-use token-view nonces.
func (db *DB) CleanupExpiredTokenViewNonces(ctx context.Context, now time.Time) (int64, error) {
	result, err := db.ExecWithTimeout(ctx, TimeoutWrite, `DELETE FROM `+ServerTableName(db, "token_view_nonces")+` WHERE expires_at <= ?`, now.UTC().Unix())
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
