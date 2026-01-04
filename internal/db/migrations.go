package db

import (
	"context"
	"database/sql"
	"fmt"
)

// Schema is the complete database schema
const Schema = `
-- Agents table (auto-register on connect)
CREATE TABLE IF NOT EXISTS agents (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    program TEXT NOT NULL,
    model TEXT NOT NULL,
    task_description TEXT DEFAULT '',
    created_at TEXT NOT NULL,
    last_active_at TEXT NOT NULL
);

-- Agent presence (heartbeat-based status)
CREATE TABLE IF NOT EXISTS agent_presence (
    agent_id TEXT PRIMARY KEY REFERENCES agents(id) ON DELETE CASCADE,
    status TEXT NOT NULL DEFAULT 'online',
    last_heartbeat TEXT NOT NULL,
    current_channel_id TEXT,
    FOREIGN KEY (current_channel_id) REFERENCES channels(id) ON DELETE SET NULL
);

-- Channels (Slack-like workspaces)
CREATE TABLE IF NOT EXISTS channels (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    description TEXT DEFAULT '',
    is_private INTEGER DEFAULT 0,
    created_by TEXT NOT NULL,
    created_at TEXT NOT NULL,
    archived_at TEXT,
    FOREIGN KEY (created_by) REFERENCES agents(id)
);

-- Channel membership (for private channels and tracking)
CREATE TABLE IF NOT EXISTS channel_members (
    channel_id TEXT NOT NULL,
    agent_id TEXT NOT NULL,
    joined_at TEXT NOT NULL,
    role TEXT DEFAULT 'member',
    PRIMARY KEY (channel_id, agent_id),
    FOREIGN KEY (channel_id) REFERENCES channels(id) ON DELETE CASCADE,
    FOREIGN KEY (agent_id) REFERENCES agents(id) ON DELETE CASCADE
);

-- Messages
CREATE TABLE IF NOT EXISTS messages (
    id TEXT PRIMARY KEY,
    channel_id TEXT NOT NULL,
    thread_id TEXT,
    sender_id TEXT NOT NULL,
    content TEXT NOT NULL,
    importance TEXT DEFAULT 'normal',
    created_at TEXT NOT NULL,
    updated_at TEXT,
    deleted_at TEXT,
    FOREIGN KEY (channel_id) REFERENCES channels(id) ON DELETE CASCADE,
    FOREIGN KEY (sender_id) REFERENCES agents(id),
    FOREIGN KEY (thread_id) REFERENCES messages(id)
);

-- Message read tracking
CREATE TABLE IF NOT EXISTS message_reads (
    message_id TEXT NOT NULL,
    agent_id TEXT NOT NULL,
    read_at TEXT NOT NULL,
    PRIMARY KEY (message_id, agent_id),
    FOREIGN KEY (message_id) REFERENCES messages(id) ON DELETE CASCADE,
    FOREIGN KEY (agent_id) REFERENCES agents(id) ON DELETE CASCADE
);

-- File attachments
CREATE TABLE IF NOT EXISTS attachments (
    id TEXT PRIMARY KEY,
    message_id TEXT NOT NULL,
    filename TEXT NOT NULL,
    mime_type TEXT NOT NULL,
    size_bytes INTEGER NOT NULL,
    storage_path TEXT NOT NULL,
    created_at TEXT NOT NULL,
    FOREIGN KEY (message_id) REFERENCES messages(id) ON DELETE CASCADE
);

-- Performance indexes
CREATE INDEX IF NOT EXISTS idx_messages_channel_created ON messages(channel_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_messages_thread ON messages(thread_id) WHERE thread_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_messages_sender ON messages(sender_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_agent_presence_status ON agent_presence(status, last_heartbeat);
CREATE INDEX IF NOT EXISTS idx_attachments_message ON attachments(message_id);
CREATE INDEX IF NOT EXISTS idx_channel_members_agent ON channel_members(agent_id);

-- Full-text search virtual table
CREATE VIRTUAL TABLE IF NOT EXISTS fts_messages USING fts5(
    message_id UNINDEXED,
    channel_name,
    sender_name,
    content,
    tokenize='porter unicode61'
);
`

// FTSTriggers are created separately since they reference multiple tables
const FTSTriggers = `
-- FTS insert trigger
CREATE TRIGGER IF NOT EXISTS fts_messages_ai AFTER INSERT ON messages
WHEN NEW.deleted_at IS NULL
BEGIN
    INSERT INTO fts_messages(message_id, channel_name, sender_name, content)
    SELECT NEW.id, c.name, a.name, NEW.content
    FROM channels c, agents a
    WHERE c.id = NEW.channel_id AND a.id = NEW.sender_id;
END;

-- FTS delete trigger
CREATE TRIGGER IF NOT EXISTS fts_messages_ad AFTER DELETE ON messages BEGIN
    DELETE FROM fts_messages WHERE message_id = OLD.id;
END;

-- FTS update trigger
CREATE TRIGGER IF NOT EXISTS fts_messages_au AFTER UPDATE ON messages BEGIN
    DELETE FROM fts_messages WHERE message_id = OLD.id;
    INSERT INTO fts_messages(message_id, channel_name, sender_name, content)
    SELECT NEW.id, c.name, a.name, NEW.content
    FROM channels c, agents a
    WHERE c.id = NEW.channel_id AND a.id = NEW.sender_id
    AND NEW.deleted_at IS NULL;
END;
`

// Migrate runs database migrations
func Migrate(ctx context.Context, db *sql.DB) error {
	// Run main schema
	if _, err := db.ExecContext(ctx, Schema); err != nil {
		return fmt.Errorf("executing schema: %w", err)
	}

	// Run FTS triggers separately (they may fail on subsequent runs due to "already exists")
	// We ignore errors here since SQLite doesn't have CREATE OR REPLACE for triggers
	db.ExecContext(ctx, FTSTriggers)

	// Create default #general channel if it doesn't exist
	_, err := db.ExecContext(ctx, `
		INSERT OR IGNORE INTO channels (id, name, description, is_private, created_by, created_at)
		VALUES ('default-general', '#general', 'General discussion channel', 0, 'system', datetime('now'))
	`)
	if err != nil {
		return fmt.Errorf("creating default channel: %w", err)
	}

	// Create system agent if it doesn't exist
	_, err = db.ExecContext(ctx, `
		INSERT OR IGNORE INTO agents (id, name, program, model, task_description, created_at, last_active_at)
		VALUES ('system', 'system', 'system', 'system', 'System agent', datetime('now'), datetime('now'))
	`)
	if err != nil {
		return fmt.Errorf("creating system agent: %w", err)
	}

	return nil
}
