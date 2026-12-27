package store

import (
	"context"
	"crypto/sha256"
)

func (s *PGStore) SaveWSTicket(ctx context.Context, raw string, claims []byte) error {
	digest := sha256.Sum256([]byte(raw))
	_, err := s.Pool.Exec(ctx, `WITH expired AS (DELETE FROM ws_ticket_leases WHERE expires_at <= now())
 INSERT INTO ws_ticket_leases (digest,claims,expires_at) VALUES ($1,$2,now()+interval '30 seconds')`, digest[:], claims)
	return err
}
func (s *PGStore) TakeWSTicket(ctx context.Context, raw string) ([]byte, error) {
	digest := sha256.Sum256([]byte(raw))
	var payload []byte
	err := s.Pool.QueryRow(ctx, `DELETE FROM ws_ticket_leases WHERE digest=$1 AND expires_at>now() RETURNING claims`, digest[:]).Scan(&payload)
	return payload, err
}
