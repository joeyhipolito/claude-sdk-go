package claudesdk

import (
	"fmt"
)

// SDKError is the base error type for all SDK errors
type SDKError struct {
	Message string
	Cause   error
}

func (e *SDKError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Cause)
	}
	return e.Message
}

func (e *SDKError) Unwrap() error {
	return e.Cause
}

// CLINotFoundError is returned when Claude CLI is not installed
type CLINotFoundError struct {
	SDKError
	CLIPath string
}

func NewCLINotFoundError(path string) *CLINotFoundError {
	msg := "Claude Code CLI not found"
	if path != "" {
		msg = fmt.Sprintf("Claude Code CLI not found at: %s", path)
	}
	return &CLINotFoundError{
		SDKError: SDKError{Message: msg},
		CLIPath:  path,
	}
}

// CLIConnectionError is returned when connection to CLI fails
type CLIConnectionError struct {
	SDKError
}

func NewCLIConnectionError(cause error) *CLIConnectionError {
	return &CLIConnectionError{
		SDKError: SDKError{
			Message: "Failed to connect to Claude Code CLI",
			Cause:   cause,
		},
	}
}

// ProcessError is returned when the CLI process fails
type ProcessError struct {
	SDKError
	ExitCode int
	Stderr   string
}

func NewProcessError(exitCode int, stderr string) *ProcessError {
	msg := fmt.Sprintf("CLI process exited with code %d", exitCode)
	if stderr != "" {
		msg = fmt.Sprintf("%s: %s", msg, stderr)
	}
	return &ProcessError{
		SDKError: SDKError{Message: msg},
		ExitCode: exitCode,
		Stderr:   stderr,
	}
}

// JSONDecodeError is returned when JSON parsing fails
type JSONDecodeError struct {
	SDKError
	Line string
}

func NewJSONDecodeError(line string, cause error) *JSONDecodeError {
	return &JSONDecodeError{
		SDKError: SDKError{
			Message: fmt.Sprintf("Failed to decode JSON from CLI output: %s", line),
			Cause:   cause,
		},
		Line: line,
	}
}

// MessageParseError is returned when message parsing fails
type MessageParseError struct {
	SDKError
	Data map[string]interface{}
}

func NewMessageParseError(msg string, data map[string]interface{}) *MessageParseError {
	return &MessageParseError{
		SDKError: SDKError{Message: msg},
		Data:     data,
	}
}

// HookError is returned when a hook fails
type HookError struct {
	SDKError
	HookName  string
	ToolUseID string
}

func NewHookError(hookName, toolUseID string, cause error) *HookError {
	return &HookError{
		SDKError: SDKError{
			Message: fmt.Sprintf("Hook %s failed for tool use %s", hookName, toolUseID),
			Cause:   cause,
		},
		HookName:  hookName,
		ToolUseID: toolUseID,
	}
}

// TimeoutError is returned when an operation times out
type TimeoutError struct {
	SDKError
	Operation string
}

func NewTimeoutError(operation string) *TimeoutError {
	return &TimeoutError{
		SDKError:  SDKError{Message: fmt.Sprintf("Operation timed out: %s", operation)},
		Operation: operation,
	}
}
