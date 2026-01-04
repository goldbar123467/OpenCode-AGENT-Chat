package tools

import (
	"context"
	"database/sql"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/opencode-agent-chat/internal/models"
)

// RegisterThreadTools registers all thread-related MCP tools
func RegisterThreadTools(s *server.MCPServer, database *sql.DB) {
	// thread_list - List threads in a channel
	s.AddTool(mcp.NewTool("thread_list",
		mcp.WithDescription("List message threads in a channel (top-level messages with replies)"),
		mcp.WithString("channel_id", mcp.Required(), mcp.Description("Channel ID")),
		mcp.WithNumber("limit", mcp.Description("Max threads to return (default: 20, max: 50)")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args struct {
			ChannelID string `json:"channel_id"`
			Limit     int    `json:"limit"`
		}
		if err := req.BindArguments(&args); err != nil {
			return mcp.NewToolResultError("invalid arguments: " + err.Error()), nil
		}

		threads, err := models.ListThreads(ctx, database, args.ChannelID, args.Limit)
		if err != nil {
			return mcp.NewToolResultError("failed to list threads: " + err.Error()), nil
		}

		return mcp.NewToolResultJSON(threads)
	})

	// thread_get - Get a thread with its replies
	s.AddTool(mcp.NewTool("thread_get",
		mcp.WithDescription("Get a thread root message and all its replies"),
		mcp.WithString("thread_id", mcp.Required(), mcp.Description("Thread root message ID")),
		mcp.WithNumber("limit", mcp.Description("Max messages to return (default: 50, max: 100)")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args struct {
			ThreadID string `json:"thread_id"`
			Limit    int    `json:"limit"`
		}
		if err := req.BindArguments(&args); err != nil {
			return mcp.NewToolResultError("invalid arguments: " + err.Error()), nil
		}

		messages, err := models.GetThread(ctx, database, args.ThreadID, args.Limit)
		if err != nil {
			return mcp.NewToolResultError("failed to get thread: " + err.Error()), nil
		}

		return mcp.NewToolResultJSON(messages)
	})
}
