package server

import (
	"database/sql"

	"github.com/mark3labs/mcp-go/server"
	"github.com/opencode-agent-chat/internal/tools"
)

// NewMCPServer creates a new MCP server with all tools registered
func NewMCPServer(database *sql.DB) *server.MCPServer {
	s := server.NewMCPServer(
		"opencode-agent-chat",
		"1.0.0",
		server.WithToolCapabilities(false),
		server.WithRecovery(),
	)

	// Register all tool groups
	tools.RegisterAgentTools(s, database)
	tools.RegisterChannelTools(s, database)
	tools.RegisterMessageTools(s, database)
	tools.RegisterThreadTools(s, database)
	tools.RegisterAttachmentTools(s, database)
	tools.RegisterHealthTools(s, database)

	return s
}
