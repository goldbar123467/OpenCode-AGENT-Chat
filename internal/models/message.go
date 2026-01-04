package models

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"
	"github.com/opencode-agent-chat/internal/db"
)

// Message represents a chat message
type Message struct {
	ID         string     `json:"id"`
	ChannelID  string     `json:"channel_id"`
	ThreadID   *string    `json:"thread_id,omitempty"`
	SenderID   string     `json:"sender_id"`
	SenderName string     `json:"sender_name,omitempty"`
	Content    string     `json:"content"`
	Importance string     `json:"importance"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  *time.Time `json:"updated_at,omitempty"`
	DeletedAt  *time.Time `json:"deleted_at,omitempty"`
	ReplyCount int        `json:"reply_count,omitempty"`
}

// ValidImportance levels
var ValidImportance = map[string]bool{
	"low":    true,
	"normal": true,
	"high":   true,
	"urgent": true,
}

// CreateMessage creates a new message
func CreateMessage(ctx context.Context, database *sql.DB, channelID, senderID, content string, threadID *string, importance string) (*Message, error) {
	if !ValidImportance[importance] {
		importance = "normal"
	}

	now := time.Now().UTC()
	id := uuid.New().String()

	msg := &Message{
		ID:         id,
		ChannelID:  channelID,
		ThreadID:   threadID,
		SenderID:   senderID,
		Content:    content,
		Importance: importance,
		CreatedAt:  now,
	}

	err := db.RetryOnLock(ctx, func() error {
		_, err := database.ExecContext(ctx, `
			INSERT INTO messages (id, channel_id, thread_id, sender_id, content, importance, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)
		`, msg.ID, msg.ChannelID, msg.ThreadID, msg.SenderID, msg.Content, msg.Importance,
			msg.CreatedAt.Format(time.RFC3339))
		return err
	})

	if err != nil {
		return nil, err
	}

	// Touch agent's last_active_at
	TouchAgent(ctx, database, senderID)

	return msg, nil
}

// GetMessage retrieves a message by ID
func GetMessage(ctx context.Context, database *sql.DB, id string) (*Message, error) {
	return db.RetryOnLockWithResult(ctx, func() (*Message, error) {
		row := database.QueryRowContext(ctx, `
			SELECT m.id, m.channel_id, m.thread_id, m.sender_id, a.name, m.content, m.importance,
			       m.created_at, m.updated_at, m.deleted_at,
			       (SELECT COUNT(*) FROM messages WHERE thread_id = m.id) as reply_count
			FROM messages m
			JOIN agents a ON m.sender_id = a.id
			WHERE m.id = ?
		`, id)

		return scanMessage(row)
	})
}

// ListMessages lists messages in a channel with pagination
func ListMessages(ctx context.Context, database *sql.DB, channelID string, threadID *string, limit int, before string) ([]Message, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}

	return db.RetryOnLockWithResult(ctx, func() ([]Message, error) {
		query := `
			SELECT m.id, m.channel_id, m.thread_id, m.sender_id, a.name, m.content, m.importance,
			       m.created_at, m.updated_at, m.deleted_at,
			       (SELECT COUNT(*) FROM messages WHERE thread_id = m.id) as reply_count
			FROM messages m
			JOIN agents a ON m.sender_id = a.id
			WHERE m.channel_id = ? AND m.deleted_at IS NULL
		`

		args := []any{channelID}

		if threadID != nil {
			query += " AND m.thread_id = ?"
			args = append(args, *threadID)
		} else {
			query += " AND m.thread_id IS NULL"
		}

		if before != "" {
			query += " AND m.created_at < ?"
			args = append(args, before)
		}

		query += " ORDER BY m.created_at DESC LIMIT ?"
		args = append(args, limit)

		rows, err := database.QueryContext(ctx, query, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()

		var messages []Message
		for rows.Next() {
			msg, err := scanMessageRow(rows)
			if err != nil {
				return nil, err
			}
			messages = append(messages, *msg)
		}

		return messages, nil
	})
}

// EditMessage updates a message's content
func EditMessage(ctx context.Context, database *sql.DB, messageID, content, editorID string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	return db.RetryOnLock(ctx, func() error {
		result, err := database.ExecContext(ctx, `
			UPDATE messages SET content = ?, updated_at = ?
			WHERE id = ? AND sender_id = ? AND deleted_at IS NULL
		`, content, now, messageID, editorID)
		if err != nil {
			return err
		}
		rows, _ := result.RowsAffected()
		if rows == 0 {
			return sql.ErrNoRows
		}
		return nil
	})
}

// DeleteMessage soft-deletes a message
func DeleteMessage(ctx context.Context, database *sql.DB, messageID, deleterID string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	return db.RetryOnLock(ctx, func() error {
		result, err := database.ExecContext(ctx, `
			UPDATE messages SET deleted_at = ?
			WHERE id = ? AND sender_id = ? AND deleted_at IS NULL
		`, now, messageID, deleterID)
		if err != nil {
			return err
		}
		rows, _ := result.RowsAffected()
		if rows == 0 {
			return sql.ErrNoRows
		}
		return nil
	})
}

// MarkRead marks messages as read by an agent
func MarkRead(ctx context.Context, database *sql.DB, agentID string, messageIDs []string) error {
	if len(messageIDs) == 0 {
		return nil
	}

	now := time.Now().UTC().Format(time.RFC3339)
	return db.Tx(ctx, database, func(tx *sql.Tx) error {
		for _, msgID := range messageIDs {
			_, err := tx.ExecContext(ctx, `
				INSERT OR IGNORE INTO message_reads (message_id, agent_id, read_at)
				VALUES (?, ?, ?)
			`, msgID, agentID, now)
			if err != nil {
				return err
			}
		}
		return nil
	})
}

// SearchMessages searches messages using FTS5
func SearchMessages(ctx context.Context, database *sql.DB, query string, channelID string, limit int) ([]Message, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	return db.RetryOnLockWithResult(ctx, func() ([]Message, error) {
		sqlQuery := `
			SELECT m.id, m.channel_id, m.thread_id, m.sender_id, a.name, m.content, m.importance,
			       m.created_at, m.updated_at, m.deleted_at,
			       (SELECT COUNT(*) FROM messages WHERE thread_id = m.id) as reply_count
			FROM messages m
			JOIN agents a ON m.sender_id = a.id
			JOIN fts_messages fts ON m.id = fts.message_id
			WHERE fts_messages MATCH ? AND m.deleted_at IS NULL
		`
		args := []any{query}

		if channelID != "" {
			sqlQuery += " AND m.channel_id = ?"
			args = append(args, channelID)
		}

		sqlQuery += " ORDER BY rank LIMIT ?"
		args = append(args, limit)

		rows, err := database.QueryContext(ctx, sqlQuery, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()

		var messages []Message
		for rows.Next() {
			msg, err := scanMessageRow(rows)
			if err != nil {
				return nil, err
			}
			messages = append(messages, *msg)
		}

		return messages, nil
	})
}

// GetUnreadCount returns unread message count for an agent
func GetUnreadCount(ctx context.Context, database *sql.DB, agentID, channelID string) (int, error) {
	return db.RetryOnLockWithResult(ctx, func() (int, error) {
		query := `
			SELECT COUNT(*)
			FROM messages m
			LEFT JOIN message_reads mr ON m.id = mr.message_id AND mr.agent_id = ?
			WHERE m.deleted_at IS NULL AND mr.message_id IS NULL
		`
		args := []any{agentID}

		if channelID != "" {
			query += " AND m.channel_id = ?"
			args = append(args, channelID)
		}

		var count int
		err := database.QueryRowContext(ctx, query, args...).Scan(&count)
		return count, err
	})
}

// ListThreads lists top-level messages with replies in a channel
func ListThreads(ctx context.Context, database *sql.DB, channelID string, limit int) ([]Message, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}

	return db.RetryOnLockWithResult(ctx, func() ([]Message, error) {
		rows, err := database.QueryContext(ctx, `
			SELECT m.id, m.channel_id, m.thread_id, m.sender_id, a.name, m.content, m.importance,
			       m.created_at, m.updated_at, m.deleted_at,
			       (SELECT COUNT(*) FROM messages WHERE thread_id = m.id) as reply_count
			FROM messages m
			JOIN agents a ON m.sender_id = a.id
			WHERE m.channel_id = ? AND m.thread_id IS NULL AND m.deleted_at IS NULL
			  AND EXISTS (SELECT 1 FROM messages r WHERE r.thread_id = m.id)
			ORDER BY (SELECT MAX(created_at) FROM messages r WHERE r.thread_id = m.id) DESC
			LIMIT ?
		`, channelID, limit)
		if err != nil {
			return nil, err
		}
		defer rows.Close()

		var messages []Message
		for rows.Next() {
			msg, err := scanMessageRow(rows)
			if err != nil {
				return nil, err
			}
			messages = append(messages, *msg)
		}

		return messages, nil
	})
}

// GetThread retrieves a thread root message with its replies
func GetThread(ctx context.Context, database *sql.DB, threadID string, limit int) ([]Message, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}

	return db.RetryOnLockWithResult(ctx, func() ([]Message, error) {
		// Get thread root and replies
		rows, err := database.QueryContext(ctx, `
			SELECT m.id, m.channel_id, m.thread_id, m.sender_id, a.name, m.content, m.importance,
			       m.created_at, m.updated_at, m.deleted_at,
			       (SELECT COUNT(*) FROM messages WHERE thread_id = m.id) as reply_count
			FROM messages m
			JOIN agents a ON m.sender_id = a.id
			WHERE (m.id = ? OR m.thread_id = ?) AND m.deleted_at IS NULL
			ORDER BY m.created_at ASC
			LIMIT ?
		`, threadID, threadID, limit)
		if err != nil {
			return nil, err
		}
		defer rows.Close()

		var messages []Message
		for rows.Next() {
			msg, err := scanMessageRow(rows)
			if err != nil {
				return nil, err
			}
			messages = append(messages, *msg)
		}

		return messages, nil
	})
}

// Helper to scan a single message row
func scanMessage(row *sql.Row) (*Message, error) {
	var msg Message
	var threadID, updatedAt, deletedAt sql.NullString
	var createdAt string

	err := row.Scan(&msg.ID, &msg.ChannelID, &threadID, &msg.SenderID, &msg.SenderName,
		&msg.Content, &msg.Importance, &createdAt, &updatedAt, &deletedAt, &msg.ReplyCount)
	if err != nil {
		return nil, err
	}

	msg.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	if threadID.Valid {
		msg.ThreadID = &threadID.String
	}
	if updatedAt.Valid {
		t, _ := time.Parse(time.RFC3339, updatedAt.String)
		msg.UpdatedAt = &t
	}
	if deletedAt.Valid {
		t, _ := time.Parse(time.RFC3339, deletedAt.String)
		msg.DeletedAt = &t
	}

	return &msg, nil
}

// Helper to scan message from rows
func scanMessageRow(rows *sql.Rows) (*Message, error) {
	var msg Message
	var threadID, updatedAt, deletedAt sql.NullString
	var createdAt string

	err := rows.Scan(&msg.ID, &msg.ChannelID, &threadID, &msg.SenderID, &msg.SenderName,
		&msg.Content, &msg.Importance, &createdAt, &updatedAt, &deletedAt, &msg.ReplyCount)
	if err != nil {
		return nil, err
	}

	msg.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	if threadID.Valid {
		msg.ThreadID = &threadID.String
	}
	if updatedAt.Valid {
		t, _ := time.Parse(time.RFC3339, updatedAt.String)
		msg.UpdatedAt = &t
	}
	if deletedAt.Valid {
		t, _ := time.Parse(time.RFC3339, deletedAt.String)
		msg.DeletedAt = &t
	}

	return &msg, nil
}
