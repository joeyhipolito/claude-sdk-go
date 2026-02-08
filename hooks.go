package claudesdk

import (
	"strings"
)

// Hook event types
const (
	HookPreToolUse         = "PreToolUse"
	HookPostToolUse        = "PostToolUse"
	HookPostToolUseFailure = "PostToolUseFailure"
	HookUserPromptSubmit   = "UserPromptSubmit"
	HookSubagentStart      = "SubagentStart"
	HookPermissionRequest  = "PermissionRequest"
	HookNotification       = "Notification"
	HookStop               = "Stop"
)

// Permission decisions
const (
	PermissionAllow = "allow"
	PermissionDeny  = "deny"
)

// NewHookMatcher creates a new hook matcher for a specific tool
func NewHookMatcher(toolName string, hooks ...HookFunc) HookMatcher {
	return HookMatcher{
		Matcher: toolName,
		Hooks:   hooks,
	}
}

// AllToolsMatcher creates a matcher that matches all tools
func AllToolsMatcher(hooks ...HookFunc) HookMatcher {
	return HookMatcher{
		Matcher: "*",
		Hooks:   hooks,
	}
}

// AllowHook returns a hook output that allows the operation
func AllowHook() *HookOutput {
	return &HookOutput{
		HookSpecificOutput: &HookSpecificOutput{
			PermissionDecision: PermissionAllow,
		},
	}
}

// DenyHook returns a hook output that denies the operation
func DenyHook(reason string) *HookOutput {
	return &HookOutput{
		HookSpecificOutput: &HookSpecificOutput{
			PermissionDecision:       PermissionDeny,
			PermissionDecisionReason: reason,
		},
	}
}

// DenyWithMessage returns a hook output that denies with a user-visible message
func DenyWithMessage(reason, message string) *HookOutput {
	return &HookOutput{
		HookSpecificOutput: &HookSpecificOutput{
			PermissionDecision:       PermissionDeny,
			PermissionDecisionReason: reason,
		},
		SystemMessage: message,
	}
}

// ContinueHook returns a hook output that allows continuation
func ContinueHook() *HookOutput {
	cont := true
	return &HookOutput{
		Continue: &cont,
	}
}

// StopHook returns a hook output that stops execution
func StopHook(reason string) *HookOutput {
	cont := false
	return &HookOutput{
		Continue:   &cont,
		StopReason: reason,
	}
}

// AddContextHook returns a hook output that adds context to the conversation
func AddContextHook(message string) *HookOutput {
	return &HookOutput{
		SystemMessage: message,
	}
}

// PreToolUseHooks is a helper to create PreToolUse hook configuration
func PreToolUseHooks(matchers ...HookMatcher) map[string][]HookMatcher {
	return map[string][]HookMatcher{
		HookPreToolUse: matchers,
	}
}

// PostToolUseHooks is a helper to create PostToolUse hook configuration
func PostToolUseHooks(matchers ...HookMatcher) map[string][]HookMatcher {
	return map[string][]HookMatcher{
		HookPostToolUse: matchers,
	}
}

// MergeHooks combines multiple hook configurations
func MergeHooks(hookMaps ...map[string][]HookMatcher) map[string][]HookMatcher {
	result := make(map[string][]HookMatcher)
	for _, hooks := range hookMaps {
		for eventType, matchers := range hooks {
			result[eventType] = append(result[eventType], matchers...)
		}
	}
	return result
}

// Common hook functions

// BlockDangerousBash creates a hook that blocks dangerous bash commands
func BlockDangerousBash() HookFunc {
	dangerous := []string{
		"rm -rf",
		"sudo ",
		"chmod 777",
		"> /dev/",
		"mkfs",
		"dd if=",
		":(){:|:&};:",
	}

	return func(input *HookInput, toolUseID string, ctx *HookContext) (*HookOutput, error) {
		if input.ToolName != "Bash" {
			return AllowHook(), nil
		}

		command, ok := input.ToolInput["command"].(string)
		if !ok {
			return AllowHook(), nil
		}

		for _, pattern := range dangerous {
			if strings.Contains(command, pattern) {
				return DenyWithMessage(
					"Dangerous bash command blocked",
					"Blocked: "+pattern,
				), nil
			}
		}

		return AllowHook(), nil
	}
}

// BlockWriteToPath creates a hook that blocks writes to specific paths
func BlockWriteToPath(blockedPaths ...string) HookFunc {
	return func(input *HookInput, toolUseID string, ctx *HookContext) (*HookOutput, error) {
		if input.ToolName != "Write" && input.ToolName != "Edit" {
			return AllowHook(), nil
		}

		filePath, ok := input.ToolInput["file_path"].(string)
		if !ok {
			return AllowHook(), nil
		}

		for _, blocked := range blockedPaths {
			if strings.HasPrefix(filePath, blocked) {
				return DenyWithMessage(
					"Write to protected path blocked",
					"Cannot write to: "+blocked,
				), nil
			}
		}

		return AllowHook(), nil
	}
}

// LogToolUse creates a hook that logs all tool usage
func LogToolUse(logger func(toolName, toolUseID string, input map[string]interface{})) HookFunc {
	return func(input *HookInput, toolUseID string, ctx *HookContext) (*HookOutput, error) {
		logger(input.ToolName, toolUseID, input.ToolInput)
		return AllowHook(), nil
	}
}

// OnError creates a hook that handles errors and adds context
func OnError(handler func(toolName string, err error) string) HookFunc {
	return func(input *HookInput, toolUseID string, ctx *HookContext) (*HookOutput, error) {
		// This would be called on PostToolUseFailure
		// The error would be in the input
		if errStr, ok := input.ToolInput["error"].(string); ok {
			message := handler(input.ToolName, &SDKError{Message: errStr})
			if message != "" {
				return AddContextHook(message), nil
			}
		}
		return ContinueHook(), nil
	}
}

// CaptureLearnings creates a hook that captures learning markers from output
func CaptureLearnings(onLearning func(learning string)) HookFunc {
	markers := []string{"LEARNING:", "TIL:", "NOTE:", "INSIGHT:"}

	return func(input *HookInput, toolUseID string, ctx *HookContext) (*HookOutput, error) {
		// Check if this is output that might contain learnings
		output, ok := input.ToolInput["output"].(string)
		if !ok {
			return ContinueHook(), nil
		}

		for _, marker := range markers {
			if idx := strings.Index(output, marker); idx >= 0 {
				// Extract the learning (rest of the line)
				rest := output[idx+len(marker):]
				if newline := strings.Index(rest, "\n"); newline >= 0 {
					rest = rest[:newline]
				}
				onLearning(strings.TrimSpace(rest))
			}
		}

		return ContinueHook(), nil
	}
}
