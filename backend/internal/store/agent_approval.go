package store

import (
	"context"
	"encoding/json"
	"errors"
)

const maxPendingApprovals = 20
const maxInboxApprovals = 50

var ErrApprovalLimit = errors.New("agent approval inbox is full")

type AgentApproval struct {
	ID          int64  `json:"approval_id"`
	Action      string `json:"action"`
	Decision    string `json:"decision"`
	ExpiresAt   string `json:"expires_at"`
	CatalogID   int64  `json:"catalog_id,omitempty"`
	JobID       int64  `json:"job_id,omitempty"`
	RelayStatus string `json:"relay_status,omitempty"`
	RelayID     string `json:"relay_id,omitempty"`
}

type PendingApproval struct {
	AgentApproval
	ConnectionName string         `json:"connection_name"`
	Listing        CatalogListing `json:"listing"`
	Deletion       *AgentDeletion `json:"deletion,omitempty"`
}

// AgentDeletion captures precisely what the desktop inbox is being asked to remove.
type AgentDeletion struct {
	Jobs        []JobDeletionPreview `json:"jobs,omitempty"`
	Application *JobDeletionPreview  `json:"application,omitempty"`
}

type ApprovalPayload struct {
	CatalogListing
	Deletion *AgentDeletion `json:"deletion,omitempty"`
}

const approvalColumns = `id, action, CASE WHEN decision = 'pending' AND
	expires_at <= strftime('%Y-%m-%dT%H:%M:%SZ', 'now') THEN 'expired' ELSE decision END,
	expires_at, catalog_id, job_id, relay_status, relay_id`

func scanApproval(row scanner) (AgentApproval, error) {
	var a AgentApproval
	err := row.Scan(&a.ID, &a.Action, &a.Decision, &a.ExpiresAt, &a.CatalogID, &a.JobID, &a.RelayStatus, &a.RelayID)
	return a, mapErr(err)
}

// ProposeAgentApproval returns the same request for identical retries within its review window.
func (s *Store) ProposeAgentApproval(ctx context.Context, connection int64, action string, listing CatalogListing) (AgentApproval, error) {
	return s.proposeAgentApproval(ctx, connection, action, ApprovalPayload{CatalogListing: listing})
}

func (s *Store) ProposeAgentDeletion(ctx context.Context, connection int64, deletion AgentDeletion) (AgentApproval, error) {
	return s.proposeAgentApproval(ctx, connection, "delete_records", ApprovalPayload{Deletion: &deletion})
}

func (s *Store) proposeAgentApproval(ctx context.Context, connection int64, action string, details ApprovalPayload) (AgentApproval, error) {
	payload, err := json.Marshal(details)
	if err != nil {
		return AgentApproval{}, err
	}
	var out AgentApproval
	err = s.WithTx(ctx, func(tx *Store) error {
		// Take the write lock before checking for retries or limits. Retain recent decisions for
		// status lookups, including expired requests, and keep older private payloads off disk.
		if _, err := tx.db.ExecContext(ctx, `DELETE FROM agent_approvals
			WHERE expires_at <= strftime('%Y-%m-%dT%H:%M:%SZ', 'now', '-7 days')`); err != nil {
			return mapErr(err)
		}
		out, err = scanApproval(tx.db.QueryRowContext(ctx, `SELECT `+approvalColumns+` FROM agent_approvals
			WHERE connection_id = ? AND action = ? AND payload = ?
			AND expires_at > strftime('%Y-%m-%dT%H:%M:%SZ', 'now') ORDER BY id DESC LIMIT 1`,
			connection, action, string(payload)))
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		out, err = scanApproval(tx.db.QueryRowContext(ctx, `INSERT INTO agent_approvals (connection_id, action, payload)
			SELECT id, ?, ? FROM agent_connections WHERE id = ? AND mode IN ('review', 'automate')
			AND (? <> 'delete_records' OR workflow_access = 1)
			AND (SELECT count(*) FROM agent_approvals WHERE connection_id = ? AND (decision = 'pending' OR (decision = 'approved' AND action IN ('share_listing', 'share_board') AND relay_status = ''))
				AND expires_at > strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) < ?
			AND (SELECT count(*) FROM agent_approvals WHERE (decision = 'pending' OR (decision = 'approved' AND action IN ('share_listing', 'share_board') AND relay_status = ''))
				AND expires_at > strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) < ?
			RETURNING `+approvalColumns, action, string(payload), connection, action, connection, maxPendingApprovals, maxInboxApprovals))
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		var exists int
		err := tx.db.QueryRowContext(ctx, `SELECT 1 FROM agent_connections WHERE id = ?`, connection).Scan(&exists)
		if err != nil {
			return mapErr(err)
		}
		return ErrApprovalLimit
	})
	return out, err
}

