package claudesdk

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
)

// Transport is the interface for CLI communication
type Transport interface {
	Start(ctx context.Context) error
	Write(data []byte) error
	Read() <-chan []byte
	Errors() <-chan error
	Close() error
	Wait() error
}

// SubprocessTransport communicates with Claude CLI via subprocess
type SubprocessTransport struct {
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	stdout    io.ReadCloser
	stderr    io.ReadCloser
	messages  chan []byte
	errors    chan error
	done      chan struct{}
	writeMu   sync.Mutex
	closed    bool
	exitError error
	stderrBuf []byte
	stderrCb  func(string)
}

// TransportOptions configures the subprocess transport
type TransportOptions struct {
	CLIPath        string
	Cwd            string
	Streaming      bool
	Args           []string
	StderrCallback func(string)
	Env            []string
}

// NewSubprocessTransport creates a new subprocess transport
func NewSubprocessTransport(opts *TransportOptions) *SubprocessTransport {
	return &SubprocessTransport{
		messages: make(chan []byte, 100),
		errors:   make(chan error, 10),
		done:     make(chan struct{}),
		stderrCb: opts.StderrCallback,
	}
}

// buildCommand constructs the CLI command with arguments
func (t *SubprocessTransport) buildCommand(ctx context.Context, opts *TransportOptions, agentOpts *AgentOptions) *exec.Cmd {
	cliPath := opts.CLIPath
	if cliPath == "" {
		cliPath = "claude"
	}

	args := []string{
		"--output-format", "stream-json",
	}

	if opts.Streaming {
		args = append(args, "--input-format", "stream-json")
	}

	// Add agent options as flags
	if agentOpts != nil {
		if agentOpts.Model != "" {
			args = append(args, "--model", agentOpts.Model)
		}

		if agentOpts.MaxTurns > 0 {
			args = append(args, "--max-turns", fmt.Sprintf("%d", agentOpts.MaxTurns))
		}

		if agentOpts.MaxBudgetUSD > 0 {
			args = append(args, "--max-budget-usd", fmt.Sprintf("%.4f", agentOpts.MaxBudgetUSD))
		}

		if agentOpts.PermissionMode != "" {
			switch agentOpts.PermissionMode {
			case PermissionAcceptEdits:
				args = append(args, "--dangerously-skip-permissions")
			case PermissionBypass:
				args = append(args, "--dangerously-skip-permissions")
			}
		}

		if len(agentOpts.AllowedTools) > 0 {
			for _, tool := range agentOpts.AllowedTools {
				args = append(args, "--allowedTools", tool)
			}
		}

		if agentOpts.SystemPrompt != nil {
			if sp, ok := agentOpts.SystemPrompt.(string); ok {
				args = append(args, "--system-prompt", sp)
			}
		}
	}

	// Add any additional args
	args = append(args, opts.Args...)

	cmd := exec.CommandContext(ctx, cliPath, args...)

	// Set working directory
	if opts.Cwd != "" {
		cmd.Dir = opts.Cwd
	} else if agentOpts != nil && agentOpts.Cwd != "" {
		cmd.Dir = agentOpts.Cwd
	}

	// Set environment
	cmd.Env = os.Environ()
	cmd.Env = append(cmd.Env, "CLAUDE_CODE_ENTRYPOINT=sdk")
	cmd.Env = append(cmd.Env, opts.Env...)

	return cmd
}

// Start initializes and starts the subprocess
func (t *SubprocessTransport) Start(ctx context.Context) error {
	return t.StartWithOptions(ctx, &TransportOptions{Streaming: true}, nil)
}

// StartWithOptions starts with custom options
func (t *SubprocessTransport) StartWithOptions(ctx context.Context, opts *TransportOptions, agentOpts *AgentOptions) error {
	t.cmd = t.buildCommand(ctx, opts, agentOpts)

	var err error

	// Setup stdin
	t.stdin, err = t.cmd.StdinPipe()
	if err != nil {
		return NewCLIConnectionError(err)
	}

	// Setup stdout
	t.stdout, err = t.cmd.StdoutPipe()
	if err != nil {
		return NewCLIConnectionError(err)
	}

	// Setup stderr
	t.stderr, err = t.cmd.StderrPipe()
	if err != nil {
		return NewCLIConnectionError(err)
	}

	// Start the process
	if err := t.cmd.Start(); err != nil {
		if os.IsNotExist(err) {
			return NewCLINotFoundError(opts.CLIPath)
		}
		return NewCLIConnectionError(err)
	}

	// Start reading stdout
	go t.readStdout()

	// Start reading stderr
	go t.readStderr()

	return nil
}

