# claude-sdk-go

A Go SDK for communicating with the [Claude Code](https://docs.anthropic.com/en/docs/claude-code) CLI. Mirrors the Python `claude-agent-sdk` architecture.

## Features

- **Subprocess communication** — manages Claude Code CLI via stdin/stdout
- **Streaming responses** — real-time message reception via Go channels
- **Hook system** — intercept and control tool usage (pre/post tool use)
- **Control protocol** — request-response mechanism for permissions and hooks
- **Built-in safety hooks** — block dangerous bash commands, restrict file writes
- **Flexible configuration** — model selection, tool allowlists, permission modes, budgets
- **Cost tracking** — token usage and API cost information per message
- **Synchronous and async APIs** — channel-based streaming or one-shot queries
- **Thread-safe** — concurrent access with proper synchronization
- **Error chain support** — typed errors with `Unwrap()` for `errors.Is`/`errors.As`

## Installation

```bash
go get github.com/joeyhipolito/claude-sdk-go
```

### Prerequisites

- Go 1.21 or later
- [Claude Code CLI](https://docs.anthropic.com/en/docs/claude-code) installed and authenticated

## Quick Start

### Simple query

```go
package main

import (
    "context"
    "fmt"
    sdk "github.com/joeyhipolito/claude-sdk-go"
)

func main() {
    result, err := sdk.Run(context.Background(), "What is 2 + 2?")
    if err != nil {
        panic(err)
    }
    fmt.Println(result)
}
```

### Query with options

```go
result, err := sdk.RunWithOptions(ctx, "Explain this code", &sdk.AgentOptions{
    Model:          "claude-sonnet-4-5-20250929",
    MaxTurns:       3,
    SystemPrompt:   "You are a code reviewer.",
    PermissionMode: sdk.PermissionAcceptEdits,
})
```

### Streaming responses

```go
client := sdk.NewClient(&sdk.AgentOptions{
    Model: "claude-sonnet-4-5-20250929",
})

if err := client.Connect(); err != nil {
    panic(err)
}
defer client.Close()

client.Query("Analyze this project")

for msg := range client.Messages() {
    switch m := msg.(type) {
    case *sdk.AssistantMessage:
        fmt.Println(sdk.ExtractText(m))
    case *sdk.ResultMessage:
        fmt.Printf("Done. Cost: $%.4f\n", m.Cost.TotalCostUSD)
    }
}
```

### Using hooks

```go
client := sdk.NewClient(&sdk.AgentOptions{
    Model: "claude-sonnet-4-5-20250929",
    Hooks: map[string][]sdk.HookMatcher{
        sdk.HookPreToolUse: {
            // Block dangerous bash commands
            sdk.NewHookMatcher("Bash", sdk.BlockDangerousBash()),
            // Block writes to sensitive paths
            sdk.NewHookMatcher("Write", sdk.BlockWriteToPath("/etc", "/usr")),
            // Log all tool usage
            sdk.AllToolsMatcher(sdk.LogToolUse(func(tool, id string, input map[string]interface{}) {
                fmt.Printf("Tool: %s (%s)\n", tool, id)
            })),
        },
    },
})
```

## API Reference

### Top-level functions

```go
// One-shot queries
Run(ctx, prompt) (string, error)
RunWithOptions(ctx, prompt, opts) (string, error)
QueryText(ctx, prompt, opts) (string, error)
QuerySync(ctx, prompt, opts) ([]Message, error)

// Streaming query
Query(ctx, prompt, opts) (<-chan Message, <-chan error)
```

### Client

```go
client := sdk.NewClient(opts)
client.Connect() error
client.Query(prompt) error
client.Messages() <-chan Message
client.Errors() <-chan error
client.Close() error
client.Wait() error
client.Interrupt() error
client.GetSessionID() string
client.SetModel(model) error
client.SetPermissionMode(mode) error
client.SendControl(subtype, data, timeout) (*ControlResponse, error)
```

### Message types

| Type | Description |
|------|-------------|
| `UserMessage` | User input with content blocks |
| `AssistantMessage` | Claude response (text, tool use, thinking) |
| `SystemMessage` | System-level communications |
| `ResultMessage` | Execution completion with cost/usage metrics |
| `StreamEvent` | Streaming partial messages |
| `ControlRequest` | Control protocol request from CLI |

### Content block types

| Type | Description |
|------|-------------|
| `text` | Text content |
| `thinking` | Claude's reasoning |
| `tool_use` | Tool invocation (name, input, ID) |
| `tool_result` | Tool execution result |

### Configuration (`AgentOptions`)

```go
&sdk.AgentOptions{
    Model:          "claude-sonnet-4-5-20250929",
    MaxTurns:       10,
    MaxBudgetUSD:   1.0,
    SystemPrompt:   "You are a helpful assistant.",
    PermissionMode: sdk.PermissionDefault,
    AllowedTools:   []string{"Read", "Grep", "Glob"},
    MCPServers:     map[string]interface{}{},
    Plugins:        []sdk.PluginConfig{},
    Hooks:          map[string][]sdk.HookMatcher{},
    Cwd:            "/path/to/project",
}
```

### Permission modes

| Mode | Description |
|------|-------------|
| `PermissionDefault` | Ask for each action |
| `PermissionAcceptEdits` | Auto-accept file edits |
| `PermissionPlan` | Planning mode only |
| `PermissionBypass` | Accept all actions |

### Hook system

```go
// Built-in hooks
sdk.BlockDangerousBash()                        // Block rm -rf, etc.
sdk.BlockWriteToPath("/etc", "/usr")            // Block writes to paths
sdk.LogToolUse(loggerFunc)                      // Log tool invocations
sdk.OnError(handlerFunc)                        // Handle tool errors
sdk.CaptureLearnings(onLearningFunc)            // Capture learning markers

// Hook responses
sdk.AllowHook()                                 // Permit tool use
sdk.DenyHook(reason)                            // Block with reason
sdk.DenyWithMessage(reason, userMessage)        // Block with user feedback
sdk.ContinueHook()                              // No opinion, continue
sdk.StopHook(reason)                            // Stop execution
sdk.AddContextHook(message)                     // Inject context

// Hook events
sdk.HookPreToolUse                              // Before tool execution
sdk.HookPostToolUse                             // After tool execution
sdk.HookPostToolUseFailure                      // After tool failure
sdk.HookUserPromptSubmit                        // User prompt submitted
sdk.HookSubagentStart                           // Subagent spawned
sdk.HookPermissionRequest                       // Permission requested
sdk.HookNotification                            // Notification received
sdk.HookStop                                    // Session stopping
```

### Error types

All errors embed `SDKError` and support `errors.Is`/`errors.As`:

| Error | Description |
|-------|-------------|
| `CLINotFoundError` | Claude CLI not installed |
| `CLIConnectionError` | Connection failure |
| `ProcessError` | CLI exited with error (includes exit code, stderr) |
| `JSONDecodeError` | JSON parsing failed |
| `MessageParseError` | Message type parsing failed |
| `HookError` | Hook execution failed |
| `TimeoutError` | Operation timed out |

### Message parsing utilities

```go
sdk.ParseMessage(data) (Message, error)
sdk.ExtractText(msg) string
sdk.ExtractToolUse(assistantMsg) []ContentBlock
sdk.ExtractToolResults(msg) []ContentBlock
sdk.IsControlMessage(msg) bool
sdk.IsResultMessage(msg) bool
sdk.GetMessageCost(msg) *CostInfo
```

## Architecture

```
claude-sdk-go/
├── client.go        # Core Client — connection, message routing, control requests
├── transport.go     # SubprocessTransport — CLI subprocess management
├── types.go         # Message types, content blocks, configuration structs
├── parser.go        # JSON message parsing and content extraction
├── hooks.go         # Hook system, matchers, built-in hook implementations
├── query.go         # Simple query interface (Run, QuerySync, QueryText)
├── errors.go        # Typed error hierarchy with Unwrap() support
├── go.mod           # Module definition
└── LICENSE          # MIT License
```

### Communication flow

```
Go Application
    ↓ Query(prompt)
Client
    ↓ WriteJSON(message)
SubprocessTransport
    ↓ stdin
Claude Code CLI (subprocess)
    ↓ stdout (JSON lines)
SubprocessTransport
    ↓ Read() channel
Client
    ↓ Messages() channel
Go Application
```

## License

MIT License. See [LICENSE](LICENSE) for details.
