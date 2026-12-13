package sqlite

import (
	"context"
	"encoding/json"

	"github.com/chenhg5/agent2human/internal/domain"
)

func scanReview(row interface{ Scan(...any) error }) (domain.ReviewState, error) {
	var state domain.ReviewState
	var data []byte
	if err := row.Scan(&data); err != nil {
		return state, err
	}
	err := json.Unmarshal(data, &state)
	state.Settings = state.Settings.WithCoverageDefaults()
	return state, err
}

func (s *Store) LoadReview(ctx context.Context, full bool) (domain.ReviewState, error) {
	query := `SELECT json_remove(data, '$.ratings', '$.proposals') FROM review_state WHERE id=1`
	if full {
		query = `SELECT data FROM review_state WHERE id=1`
	}
	return scanReview(s.DB.QueryRowContext(ctx, query))
}

// CommitReview serializes review updates and makes any approval decision and
// correction records part of the same commit.
func (s *Store) CommitReview(ctx context.Context, approval *domain.Approval, corrections []domain.VoiceCorrection, mutate func(*domain.ReviewState) error) (bool, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if approval != nil {
		if ok, err := writeApprovalDecision(ctx, tx, approval); err != nil || !ok {
			return ok, err
		}
	} else if mutate != nil {
		// Acquire the writer lock before reading the state used by the callback.
		if _, err := tx.ExecContext(ctx, `UPDATE review_state SET data=data WHERE id=1`); err != nil {
			return false, err
		}
	}
	if mutate != nil {
		state, err := scanReview(tx.QueryRowContext(ctx, `SELECT data FROM review_state WHERE id=1`))
		if err != nil {
			return false, err
		}
		if err := mutate(&state); err != nil {
			return false, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE review_state SET data=? WHERE id=1`, jsonStr(state)); err != nil {
			return false, err
		}
	}
	for _, v := range corrections {
		if _, err := insertVoiceCorrection(ctx, tx, v); err != nil {
			return false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}
