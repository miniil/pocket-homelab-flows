package store

import (
	"context"
	"encoding/json"
	"fmt"
)

const MaxFlowMemorySize = 64 << 10

// WithFlowMemory reads and updates a flow's persistent memory
// inside a transaction.
func (s *Store) WithFlowMemory(
	ctx context.Context,
	uid, flowID int64,
	update func(map[string]any) (map[string]any, error),
) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var raw string

	err = tx.QueryRowContext(ctx,
		`SELECT memory FROM flows
         WHERE id = ? AND user_id = ?`,
		flowID, uid,
	).Scan(&raw)

	if err != nil {
		return notFound(err)
	}

	var memory map[string]any

	if err := json.Unmarshal([]byte(raw), &memory); err != nil {
		return err
	}

	if memory == nil {
		memory = map[string]any{}
	}

	updated, err := update(memory)
	if err != nil {
		return err
	}

	data, err := json.Marshal(updated)
	if err != nil {
		return err
	}

	if len(data) > MaxFlowMemorySize {
		return fmt.Errorf("workflow memory exceeds 64 KiB")
	}

	_, err = tx.ExecContext(ctx,
		`UPDATE flows SET memory = ?
         WHERE id = ? AND user_id = ?`,
		string(data), flowID, uid,
	)

	if err != nil {
		return err
	}

	return tx.Commit()
}
