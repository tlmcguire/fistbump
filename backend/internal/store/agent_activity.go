package store

import "context"

const agentActivityLimit = 150

type AgentActivity struct {
	ConnectionID   int64  `json:"connection_id"`
	ConnectionName string `json:"connection_name"`
	Action         string `json:"action"`
	Outcome        string `json:"outcome"`
	TargetID       *int64 `json:"target_id,omitempty"`
	OccurredAt     string `json:"occurred_at"`
}

func (s *Store) RecordAgentActivity(ctx context.Context, activity AgentActivity) error {
	return s.WithTx(ctx, func(tx *Store) error {
		_, err := tx.db.ExecContext(ctx, `INSERT INTO agent_activity
			(connection_id, connection_name, action, outcome, target_id, occurred_at) VALUES (?, ?, ?, ?, ?, ?)`,
			activity.ConnectionID, activity.ConnectionName, activity.Action, activity.Outcome, activity.TargetID, now())
		if err != nil {
			return mapErr(err)
		}
		_, err = tx.db.ExecContext(ctx, `DELETE FROM agent_activity WHERE id < (
			SELECT id FROM agent_activity ORDER BY id DESC LIMIT 1 OFFSET ?)`, agentActivityLimit-1)
		return mapErr(err)
	})
}

func (s *Store) AgentActivity(ctx context.Context) ([]AgentActivity, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT connection_id, connection_name, action, outcome, target_id, occurred_at
		FROM agent_activity ORDER BY id DESC LIMIT ?`, agentActivityLimit)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []AgentActivity{}
	for rows.Next() {
		var row AgentActivity
		if err := rows.Scan(&row.ConnectionID, &row.ConnectionName, &row.Action, &row.Outcome, &row.TargetID, &row.OccurredAt); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, row)
	}
	return out, mapErr(rows.Err())
}
