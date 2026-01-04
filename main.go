package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/mark3labs/mcp-go/server"
	"github.com/opencode-agent-chat/internal/db"
	"github.com/opencode-agent-chat/internal/models"
	mcpserver "github.com/opencode-agent-chat/internal/server"
)

func main() {
	// Parse flags
	dbPath := flag.String("db", "", "Path to SQLite database file")
	attachmentsDir := flag.String("attachments", "", "Path to attachments directory (defaults to db dir)")
	flag.Parse()

	// Determine database path
	if *dbPath == "" {
		homeDir, err := os.UserHomeDir()
		if err != nil {
			log.Fatal("failed to get home directory:", err)
		}
		*dbPath = filepath.Join(homeDir, ".agent-chat", "chat.db")
	}

	// Determine attachments directory
	if *attachmentsDir == "" {
		*attachmentsDir = filepath.Join(filepath.Dir(*dbPath), "attachments")
	}

	// Initialize attachments directory
	if err := models.SetAttachmentsDir(*attachmentsDir); err != nil {
		log.Fatal("failed to set attachments directory:", err)
	}

	// Initialize database
	if err := db.Init(db.Config{Path: *dbPath}); err != nil {
		log.Fatal("failed to initialize database:", err)
	}
	defer db.Close()

	// Create MCP server
	s := mcpserver.NewMCPServer(db.DB())

	// Handle shutdown
	done := make(chan os.Signal, 1)
	signal.Notify(done, os.Interrupt, syscall.SIGTERM)

	go func() {
		<-done
		fmt.Fprintln(os.Stderr, "Shutting down...")
		db.Close()
		os.Exit(0)
	}()

	// Serve via stdio
	if err := server.ServeStdio(s); err != nil {
		log.Fatal("server error:", err)
	}
}
