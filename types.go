// Package claudesdk provides a Go SDK for communicating with Claude Code CLI.
// This mirrors the Python claude-agent-sdk architecture.
package claudesdk

import (
	"encoding/json"
	"time"
)

// Message types
const (
	MessageTypeUser      = "user"
	MessageTypeAssistant = "assistant"
	MessageTypeSystem    = "system"
	MessageTypeResult    = "result"
	MessageTypeStream    = "stream_event"
)

// Content block types
const (
	BlockTypeText       = "text"
	BlockTypeThinking   = "thinking"
	BlockTypeToolUse    = "tool_use"
	BlockTypeToolResult = "tool_result"
)

// Message is the interface for all message types
type Message interface {
	GetType() string
}

// UserMessage represents a user input message
type UserMessage struct {
	Type            string         `json:"type"`
	UUID            string         `json:"uuid,omitempty"`
	Content         []ContentBlock `json:"content"`
	ParentToolUseID string         `json:"parent_tool_use_id,omitempty"`
}

func (m *UserMessage) GetType() string { return MessageTypeUser }

// AssistantMessage represents a Claude response
type AssistantMessage struct {
	Type            string                 `json:"type"`
	UUID            string                 `json:"uuid,omitempty"`
	Message         *AssistantMessageInner `json:"message,omitempty"`          // Nested message from CLI
	Content         []ContentBlock         `json:"content,omitempty"`          // Direct content (legacy)
	Model           string                 `json:"model,omitempty"`
	ParentToolUseID string                 `json:"parent_tool_use_id,omitempty"`
	SessionID       string                 `json:"session_id,omitempty"`
	Error           string                 `json:"error,omitempty"`
}

// AssistantMessageInner is the nested message structure from Claude CLI
type AssistantMessageInner struct {
	ID         string         `json:"id,omitempty"`
	Type       string         `json:"type,omitempty"`
	Role       string         `json:"role,omitempty"`
	Model      string         `json:"model,omitempty"`
	Content    []ContentBlock `json:"content"`
	StopReason string         `json:"stop_reason,omitempty"`
}

func (m *AssistantMessage) GetType() string { return MessageTypeAssistant }

// GetContent returns content from either nested or direct format
func (m *AssistantMessage) GetContent() []ContentBlock {
	if m.Message != nil && len(m.Message.Content) > 0 {
		return m.Message.Content
	}
	return m.Content
}

// SystemMessage represents system-level communications
type SystemMessage struct {
	Type    string                 `json:"type"`
	Subtype string                 `json:"subtype,omitempty"`
	Data    map[string]interface{} `json:"data,omitempty"`
}

func (m *SystemMessage) GetType() string { return MessageTypeSystem }

// ResultMessage represents execution completion with metadata
type ResultMessage struct {
	Type          string          `json:"type"`
	Subtype       string          `json:"subtype,omitempty"`
	SessionID     string          `json:"session_id,omitempty"`
	DurationMs    int64           `json:"duration_ms,omitempty"`
	DurationAPIMs int64           `json:"duration_api_ms,omitempty"`
	NumTurns      int             `json:"num_turns,omitempty"`
	Cost          *CostInfo       `json:"cost,omitempty"`
	Usage         *UsageInfo      `json:"usage,omitempty"`
	Result        json.RawMessage `json:"result,omitempty"`
	ErrorCode     string          `json:"error_code,omitempty"`
	ErrorMessage  string          `json:"error_message,omitempty"`
}

func (m *ResultMessage) GetType() string { return MessageTypeResult }

// StreamEvent represents a streaming partial message
type StreamEvent struct {
	Type            string `json:"type"`
	UUID            string `json:"uuid,omitempty"`
	SessionID       string `json:"session_id,omitempty"`
	Event           string `json:"event,omitempty"`
	Content         string `json:"content,omitempty"`
	ParentToolUseID string `json:"parent_tool_use_id,omitempty"`
}

func (m *StreamEvent) GetType() string { return MessageTypeStream }

