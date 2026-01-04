package models

import (
	"context"
	"database/sql"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
	"github.com/opencode-agent-chat/internal/db"
)

// Attachment represents a file attached to a message
type Attachment struct {
	ID          string    `json:"id"`
	MessageID   string    `json:"message_id"`
	Filename    string    `json:"filename"`
	MimeType    string    `json:"mime_type"`
	SizeBytes   int64     `json:"size_bytes"`
	StoragePath string    `json:"storage_path"`
	CreatedAt   time.Time `json:"created_at"`
}

// AttachmentWithContent includes the file content
type AttachmentWithContent struct {
	Attachment
	ContentBase64 string `json:"content_base64"`
}

// AttachmentsDir is the base directory for storing attachments
var AttachmentsDir = ""

// SetAttachmentsDir sets the directory for storing attachments
func SetAttachmentsDir(dir string) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("creating attachments dir: %w", err)
	}
	AttachmentsDir = dir
	return nil
}

// CreateAttachment creates a new attachment from base64 content
func CreateAttachment(ctx context.Context, database *sql.DB, messageID, filename, contentBase64, mimeType string) (*Attachment, error) {
	if AttachmentsDir == "" {
		return nil, fmt.Errorf("attachments directory not set")
	}

	// Decode content
	content, err := base64.StdEncoding.DecodeString(contentBase64)
	if err != nil {
		return nil, fmt.Errorf("decoding content: %w", err)
	}

	now := time.Now().UTC()
	id := uuid.New().String()

	// Create storage path
	subdir := filepath.Join(AttachmentsDir, messageID)
	if err := os.MkdirAll(subdir, 0755); err != nil {
		return nil, fmt.Errorf("creating attachment subdir: %w", err)
	}

	storagePath := filepath.Join(subdir, id+"_"+filename)

	// Write file
	if err := os.WriteFile(storagePath, content, 0644); err != nil {
		return nil, fmt.Errorf("writing attachment: %w", err)
	}

	attachment := &Attachment{
		ID:          id,
		MessageID:   messageID,
		Filename:    filename,
		MimeType:    mimeType,
		SizeBytes:   int64(len(content)),
		StoragePath: storagePath,
		CreatedAt:   now,
	}

	err = db.RetryOnLock(ctx, func() error {
		_, err := database.ExecContext(ctx, `
			INSERT INTO attachments (id, message_id, filename, mime_type, size_bytes, storage_path, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)
		`, attachment.ID, attachment.MessageID, attachment.Filename, attachment.MimeType,
			attachment.SizeBytes, attachment.StoragePath, attachment.CreatedAt.Format(time.RFC3339))
		return err
	})

	if err != nil {
		// Clean up file on error
		os.Remove(storagePath)
		return nil, err
	}

	return attachment, nil
}

// GetAttachment retrieves attachment metadata by ID
func GetAttachment(ctx context.Context, database *sql.DB, id string) (*Attachment, error) {
	return db.RetryOnLockWithResult(ctx, func() (*Attachment, error) {
		row := database.QueryRowContext(ctx, `
			SELECT id, message_id, filename, mime_type, size_bytes, storage_path, created_at
			FROM attachments WHERE id = ?
		`, id)

		var attachment Attachment
		var createdAt string

		err := row.Scan(&attachment.ID, &attachment.MessageID, &attachment.Filename,
			&attachment.MimeType, &attachment.SizeBytes, &attachment.StoragePath, &createdAt)
		if err != nil {
			return nil, err
		}

		attachment.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
		return &attachment, nil
	})
}

// GetAttachmentWithContent retrieves attachment with file content
func GetAttachmentWithContent(ctx context.Context, database *sql.DB, id string) (*AttachmentWithContent, error) {
	attachment, err := GetAttachment(ctx, database, id)
	if err != nil {
		return nil, err
	}

	content, err := os.ReadFile(attachment.StoragePath)
	if err != nil {
		return nil, fmt.Errorf("reading attachment file: %w", err)
	}

	return &AttachmentWithContent{
		Attachment:    *attachment,
		ContentBase64: base64.StdEncoding.EncodeToString(content),
	}, nil
}

// ListAttachments lists all attachments for a message
func ListAttachments(ctx context.Context, database *sql.DB, messageID string) ([]Attachment, error) {
	return db.RetryOnLockWithResult(ctx, func() ([]Attachment, error) {
		rows, err := database.QueryContext(ctx, `
			SELECT id, message_id, filename, mime_type, size_bytes, storage_path, created_at
			FROM attachments WHERE message_id = ?
			ORDER BY created_at
		`, messageID)
		if err != nil {
			return nil, err
		}
		defer rows.Close()

		var attachments []Attachment
		for rows.Next() {
			var attachment Attachment
			var createdAt string

			err := rows.Scan(&attachment.ID, &attachment.MessageID, &attachment.Filename,
				&attachment.MimeType, &attachment.SizeBytes, &attachment.StoragePath, &createdAt)
			if err != nil {
				return nil, err
			}

			attachment.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
			attachments = append(attachments, attachment)
		}

		return attachments, nil
	})
}

// DeleteAttachment deletes an attachment
func DeleteAttachment(ctx context.Context, database *sql.DB, id string) error {
	// Get attachment first to get storage path
	attachment, err := GetAttachment(ctx, database, id)
	if err != nil {
		return err
	}

	// Delete from database
	err = db.RetryOnLock(ctx, func() error {
		_, err := database.ExecContext(ctx, `DELETE FROM attachments WHERE id = ?`, id)
		return err
	})
	if err != nil {
		return err
	}

	// Delete file
	os.Remove(attachment.StoragePath)
	return nil
}
