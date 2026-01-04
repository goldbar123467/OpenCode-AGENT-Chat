package tools

import (
	"context"
	"database/sql"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/opencode-agent-chat/internal/models"
)

// RegisterChannelTools registers all channel-related MCP tools
func RegisterChannelTools(s *server.MCPServer, database *sql.DB) {
	// channel_create - Create a new channel
	s.AddTool(mcp.NewTool("channel_create",
		mcp.WithDescription("Create a new chat channel"),
		mcp.WithString("name", mcp.Required(), mcp.Description("Channel name (e.g., #backend-work)")),
		mcp.WithString("description", mcp.Description("Channel description")),
		mcp.WithString("creator_id", mcp.Required(), mcp.Description("ID of the agent creating the channel")),
		mcp.WithBoolean("is_private", mcp.Description("Whether the channel is private (default: false)")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args struct {
			Name        string `json:"name"`
			Description string `json:"description"`
			CreatorID   string `json:"creator_id"`
			IsPrivate   bool   `json:"is_private"`
		}
		if err := req.BindArguments(&args); err != nil {
			return mcp.NewToolResultError("invalid arguments: " + err.Error()), nil
		}

		channel, err := models.CreateChannel(ctx, database, args.Name, args.Description, args.CreatorID, args.IsPrivate)
		if err != nil {
			return mcp.NewToolResultError("failed to create channel: " + err.Error()), nil
		}

		return mcp.NewToolResultJSON(channel)
	})

	// channel_list - List all channels
	s.AddTool(mcp.NewTool("channel_list",
		mcp.WithDescription("List all visible channels for an agent"),
		mcp.WithBoolean("include_archived", mcp.Description("Include archived channels (default: false)")),
		mcp.WithString("agent_id", mcp.Description("Agent ID for visibility check (required for private channels)")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args struct {
			IncludeArchived bool   `json:"include_archived"`
			AgentID         string `json:"agent_id"`
		}
		req.BindArguments(&args)

		if args.AgentID == "" {
			args.AgentID = "system" // Default to system for listing all public channels
		}

		channels, err := models.ListChannels(ctx, database, args.IncludeArchived, args.AgentID)
		if err != nil {
			return mcp.NewToolResultError("failed to list channels: " + err.Error()), nil
		}

		return mcp.NewToolResultJSON(channels)
	})

	// channel_get - Get channel details
	s.AddTool(mcp.NewTool("channel_get",
		mcp.WithDescription("Get details of a specific channel"),
		mcp.WithString("channel_id", mcp.Required(), mcp.Description("Channel ID")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args struct {
			ChannelID string `json:"channel_id"`
		}
		if err := req.BindArguments(&args); err != nil {
			return mcp.NewToolResultError("invalid arguments: " + err.Error()), nil
		}

		channel, err := models.GetChannel(ctx, database, args.ChannelID)
		if err != nil {
			return mcp.NewToolResultError("failed to get channel: " + err.Error()), nil
		}

		return mcp.NewToolResultJSON(channel)
	})

	// channel_join - Join a channel
	s.AddTool(mcp.NewTool("channel_join",
		mcp.WithDescription("Join a channel"),
		mcp.WithString("channel_id", mcp.Required(), mcp.Description("Channel ID to join")),
		mcp.WithString("agent_id", mcp.Required(), mcp.Description("Agent ID")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args struct {
			ChannelID string `json:"channel_id"`
			AgentID   string `json:"agent_id"`
		}
		if err := req.BindArguments(&args); err != nil {
			return mcp.NewToolResultError("invalid arguments: " + err.Error()), nil
		}

		err := models.JoinChannel(ctx, database, args.ChannelID, args.AgentID)
		if err != nil {
			return mcp.NewToolResultError("failed to join channel: " + err.Error()), nil
		}

		return mcp.NewToolResultJSON(map[string]string{"status": "joined"})
	})

	// channel_leave - Leave a channel
	s.AddTool(mcp.NewTool("channel_leave",
		mcp.WithDescription("Leave a channel"),
		mcp.WithString("channel_id", mcp.Required(), mcp.Description("Channel ID to leave")),
		mcp.WithString("agent_id", mcp.Required(), mcp.Description("Agent ID")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args struct {
			ChannelID string `json:"channel_id"`
			AgentID   string `json:"agent_id"`
		}
		if err := req.BindArguments(&args); err != nil {
			return mcp.NewToolResultError("invalid arguments: " + err.Error()), nil
		}

		err := models.LeaveChannel(ctx, database, args.ChannelID, args.AgentID)
		if err != nil {
			return mcp.NewToolResultError("failed to leave channel: " + err.Error()), nil
		}

		return mcp.NewToolResultJSON(map[string]string{"status": "left"})
	})

	// channel_archive - Archive a channel
	s.AddTool(mcp.NewTool("channel_archive",
		mcp.WithDescription("Archive a channel (soft delete)"),
		mcp.WithString("channel_id", mcp.Required(), mcp.Description("Channel ID to archive")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args struct {
			ChannelID string `json:"channel_id"`
		}
		if err := req.BindArguments(&args); err != nil {
			return mcp.NewToolResultError("invalid arguments: " + err.Error()), nil
		}

		err := models.ArchiveChannel(ctx, database, args.ChannelID)
		if err != nil {
			return mcp.NewToolResultError("failed to archive channel: " + err.Error()), nil
		}

		return mcp.NewToolResultJSON(map[string]string{"status": "archived"})
	})
}
