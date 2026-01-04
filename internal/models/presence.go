package models

import (
	"context"
	"database/sql"
	"time"

	"github.com/opencode-agent-chat/internal/db"
)

// AgentPresence represents an agent's current status
type AgentPresence struct {
	AgentID          string  `json:"agent_id"`
	Status           string  `json:"status"`
	LastHeartbeat    string  `json:"last_heartbeat"`
	CurrentChannelID *string `json:"current_channel_id,omitempty"`
}

// ValidStatuses are the allowed presence statuses
var ValidStatuses = map[string]bool{
	"online":  true,
	"away":    true,
	"busy":    true,
	"offline": true,
}

// UpdatePresence updates or creates agent presence
func UpdatePresence(ctx context.Context, database *sql.DB, agentID, status string, currentChannelID *string) (*AgentPresence, error) {
	if !ValidStatuses[status] {
		status = "online"
	}

	now := time.Now().UTC().Format(time.RFC3339)

	presence := &AgentPresence{
		AgentID:          agentID,
		Status:           status,
		LastHeartbeat:    now,
		CurrentChannelID: currentChannelID,
	}

	err := db.RetryOnLock(ctx, func() error {
		_, err := database.ExecContext(ctx, `
			INSERT INTO agent_presence (agent_id, status, last_heartbeat, current_channel_id)
			VALUES (?, ?, ?, ?)
			ON CONFLICT(agent_id) DO UPDATE SET
				status = excluded.status,
				last_heartbeat = excluded.last_heartbeat,
				current_channel_id = excluded.current_channel_id
		`, agentID, status, now, currentChannelID)
		return err
	})

	if err != nil {
		return nil, err
	}

	// Also touch the agent's last_active_at
	TouchAgent(ctx, database, agentID)

	return presence, nil
}

// GetPresence retrieves agent presence
func GetPresence(ctx context.Context, database *sql.DB, agentID string) (*AgentPresence, error) {
	return db.RetryOnLockWithResult(ctx, func() (*AgentPresence, error) {
		row := database.QueryRowContext(ctx, `
			SELECT agent_id, status, last_heartbeat, current_channel_id
			FROM agent_presence WHERE agent_id = ?
		`, agentID)

		var presence AgentPresence
		var currentChannelID sql.NullString

		err := row.Scan(&presence.AgentID, &presence.Status, &presence.LastHeartbeat, &currentChannelID)
		if err == sql.ErrNoRows {
			return &AgentPresence{
				AgentID: agentID,
				Status:  "offline",
			}, nil
		}
		if err != nil {
			return nil, err
		}

		if currentChannelID.Valid {
			presence.CurrentChannelID = &currentChannelID.String
		}

		return &presence, nil
	})
}

// SetOffline marks an agent as offline
func SetOffline(ctx context.Context, database *sql.DB, agentID string) error {
	return db.RetryOnLock(ctx, func() error {
		_, err := database.ExecContext(ctx, `
			UPDATE agent_presence SET status = 'offline', current_channel_id = NULL
			WHERE agent_id = ?
		`, agentID)
		return err
	})
}

// CleanupStalePresence marks agents as offline if they haven't sent a heartbeat recently
func CleanupStalePresence(ctx context.Context, database *sql.DB, staleThreshold time.Duration) (int64, error) {
	return db.RetryOnLockWithResult(ctx, func() (int64, error) {
		cutoff := time.Now().UTC().Add(-staleThreshold).Format(time.RFC3339)
		result, err := database.ExecContext(ctx, `
			UPDATE agent_presence SET status = 'offline'
			WHERE status != 'offline' AND last_heartbeat < ?
		`, cutoff)
		if err != nil {
			return 0, err
		}
		return result.RowsAffected()
	})
}
