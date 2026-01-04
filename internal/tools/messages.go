package tools

import (
	"context"
	"database/sql"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/opencode-agent-chat/internal/models"
)

// RegisterMessageTools registers all message-related MCP tools
func RegisterMessageTools(s *server.MCPServer, database *sql.DB) {
	// message_send - Send a message
	s.AddTool(mcp.NewTool("message_send",
		mcp.WithDescription("Send a message to a channel or thread"),
		mcp.WithString("channel_id", mcp.Required(), mcp.Description("Target channel ID")),
		mcp.WithString("sender_id", mcp.Required(), mcp.Description("Sender agent ID")),
		mcp.WithString("content", mcp.Required(), mcp.Description("Message content (Markdown supported)")),
		mcp.WithString("thread_id", mcp.Description("Thread ID for replies (optional)")),
		mcp.WithString("importance", mcp.Description("Message importance: low, normal, high, urgent (default: normal)")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args struct {
			ChannelID  string  `json:"channel_id"`
			SenderID   string  `json:"sender_id"`
			Content    string  `json:"content"`
			ThreadID   *string `json:"thread_id"`
			Importance string  `json:"importance"`
		}
		if err := req.BindArguments(&args); err != nil {
			return mcp.NewToolResultError("invalid arguments: " + err.Error()), nil
		}

		if args.Importance == "" {
			args.Importance = "normal"
		}

		msg, err := models.CreateMessage(ctx, database, args.ChannelID, args.SenderID, args.Content, args.ThreadID, args.Importance)
		if err != nil {
			return mcp.NewToolResultError("failed to send message: " + err.Error()), nil
		}

		return mcp.NewToolResultJSON(msg)
	})

	// message_list - List messages in a channel
	s.AddTool(mcp.NewTool("message_list",
		mcp.WithDescription("List messages in a channel with pagination"),
		mcp.WithString("channel_id", mcp.Required(), mcp.Description("Channel ID")),
		mcp.WithNumber("limit", mcp.Description("Max messages to return (default: 50, max: 100)")),
		mcp.WithString("before", mcp.Description("Return messages before this timestamp (ISO8601)")),
		mcp.WithString("thread_id", mcp.Description("Filter to thread replies only")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args struct {
			ChannelID string  `json:"channel_id"`
			Limit     int     `json:"limit"`
			Before    string  `json:"before"`
			ThreadID  *string `json:"thread_id"`
		}
		if err := req.BindArguments(&args); err != nil {
			return mcp.NewToolResultError("invalid arguments: " + err.Error()), nil
		}

		messages, err := models.ListMessages(ctx, database, args.ChannelID, args.ThreadID, args.Limit, args.Before)
		if err != nil {
			return mcp.NewToolResultError("failed to list messages: " + err.Error()), nil
		}

		return mcp.NewToolResultJSON(messages)
	})

	// message_get - Get a specific message
	s.AddTool(mcp.NewTool("message_get",
		mcp.WithDescription("Get a specific message by ID"),
		mcp.WithString("message_id", mcp.Required(), mcp.Description("Message ID")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args struct {
			MessageID string `json:"message_id"`
		}
		if err := req.BindArguments(&args); err != nil {
			return mcp.NewToolResultError("invalid arguments: " + err.Error()), nil
		}

		msg, err := models.GetMessage(ctx, database, args.MessageID)
		if err != nil {
			return mcp.NewToolResultError("failed to get message: " + err.Error()), nil
		}

		return mcp.NewToolResultJSON(msg)
	})

	// message_edit - Edit a message
	s.AddTool(mcp.NewTool("message_edit",
		mcp.WithDescription("Edit a message (only by original sender)"),
		mcp.WithString("message_id", mcp.Required(), mcp.Description("Message ID")),
		mcp.WithString("content", mcp.Required(), mcp.Description("New message content")),
		mcp.WithString("editor_id", mcp.Required(), mcp.Description("Editor agent ID (must be original sender)")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args struct {
			MessageID string `json:"message_id"`
			Content   string `json:"content"`
			EditorID  string `json:"editor_id"`
		}
		if err := req.BindArguments(&args); err != nil {
			return mcp.NewToolResultError("invalid arguments: " + err.Error()), nil
		}

		err := models.EditMessage(ctx, database, args.MessageID, args.Content, args.EditorID)
		if err != nil {
			if err == sql.ErrNoRows {
				return mcp.NewToolResultError("message not found or not owned by editor"), nil
			}
			return mcp.NewToolResultError("failed to edit message: " + err.Error()), nil
		}

		return mcp.NewToolResultJSON(map[string]string{"status": "edited"})
	})

	// message_delete - Delete a message
	s.AddTool(mcp.NewTool("message_delete",
		mcp.WithDescription("Delete a message (soft delete, only by original sender)"),
		mcp.WithString("message_id", mcp.Required(), mcp.Description("Message ID")),
		mcp.WithString("deleter_id", mcp.Required(), mcp.Description("Deleter agent ID (must be original sender)")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args struct {
			MessageID string `json:"message_id"`
			DeleterID string `json:"deleter_id"`
		}
		if err := req.BindArguments(&args); err != nil {
			return mcp.NewToolResultError("invalid arguments: " + err.Error()), nil
		}

		err := models.DeleteMessage(ctx, database, args.MessageID, args.DeleterID)
		if err != nil {
			if err == sql.ErrNoRows {
				return mcp.NewToolResultError("message not found or not owned by deleter"), nil
			}
			return mcp.NewToolResultError("failed to delete message: " + err.Error()), nil
		}

		return mcp.NewToolResultJSON(map[string]string{"status": "deleted"})
	})

	// message_mark_read - Mark messages as read
	s.AddTool(mcp.NewTool("message_mark_read",
		mcp.WithDescription("Mark messages as read by an agent"),
		mcp.WithArray("message_ids", mcp.Required(), mcp.Description("Array of message IDs to mark as read")),
		mcp.WithString("agent_id", mcp.Required(), mcp.Description("Agent ID")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args struct {
			MessageIDs []string `json:"message_ids"`
			AgentID    string   `json:"agent_id"`
		}
		if err := req.BindArguments(&args); err != nil {
			return mcp.NewToolResultError("invalid arguments: " + err.Error()), nil
		}

		err := models.MarkRead(ctx, database, args.AgentID, args.MessageIDs)
		if err != nil {
			return mcp.NewToolResultError("failed to mark as read: " + err.Error()), nil
		}

		return mcp.NewToolResultJSON(map[string]any{
			"status": "marked_read",
			"count":  len(args.MessageIDs),
		})
	})

	// message_search - Search messages using FTS5
	s.AddTool(mcp.NewTool("message_search",
		mcp.WithDescription("Search messages using full-text search"),
		mcp.WithString("query", mcp.Required(), mcp.Description("Search query (FTS5 syntax)")),
		mcp.WithString("channel_id", mcp.Description("Optional channel ID to filter by")),
		mcp.WithNumber("limit", mcp.Description("Max results (default: 20, max: 100)")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args struct {
			Query     string `json:"query"`
			ChannelID string `json:"channel_id"`
			Limit     int    `json:"limit"`
		}
		if err := req.BindArguments(&args); err != nil {
			return mcp.NewToolResultError("invalid arguments: " + err.Error()), nil
		}

		messages, err := models.SearchMessages(ctx, database, args.Query, args.ChannelID, args.Limit)
		if err != nil {
			return mcp.NewToolResultError("failed to search messages: " + err.Error()), nil
		}

		return mcp.NewToolResultJSON(messages)
	})

	// unread_count - Get unread message count
	s.AddTool(mcp.NewTool("unread_count",
		mcp.WithDescription("Get count of unread messages for an agent"),
		mcp.WithString("agent_id", mcp.Required(), mcp.Description("Agent ID")),
		mcp.WithString("channel_id", mcp.Description("Optional channel ID to filter by")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args struct {
			AgentID   string `json:"agent_id"`
			ChannelID string `json:"channel_id"`
		}
		if err := req.BindArguments(&args); err != nil {
			return mcp.NewToolResultError("invalid arguments: " + err.Error()), nil
		}

		count, err := models.GetUnreadCount(ctx, database, args.AgentID, args.ChannelID)
		if err != nil {
			return mcp.NewToolResultError("failed to get unread count: " + err.Error()), nil
		}

		return mcp.NewToolResultJSON(map[string]int{"unread_count": count})
	})
}
