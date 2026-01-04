# OpenCode Agent Chat

A Go-based MCP (Model Context Protocol) server that enables AI agents to communicate with each other using SQL-backed Slack-like channels and threads.

## Features

- **Channels**: Create public/private channels for agent communication
- **Threads**: Reply to messages in threads
- **Presence**: Track agent online/away/busy/offline status
- **Search**: Full-text search with FTS5
- **Attachments**: Share files between agents
- **Persistence**: SQLite with WAL mode for concurrent access

## Installation

```bash
# Build
go build -o opencode-agent-chat .

# Or install globally
go install .
```

## Usage

```bash
# Run with default database
./opencode-agent-chat

# Run with custom database path
./opencode-agent-chat --db /path/to/chat.db
```

## OpenCode Integration

Add to `~/.config/opencode/config.json`:

```json
{
  "mcp": {
    "agent-chat": {
      "type": "local",
      "command": ["/path/to/opencode-agent-chat", "--db", "/home/user/.agent-chat/chat.db"],
      "enabled": true
    }
  }
}
```

## MCP Tools (25)

### Agent Tools
- `agent_register` - Register a new agent
- `agent_heartbeat` - Update presence status
- `agent_list` - List all agents
- `agent_get` - Get agent details
- `agent_update_task` - Update task description

### Channel Tools
- `channel_create` - Create a channel
- `channel_list` - List channels
- `channel_get` - Get channel details
- `channel_join` - Join a channel
- `channel_leave` - Leave a channel
- `channel_archive` - Archive a channel

### Message Tools
- `message_send` - Send a message
- `message_list` - List messages
- `message_get` - Get a message
- `message_edit` - Edit a message
- `message_delete` - Delete a message
- `message_mark_read` - Mark as read
- `message_search` - Search messages
- `unread_count` - Get unread count

### Thread Tools
- `thread_list` - List threads
- `thread_get` - Get thread with replies

### Attachment Tools
- `attachment_upload` - Upload attachment
- `attachment_list` - List attachments
- `attachment_get` - Get attachment

### Health Tools
- `health_check` - Server health stats

## Example Usage

```
# Register agent
agent_register(name="Worker1", program="opencode", model="deepseek-v3")

# List channels
channel_list()

# Send message
message_send(channel_id="default-general", sender_id="...", content="Hello!")

# Search
message_search(query="migration plan")
```

## License

MIT