func (s *Store) AgentApprovalStatus(ctx context.Context, connection, id int64) (AgentApproval, error) {
	return scanApproval(s.db.QueryRowContext(ctx, `SELECT `+approvalColumns+` FROM agent_approvals
		WHERE connection_id = ? AND id = ?`, connection, id))
}

func (s *Store) PendingAgentApprovals(ctx context.Context) ([]PendingApproval, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT a.id, a.action, a.decision, a.expires_at, c.name, a.payload
		FROM agent_approvals a JOIN agent_connections c ON c.id = a.connection_id
		WHERE (a.decision = 'pending' OR (a.decision = 'approved' AND a.action IN ('share_listing', 'share_board') AND a.relay_status = ''))
		AND a.expires_at > strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
		ORDER BY a.id`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []PendingApproval{}
	for rows.Next() {
		var a PendingApproval
		var payload string
		if err := rows.Scan(&a.ID, &a.Action, &a.Decision, &a.ExpiresAt, &a.ConnectionName, &payload); err != nil {
			return nil, mapErr(err)
		}
		var details ApprovalPayload
		if err := json.Unmarshal([]byte(payload), &details); err != nil {
			return nil, err
		}
		a.Listing, a.Deletion = details.CatalogListing, details.Deletion
		out = append(out, a)
	}
	return out, mapErr(rows.Err())
}

// DecideAgentApproval claims a pending request and applies its exact payload within the same transaction.
// Failure rolls both changes back. A repeated decision cannot execute the action again.
func (s *Store) DecideAgentApproval(ctx context.Context, id int64, approve bool,
	apply func(*Store, string, ApprovalPayload) (int64, int64, error)) (AgentApproval, error) {
	var out AgentApproval
	err := s.WithTx(ctx, func(tx *Store) error {
		decision := "declined"
		if approve {
			decision = "approved"
		}
		var action, payload string
		err := tx.db.QueryRowContext(ctx, `UPDATE agent_approvals SET decision = ?
			WHERE id = ? AND decision = 'pending' AND expires_at > strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
			RETURNING action, payload`, decision, id).Scan(&action, &payload)
		if err != nil {
			return mapErr(err)
		}
		var catalogID, jobID int64
		if approve {
			var details ApprovalPayload
			if err := json.Unmarshal([]byte(payload), &details); err != nil {
				return err
			}
			catalogID, jobID, err = apply(tx, action, details)
			if err != nil {
				return err
			}
		}
		out, err = scanApproval(tx.db.QueryRowContext(ctx, `UPDATE agent_approvals
			SET catalog_id = ?, job_id = ? WHERE id = ? RETURNING `+approvalColumns, catalogID, jobID, id))
		return err
	})
	return out, err
}

// ApprovedCommunityListing returns the exact public payload approved in the desktop inbox.
func (s *Store) ApprovedCommunityListing(ctx context.Context, id int64) (CatalogListing, error) {
	var payload string
	var listing CatalogListing
	err := s.db.QueryRowContext(ctx, `SELECT payload FROM agent_approvals
		WHERE id = ? AND action IN ('share_listing', 'share_board') AND decision = 'approved' AND relay_status = ''
		AND expires_at > strftime('%Y-%m-%dT%H:%M:%SZ', 'now')`, id).Scan(&payload)
	if err != nil {
		return listing, mapErr(err)
	}
	err = json.Unmarshal([]byte(payload), &listing)
	return listing, err
}

func (s *Store) RecordCommunityReceipt(ctx context.Context, id int64, status, relayID string) (AgentApproval, error) {
	return scanApproval(s.db.QueryRowContext(ctx, `UPDATE agent_approvals SET relay_status = ?, relay_id = ?
		WHERE id = ? AND decision = 'approved' AND relay_status = ''
		AND ((action = 'share_listing' AND instr(?, ':') = 0) OR
			(action = 'share_board' AND ? = json_extract(payload, '$.source') || ':' || json_extract(payload, '$.board')))
		RETURNING `+approvalColumns, status, relayID, id, relayID, relayID))
}