// readStdout reads JSON messages from stdout
func (t *SubprocessTransport) readStdout() {
	defer close(t.messages)

	scanner := bufio.NewScanner(t.stdout)
	// Increase buffer size for large messages (agent output can be very large)
	const maxBuf = 10 * 1024 * 1024 // 10MB
	buf := make([]byte, 0, maxBuf)
	scanner.Buffer(buf, maxBuf)

	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}

		// Make a copy since scanner reuses the buffer
		msg := make([]byte, len(line))
		copy(msg, line)

		select {
		case t.messages <- msg:
		case <-t.done:
			return
		}
	}

	if err := scanner.Err(); err != nil {
		select {
		case t.errors <- NewJSONDecodeError("", err):
		case <-t.done:
		}
	}
}

// readStderr reads error output
func (t *SubprocessTransport) readStderr() {
	scanner := bufio.NewScanner(t.stderr)
	for scanner.Scan() {
		line := scanner.Text()
		t.stderrBuf = append(t.stderrBuf, []byte(line+"\n")...)
		if t.stderrCb != nil {
			t.stderrCb(line)
		}
	}
}

// Write sends data to the CLI stdin
func (t *SubprocessTransport) Write(data []byte) error {
	t.writeMu.Lock()
	defer t.writeMu.Unlock()

	if t.closed {
		return fmt.Errorf("transport is closed")
	}

	if t.exitError != nil {
		return t.exitError
	}

	// Append newline if not present
	if len(data) > 0 && data[len(data)-1] != '\n' {
		data = append(data, '\n')
	}

	_, err := t.stdin.Write(data)
	return err
}

// WriteJSON sends a JSON object to the CLI
func (t *SubprocessTransport) WriteJSON(v interface{}) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return t.Write(data)
}

// Read returns the channel for receiving messages
func (t *SubprocessTransport) Read() <-chan []byte {
	return t.messages
}

// Errors returns the channel for receiving errors
func (t *SubprocessTransport) Errors() <-chan error {
	return t.errors
}

// Close closes the transport
func (t *SubprocessTransport) Close() error {
	t.writeMu.Lock()
	if t.closed {
		t.writeMu.Unlock()
		return nil
	}
	t.closed = true
	t.writeMu.Unlock()

	close(t.done)

	// Close stdin to signal EOF to CLI
	if t.stdin != nil {
		t.stdin.Close()
	}

	return nil
}

// Wait waits for the process to exit
func (t *SubprocessTransport) Wait() error {
	if t.cmd == nil {
		return nil
	}

	err := t.cmd.Wait()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			t.exitError = NewProcessError(exitErr.ExitCode(), string(t.stderrBuf))
			return t.exitError
		}
		return err
	}
	return nil
}

// Interrupt sends an interrupt signal to the process
func (t *SubprocessTransport) Interrupt() error {
	if t.cmd == nil || t.cmd.Process == nil {
		return nil
	}
	return t.cmd.Process.Signal(os.Interrupt)
}

// Kill forcefully terminates the process
func (t *SubprocessTransport) Kill() error {
	if t.cmd == nil || t.cmd.Process == nil {
		return nil
	}
	return t.cmd.Process.Kill()
}

// findCLI locates the Claude CLI binary
func findCLI(customPath string) (string, error) {
	if customPath != "" {
		if _, err := os.Stat(customPath); err == nil {
			return customPath, nil
		}
		return "", NewCLINotFoundError(customPath)
	}

	// Try common locations
	paths := []string{
		"claude",
		"/usr/local/bin/claude",
		"/opt/homebrew/bin/claude",
	}

	// Add home directory paths
	if home, err := os.UserHomeDir(); err == nil {
		paths = append(paths,
			filepath.Join(home, ".local", "bin", "claude"),
			filepath.Join(home, ".claude", "bin", "claude"),
		)
	}

	for _, path := range paths {
		if fullPath, err := exec.LookPath(path); err == nil {
			return fullPath, nil
		}
	}

	return "", NewCLINotFoundError("")
}
