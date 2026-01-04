package tools

import (
	"context"
	"database/sql"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/opencode-agent-chat/internal/models"
)

// RegisterAttachmentTools registers all attachment-related MCP tools
func RegisterAttachmentTools(s *server.MCPServer, database *sql.DB) {
	// attachment_upload - Upload a file attachment
	s.AddTool(mcp.NewTool("attachment_upload",
		mcp.WithDescription("Upload a file attachment to a message"),
		mcp.WithString("message_id", mcp.Required(), mcp.Description("Message ID to attach to")),
		mcp.WithString("filename", mcp.Required(), mcp.Description("Original filename")),
		mcp.WithString("content_base64", mcp.Required(), mcp.Description("File content encoded as base64")),
		mcp.WithString("mime_type", mcp.Required(), mcp.Description("MIME type of the file")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args struct {
			MessageID     string `json:"message_id"`
			Filename      string `json:"filename"`
			ContentBase64 string `json:"content_base64"`
			MimeType      string `json:"mime_type"`
		}
		if err := req.BindArguments(&args); err != nil {
			return mcp.NewToolResultError("invalid arguments: " + err.Error()), nil
		}

		attachment, err := models.CreateAttachment(ctx, database, args.MessageID, args.Filename, args.ContentBase64, args.MimeType)
		if err != nil {
			return mcp.NewToolResultError("failed to upload attachment: " + err.Error()), nil
		}

		return mcp.NewToolResultJSON(attachment)
	})

	// attachment_list - List attachments for a message
	s.AddTool(mcp.NewTool("attachment_list",
		mcp.WithDescription("List all attachments for a message"),
		mcp.WithString("message_id", mcp.Required(), mcp.Description("Message ID")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args struct {
			MessageID string `json:"message_id"`
		}
		if err := req.BindArguments(&args); err != nil {
			return mcp.NewToolResultError("invalid arguments: " + err.Error()), nil
		}

		attachments, err := models.ListAttachments(ctx, database, args.MessageID)
		if err != nil {
			return mcp.NewToolResultError("failed to list attachments: " + err.Error()), nil
		}

		return mcp.NewToolResultJSON(attachments)
	})

	// attachment_get - Get attachment with content
	s.AddTool(mcp.NewTool("attachment_get",
		mcp.WithDescription("Get attachment metadata and content"),
		mcp.WithString("attachment_id", mcp.Required(), mcp.Description("Attachment ID")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args struct {
			AttachmentID string `json:"attachment_id"`
		}
		if err := req.BindArguments(&args); err != nil {
			return mcp.NewToolResultError("invalid arguments: " + err.Error()), nil
		}

		attachment, err := models.GetAttachmentWithContent(ctx, database, args.AttachmentID)
		if err != nil {
			return mcp.NewToolResultError("failed to get attachment: " + err.Error()), nil
		}

		return mcp.NewToolResultJSON(attachment)
	})
}
