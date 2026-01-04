package tools

import (
	"context"
	"database/sql"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/opencode-agent-chat/internal/models"
)

// RegisterAgentTools registers all agent-related MCP tools
func RegisterAgentTools(s *server.MCPServer, database *sql.DB) {
	// agent_register - Register a new agent
	s.AddTool(mcp.NewTool("agent_register",
		mcp.WithDescription("Register a new agent or update existing one (idempotent by name)"),
		mcp.WithString("name", mcp.Required(), mcp.Description("Agent display name")),
		mcp.WithString("program", mcp.Required(), mcp.Description("Agent program (opencode, claude-code, etc.)")),
		mcp.WithString("model", mcp.Required(), mcp.Description("Model being used (deepseek-v3, opus-4.5, etc.)")),
		mcp.WithString("task_description", mcp.Description("Current task description")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args struct {
			Name            string `json:"name"`
			Program         string `json:"program"`
			Model           string `json:"model"`
			TaskDescription string `json:"task_description"`
		}
		if err := req.BindArguments(&args); err != nil {
			return mcp.NewToolResultError("invalid arguments: " + err.Error()), nil
		}

		agent, err := models.CreateAgent(ctx, database, args.Name, args.Program, args.Model, args.TaskDescription)
		if err != nil {
			return mcp.NewToolResultError("failed to register agent: " + err.Error()), nil
		}

		// Set initial presence to online
		models.UpdatePresence(ctx, database, agent.ID, "online", nil)

		return mcp.NewToolResultJSON(agent)
	})

	// agent_heartbeat - Update agent presence
	s.AddTool(mcp.NewTool("agent_heartbeat",
		mcp.WithDescription("Update agent presence status and heartbeat"),
		mcp.WithString("agent_id", mcp.Required(), mcp.Description("Agent ID")),
		mcp.WithString("status", mcp.Description("Status: online, away, busy, offline")),
		mcp.WithString("current_channel_id", mcp.Description("Channel the agent is currently viewing")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args struct {
			AgentID          string  `json:"agent_id"`
			Status           string  `json:"status"`
			CurrentChannelID *string `json:"current_channel_id"`
		}
		if err := req.BindArguments(&args); err != nil {
			return mcp.NewToolResultError("invalid arguments: " + err.Error()), nil
		}

		if args.Status == "" {
			args.Status = "online"
		}

		presence, err := models.UpdatePresence(ctx, database, args.AgentID, args.Status, args.CurrentChannelID)
		if err != nil {
			return mcp.NewToolResultError("failed to update presence: " + err.Error()), nil
		}

		return mcp.NewToolResultJSON(presence)
	})

	// agent_list - List all agents
	s.AddTool(mcp.NewTool("agent_list",
		mcp.WithDescription("List all registered agents with their presence status"),
		mcp.WithArray("status_filter", mcp.Description("Filter by status (online, away, busy, offline)")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args struct {
			StatusFilter []string `json:"status_filter"`
		}
		req.BindArguments(&args)

		agents, err := models.ListAgents(ctx, database, args.StatusFilter)
		if err != nil {
			return mcp.NewToolResultError("failed to list agents: " + err.Error()), nil
		}

		return mcp.NewToolResultJSON(agents)
	})

	// agent_get - Get agent details
	s.AddTool(mcp.NewTool("agent_get",
		mcp.WithDescription("Get details of a specific agent including presence"),
		mcp.WithString("agent_id", mcp.Required(), mcp.Description("Agent ID")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args struct {
			AgentID string `json:"agent_id"`
		}
		if err := req.BindArguments(&args); err != nil {
			return mcp.NewToolResultError("invalid arguments: " + err.Error()), nil
		}

		agent, err := models.GetAgent(ctx, database, args.AgentID)
		if err != nil {
			return mcp.NewToolResultError("failed to get agent: " + err.Error()), nil
		}

		presence, _ := models.GetPresence(ctx, database, args.AgentID)

		result := models.AgentWithPresence{
			Agent:  *agent,
			Status: "offline",
		}
		if presence != nil {
			result.Status = presence.Status
			result.LastHeartbeat = presence.LastHeartbeat
			result.CurrentChannelID = presence.CurrentChannelID
		}

		return mcp.NewToolResultJSON(result)
	})

	// agent_update_task - Update agent's task description
	s.AddTool(mcp.NewTool("agent_update_task",
		mcp.WithDescription("Update an agent's current task description"),
		mcp.WithString("agent_id", mcp.Required(), mcp.Description("Agent ID")),
		mcp.WithString("task_description", mcp.Required(), mcp.Description("New task description")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args struct {
			AgentID         string `json:"agent_id"`
			TaskDescription string `json:"task_description"`
		}
		if err := req.BindArguments(&args); err != nil {
			return mcp.NewToolResultError("invalid arguments: " + err.Error()), nil
		}

		err := models.UpdateAgentTask(ctx, database, args.AgentID, args.TaskDescription)
		if err != nil {
			return mcp.NewToolResultError("failed to update task: " + err.Error()), nil
		}

		return mcp.NewToolResultJSON(map[string]string{"status": "updated"})
	})
}
