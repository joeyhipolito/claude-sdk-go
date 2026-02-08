package claudesdk

import (
	"context"
	"os/exec"
)

// Query provides a simple one-shot query interface
// This mirrors the Python SDK's query() function
func Query(ctx context.Context, prompt string, opts *AgentOptions) (<-chan Message, <-chan error) {
	messages := make(chan Message, 100)
	errors := make(chan error, 10)

	go func() {
		defer close(messages)
		defer close(errors)

		if opts == nil {
			opts = &AgentOptions{}
		}

		// Build command for non-streaming mode
		cliPath := opts.CLIPath
		if cliPath == "" {
			cliPath = "claude"
		}

		args := []string{
			"--output-format", "stream-json",
			"--print",
			"--verbose", // Required for stream-json with --print
		}

		// Add options
		if opts.Model != "" {
			args = append(args, "--model", opts.Model)
		}

		if opts.MaxTurns > 0 {
			args = append(args, "--max-turns", string(rune(opts.MaxTurns)))
		}

		if opts.PermissionMode == PermissionAcceptEdits || opts.PermissionMode == PermissionBypass {
			args = append(args, "--dangerously-skip-permissions")
		}

		if sp, ok := opts.SystemPrompt.(string); ok && sp != "" {
			args = append(args, "--system-prompt", sp)
		}

		// Add prompt
		args = append(args, "--", prompt)

		cmd := exec.CommandContext(ctx, cliPath, args...)

		if opts.Cwd != "" {
			cmd.Dir = opts.Cwd
		}

		// Get stdout pipe
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			errors <- NewCLIConnectionError(err)
			return
		}

		// Start command
		if err := cmd.Start(); err != nil {
			errors <- NewCLIConnectionError(err)
			return
		}

		// Read messages
		transport := &SubprocessTransport{
			stdout:   stdout,
			messages: make(chan []byte, 100),
			errors:   make(chan error, 10),
			done:     make(chan struct{}),
		}

		go transport.readStdout()

		for {
			select {
			case <-ctx.Done():
				cmd.Process.Kill()
				return
			case data, ok := <-transport.messages:
				if !ok {
					// Wait for command to finish
					cmd.Wait()
					return
				}

				msg, err := ParseMessage(data)
				if err != nil {
					errors <- err
					continue
				}

				messages <- msg
			case err := <-transport.errors:
				errors <- err
			}
		}
	}()

	return messages, errors
}

// QuerySync provides a synchronous query that collects all messages
func QuerySync(ctx context.Context, prompt string, opts *AgentOptions) ([]Message, error) {
	messages, errors := Query(ctx, prompt, opts)

	var result []Message
	var lastErr error

	for {
		select {
		case msg, ok := <-messages:
			if !ok {
				if lastErr != nil {
					return result, lastErr
				}
				return result, nil
			}
			result = append(result, msg)

		case err, ok := <-errors:
			if ok && err != nil {
				lastErr = err
			}
		}
	}
}

// QueryText is a convenience function that returns just the text response
func QueryText(ctx context.Context, prompt string, opts *AgentOptions) (string, error) {
	messages, err := QuerySync(ctx, prompt, opts)
	if err != nil {
		return "", err
	}

	var text string
	for _, msg := range messages {
		text += ExtractText(msg)
	}

	return text, nil
}

// Run executes a task with default options
// This is the simplest interface for running a task
func Run(ctx context.Context, prompt string) (string, error) {
	return QueryText(ctx, prompt, nil)
}

// RunWithOptions executes a task with custom options
func RunWithOptions(ctx context.Context, prompt string, opts *AgentOptions) (string, error) {
	return QueryText(ctx, prompt, opts)
}
