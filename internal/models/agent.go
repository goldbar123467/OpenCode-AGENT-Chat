package models

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"
	"github.com/opencode-agent-chat/internal/db"
)

// Agent represents an AI agent in the chat system
type Agent struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	Program         string    `json:"program"`
	Model           string    `json:"model"`
	TaskDescription string    `json:"task_description"`
	CreatedAt       time.Time `json:"created_at"`
	LastActiveAt    time.Time `json:"last_active_at"`
}

// AgentWithPresence includes presence information
type AgentWithPresence struct {
	Agent
	Status           string  `json:"status"`
	LastHeartbeat    string  `json:"last_heartbeat,omitempty"`
	CurrentChannelID *string `json:"current_channel_id,omitempty"`
}

// CreateAgent creates a new agent or updates if name exists (idempotent)
func CreateAgent(ctx context.Context, database *sql.DB, name, program, model, taskDesc string) (*Agent, error) {
	now := time.Now().UTC()
	id := uuid.New().String()

	agent := &Agent{
		ID:              id,
		Name:            name,
		Program:         program,
		Model:           model,
		TaskDescription: taskDesc,
		CreatedAt:       now,
		LastActiveAt:    now,
	}

	err := db.RetryOnLock(ctx, func() error {
		// Try to insert, or update if exists
		_, err := database.ExecContext(ctx, `
			INSERT INTO agents (id, name, program, model, task_description, created_at, last_active_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(name) DO UPDATE SET
				program = excluded.program,
				model = excluded.model,
				task_description = excluded.task_description,
				last_active_at = excluded.last_active_at
		`, agent.ID, agent.Name, agent.Program, agent.Model, agent.TaskDescription,
			agent.CreatedAt.Format(time.RFC3339), agent.LastActiveAt.Format(time.RFC3339))
		return err
	})

	if err != nil {
		return nil, err
	}

	// Fetch the actual record (in case of conflict, id might differ)
	return GetAgentByName(ctx, database, name)
}

// GetAgent retrieves an agent by ID
func GetAgent(ctx context.Context, database *sql.DB, id string) (*Agent, error) {
	return db.RetryOnLockWithResult(ctx, func() (*Agent, error) {
		row := database.QueryRowContext(ctx, `
			SELECT id, name, program, model, task_description, created_at, last_active_at
			FROM agents WHERE id = ?
		`, id)

		var agent Agent
		var createdAt, lastActiveAt string
		err := row.Scan(&agent.ID, &agent.Name, &agent.Program, &agent.Model,
			&agent.TaskDescription, &createdAt, &lastActiveAt)
		if err != nil {
			return nil, err
		}

		agent.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
		agent.LastActiveAt, _ = time.Parse(time.RFC3339, lastActiveAt)
		return &agent, nil
	})
}

// GetAgentByName retrieves an agent by name
func GetAgentByName(ctx context.Context, database *sql.DB, name string) (*Agent, error) {
	return db.RetryOnLockWithResult(ctx, func() (*Agent, error) {
		row := database.QueryRowContext(ctx, `
			SELECT id, name, program, model, task_description, created_at, last_active_at
			FROM agents WHERE name = ?
		`, name)

		var agent Agent
		var createdAt, lastActiveAt string
		err := row.Scan(&agent.ID, &agent.Name, &agent.Program, &agent.Model,
			&agent.TaskDescription, &createdAt, &lastActiveAt)
		if err != nil {
			return nil, err
		}

		agent.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
		agent.LastActiveAt, _ = time.Parse(time.RFC3339, lastActiveAt)
		return &agent, nil
	})
}

// ListAgents lists all agents, optionally filtered by status
func ListAgents(ctx context.Context, database *sql.DB, statusFilter []string) ([]AgentWithPresence, error) {
	return db.RetryOnLockWithResult(ctx, func() ([]AgentWithPresence, error) {
		query := `
			SELECT a.id, a.name, a.program, a.model, a.task_description, a.created_at, a.last_active_at,
			       COALESCE(p.status, 'offline'), p.last_heartbeat, p.current_channel_id
			FROM agents a
			LEFT JOIN agent_presence p ON a.id = p.agent_id
			WHERE a.id != 'system'
		`

		if len(statusFilter) > 0 {
			query += " AND p.status IN ("
			for i := range statusFilter {
				if i > 0 {
					query += ","
				}
				query += "?"
			}
			query += ")"
		}

		query += " ORDER BY a.last_active_at DESC"

		var args []any
		for _, s := range statusFilter {
			args = append(args, s)
		}

		rows, err := database.QueryContext(ctx, query, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()

		var agents []AgentWithPresence
		for rows.Next() {
			var agent AgentWithPresence
			var createdAt, lastActiveAt string
			var lastHeartbeat, currentChannelID sql.NullString

			err := rows.Scan(&agent.ID, &agent.Name, &agent.Program, &agent.Model,
				&agent.TaskDescription, &createdAt, &lastActiveAt,
				&agent.Status, &lastHeartbeat, &currentChannelID)
			if err != nil {
				return nil, err
			}

			agent.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
			agent.LastActiveAt, _ = time.Parse(time.RFC3339, lastActiveAt)
			if lastHeartbeat.Valid {
				agent.LastHeartbeat = lastHeartbeat.String
			}
			if currentChannelID.Valid {
				agent.CurrentChannelID = &currentChannelID.String
			}

			agents = append(agents, agent)
		}

		return agents, nil
	})
}

// UpdateAgentTask updates an agent's task description
func UpdateAgentTask(ctx context.Context, database *sql.DB, agentID, taskDesc string) error {
	return db.RetryOnLock(ctx, func() error {
		_, err := database.ExecContext(ctx, `
			UPDATE agents SET task_description = ?, last_active_at = ?
			WHERE id = ?
		`, taskDesc, time.Now().UTC().Format(time.RFC3339), agentID)
		return err
	})
}

// TouchAgent updates last_active_at timestamp
func TouchAgent(ctx context.Context, database *sql.DB, agentID string) error {
	return db.RetryOnLock(ctx, func() error {
		_, err := database.ExecContext(ctx, `
			UPDATE agents SET last_active_at = ? WHERE id = ?
		`, time.Now().UTC().Format(time.RFC3339), agentID)
		return err
	})
}
