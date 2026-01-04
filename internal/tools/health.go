package tools

import (
	"context"
	"database/sql"
	"runtime"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// RegisterHealthTools registers health and utility tools
func RegisterHealthTools(s *server.MCPServer, database *sql.DB) {
	// health_check - Server health and statistics
	s.AddTool(mcp.NewTool("health_check",
		mcp.WithDescription("Check server health and get statistics"),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		// Get counts from database
		var agentCount, channelCount, messageCount int
		database.QueryRowContext(ctx, "SELECT COUNT(*) FROM agents WHERE id != 'system'").Scan(&agentCount)
		database.QueryRowContext(ctx, "SELECT COUNT(*) FROM channels WHERE archived_at IS NULL").Scan(&channelCount)
		database.QueryRowContext(ctx, "SELECT COUNT(*) FROM messages WHERE deleted_at IS NULL").Scan(&messageCount)

		// Get online agent count
		var onlineCount int
		database.QueryRowContext(ctx, "SELECT COUNT(*) FROM agent_presence WHERE status = 'online'").Scan(&onlineCount)

		return mcp.NewToolResultJSON(map[string]any{
			"status":         "healthy",
			"timestamp":      time.Now().UTC().Format(time.RFC3339),
			"go_version":     runtime.Version(),
			"agents_total":   agentCount,
			"agents_online":  onlineCount,
			"channels_total": channelCount,
			"messages_total": messageCount,
		})
	})
}