// ContentBlock represents a content block within a message
type ContentBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text,omitempty"`
	ID        string          `json:"id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Input     json.RawMessage `json:"input,omitempty"`
	Content   string          `json:"content,omitempty"`
	ToolUseID string          `json:"tool_use_id,omitempty"`
	IsError   bool            `json:"is_error,omitempty"`
	Signature string          `json:"signature,omitempty"`
}

// TextBlock creates a text content block
func TextBlock(text string) ContentBlock {
	return ContentBlock{Type: BlockTypeText, Text: text}
}

// CostInfo contains API cost information
type CostInfo struct {
	InputTokens        int     `json:"input_tokens"`
	OutputTokens       int     `json:"output_tokens"`
	CacheReadTokens    int     `json:"cache_read_tokens,omitempty"`
	CacheCreatedTokens int     `json:"cache_created_tokens,omitempty"`
	TotalCostUSD       float64 `json:"total_cost_usd"`
}

// UsageInfo contains usage statistics
type UsageInfo struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

// AgentOptions configures agent behavior
type AgentOptions struct {
	SystemPrompt   interface{}              `json:"system_prompt,omitempty"`   // string or SystemPromptConfig
	Tools          interface{}              `json:"tools,omitempty"`           // []string or ToolsPreset
	AllowedTools   []string                 `json:"allowed_tools,omitempty"`   // Pre-approved tools
	PermissionMode PermissionMode           `json:"permission_mode,omitempty"`
	MaxTurns       int                      `json:"max_turns,omitempty"`
	MaxBudgetUSD   float64                  `json:"max_budget_usd,omitempty"`
	Model          string                   `json:"model,omitempty"`
	Cwd            string                   `json:"cwd,omitempty"`
	MCPServers     map[string]interface{}   `json:"mcp_servers,omitempty"`
	Hooks          map[string][]HookMatcher `json:"hooks,omitempty"`
	Plugins        []PluginConfig           `json:"plugins,omitempty"`
	SettingSources []string                 `json:"setting_sources,omitempty"`
	IncludePartial bool                     `json:"include_partial_messages,omitempty"`
	CLIPath        string                   `json:"-"` // Not sent to CLI
	Timeout        time.Duration            `json:"-"` // Not sent to CLI
}

// PermissionMode controls how permissions are handled
type PermissionMode string

const (
	PermissionDefault     PermissionMode = "default"
	PermissionAcceptEdits PermissionMode = "acceptEdits"
	PermissionPlan        PermissionMode = "plan"
	PermissionBypass      PermissionMode = "bypassPermissions"
)

// SystemPromptConfig for preset system prompts
type SystemPromptConfig struct {
	Type   string `json:"type"`   // "preset"
	Preset string `json:"preset"` // e.g., "claude_code"
	Append string `json:"append,omitempty"`
}

// ToolsPreset for tool configuration
type ToolsPreset struct {
	Type   string `json:"type"`   // "preset"
	Preset string `json:"preset"` // e.g., "claude_code"
}

// PluginConfig defines a plugin to load
type PluginConfig struct {
	Type string `json:"type"` // "local"
	Path string `json:"path"`
}

// HookMatcher matches tools for hook execution
type HookMatcher struct {
	Matcher string        `json:"matcher"` // Tool name to match
	Hooks   []HookFunc    `json:"-"`       // Callbacks (not serialized)
	Timeout time.Duration `json:"-"`
}

// HookFunc is a callback function for hooks
type HookFunc func(input *HookInput, toolUseID string, ctx *HookContext) (*HookOutput, error)

// HookInput contains the input data for a hook
type HookInput struct {
	ToolName  string                 `json:"tool_name"`
	ToolInput map[string]interface{} `json:"tool_input"`
}

// HookContext provides context to hook callbacks
type HookContext struct {
	SessionID string
	Cwd       string
}

// HookOutput is the response from a hook callback
type HookOutput struct {
	HookSpecificOutput *HookSpecificOutput `json:"hookSpecificOutput,omitempty"`
	SystemMessage      string              `json:"systemMessage,omitempty"`
	Reason             string              `json:"reason,omitempty"`
	Continue           *bool               `json:"continue,omitempty"`
	StopReason         string              `json:"stopReason,omitempty"`
}

// HookSpecificOutput contains hook-specific response data
type HookSpecificOutput struct {
	HookEventName            string `json:"hookEventName,omitempty"`
	PermissionDecision       string `json:"permissionDecision,omitempty"` // "allow" or "deny"
	PermissionDecisionReason string `json:"permissionDecisionReason,omitempty"`
}

// ControlRequest represents a control protocol request
type ControlRequest struct {
	Type      string          `json:"type"` // "control"
	RequestID string          `json:"request_id"`
	Subtype   string          `json:"subtype"`
	Data      json.RawMessage `json:"data,omitempty"`
}

func (m *ControlRequest) GetType() string { return "control" }

// ControlResponse represents a control protocol response
type ControlResponse struct {
	Type      string          `json:"type"` // "control_response"
	RequestID string          `json:"request_id"`
	Success   bool            `json:"success"`
	Data      json.RawMessage `json:"data,omitempty"`
	Error     string          `json:"error,omitempty"`
}

func (m *ControlResponse) GetType() string { return "control_response" }

// AgentDefinition defines a specialized agent
type AgentDefinition struct {
	Name        string   `json:"name,omitempty"`
	Description string   `json:"description"`
	Prompt      string   `json:"prompt"`
	Tools       []string `json:"tools,omitempty"`
	Model       string   `json:"model,omitempty"`
}
