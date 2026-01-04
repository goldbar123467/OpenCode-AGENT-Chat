package models

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"
	"github.com/opencode-agent-chat/internal/db"
)

// Channel represents a chat channel
type Channel struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	IsPrivate   bool       `json:"is_private"`
	CreatedBy   string     `json:"created_by"`
	CreatedAt   time.Time  `json:"created_at"`
	ArchivedAt  *time.Time `json:"archived_at,omitempty"`
	MemberCount int        `json:"member_count,omitempty"`
}

// ChannelMember represents a channel membership
type ChannelMember struct {
	ChannelID string    `json:"channel_id"`
	AgentID   string    `json:"agent_id"`
	JoinedAt  time.Time `json:"joined_at"`
	Role      string    `json:"role"`
}

// CreateChannel creates a new channel
func CreateChannel(ctx context.Context, database *sql.DB, name, description, creatorID string, isPrivate bool) (*Channel, error) {
	now := time.Now().UTC()
	id := uuid.New().String()

	channel := &Channel{
		ID:          id,
		Name:        name,
		Description: description,
		IsPrivate:   isPrivate,
		CreatedBy:   creatorID,
		CreatedAt:   now,
	}

	err := db.Tx(ctx, database, func(tx *sql.Tx) error {
		// Create channel
		_, err := tx.ExecContext(ctx, `
			INSERT INTO channels (id, name, description, is_private, created_by, created_at)
			VALUES (?, ?, ?, ?, ?, ?)
		`, channel.ID, channel.Name, channel.Description, boolToInt(channel.IsPrivate),
			channel.CreatedBy, channel.CreatedAt.Format(time.RFC3339))
		if err != nil {
			return err
		}

		// Add creator as member with owner role
		_, err = tx.ExecContext(ctx, `
			INSERT INTO channel_members (channel_id, agent_id, joined_at, role)
			VALUES (?, ?, ?, 'owner')
		`, channel.ID, creatorID, now.Format(time.RFC3339))
		return err
	})

	if err != nil {
		return nil, err
	}

	return channel, nil
}

// GetChannel retrieves a channel by ID
func GetChannel(ctx context.Context, database *sql.DB, id string) (*Channel, error) {
	return db.RetryOnLockWithResult(ctx, func() (*Channel, error) {
		row := database.QueryRowContext(ctx, `
			SELECT c.id, c.name, c.description, c.is_private, c.created_by, c.created_at, c.archived_at,
			       (SELECT COUNT(*) FROM channel_members WHERE channel_id = c.id) as member_count
			FROM channels c WHERE c.id = ?
		`, id)

		var channel Channel
		var createdAt string
		var archivedAt sql.NullString
		var isPrivate int

		err := row.Scan(&channel.ID, &channel.Name, &channel.Description, &isPrivate,
			&channel.CreatedBy, &createdAt, &archivedAt, &channel.MemberCount)
		if err != nil {
			return nil, err
		}

		channel.IsPrivate = isPrivate != 0
		channel.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
		if archivedAt.Valid {
			t, _ := time.Parse(time.RFC3339, archivedAt.String)
			channel.ArchivedAt = &t
		}

		return &channel, nil
	})
}

// ListChannels lists all channels
func ListChannels(ctx context.Context, database *sql.DB, includeArchived bool, agentID string) ([]Channel, error) {
	return db.RetryOnLockWithResult(ctx, func() ([]Channel, error) {
		query := `
			SELECT c.id, c.name, c.description, c.is_private, c.created_by, c.created_at, c.archived_at,
			       (SELECT COUNT(*) FROM channel_members WHERE channel_id = c.id) as member_count
			FROM channels c
			WHERE (c.is_private = 0 OR EXISTS (SELECT 1 FROM channel_members cm WHERE cm.channel_id = c.id AND cm.agent_id = ?))
		`
		if !includeArchived {
			query += " AND c.archived_at IS NULL"
		}
		query += " ORDER BY c.name"

		rows, err := database.QueryContext(ctx, query, agentID)
		if err != nil {
			return nil, err
		}
		defer rows.Close()

		var channels []Channel
		for rows.Next() {
			var channel Channel
			var createdAt string
			var archivedAt sql.NullString
			var isPrivate int

			err := rows.Scan(&channel.ID, &channel.Name, &channel.Description, &isPrivate,
				&channel.CreatedBy, &createdAt, &archivedAt, &channel.MemberCount)
			if err != nil {
				return nil, err
			}

			channel.IsPrivate = isPrivate != 0
			channel.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
			if archivedAt.Valid {
				t, _ := time.Parse(time.RFC3339, archivedAt.String)
				channel.ArchivedAt = &t
			}

			channels = append(channels, channel)
		}

		return channels, nil
	})
}

// JoinChannel adds an agent to a channel
func JoinChannel(ctx context.Context, database *sql.DB, channelID, agentID string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	return db.RetryOnLock(ctx, func() error {
		_, err := database.ExecContext(ctx, `
			INSERT OR IGNORE INTO channel_members (channel_id, agent_id, joined_at, role)
			VALUES (?, ?, ?, 'member')
		`, channelID, agentID, now)
		return err
	})
}

// LeaveChannel removes an agent from a channel
func LeaveChannel(ctx context.Context, database *sql.DB, channelID, agentID string) error {
	return db.RetryOnLock(ctx, func() error {
		_, err := database.ExecContext(ctx, `
			DELETE FROM channel_members WHERE channel_id = ? AND agent_id = ?
		`, channelID, agentID)
		return err
	})
}

// ArchiveChannel soft-deletes a channel
func ArchiveChannel(ctx context.Context, database *sql.DB, channelID string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	return db.RetryOnLock(ctx, func() error {
		_, err := database.ExecContext(ctx, `
			UPDATE channels SET archived_at = ? WHERE id = ?
		`, now, channelID)
		return err
	})
}

// IsMember checks if an agent is a member of a channel
func IsMember(ctx context.Context, database *sql.DB, channelID, agentID string) (bool, error) {
	return db.RetryOnLockWithResult(ctx, func() (bool, error) {
		var count int
		err := database.QueryRowContext(ctx, `
			SELECT COUNT(*) FROM channel_members WHERE channel_id = ? AND agent_id = ?
		`, channelID, agentID).Scan(&count)
		return count > 0, err
	})
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
