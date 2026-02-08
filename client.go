package claudesdk

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// Client provides an interface to communicate with Claude Code CLI
type Client struct {
	transport      *SubprocessTransport
	options        *AgentOptions
	hooks          map[string][]HookMatcher
	hookCallbacks  map[string]HookFunc
	pendingControl map[string]chan *ControlResponse
	messages       chan Message
	errors         chan error
	ctx            context.Context
	cancel         context.CancelFunc
	wg             sync.WaitGroup
	mu             sync.RWMutex
	requestID      uint64
	connected      bool
	sessionID      string
}

// NewClient creates a new SDK client
func NewClient(opts *AgentOptions) *Client {
	if opts == nil {
		opts = &AgentOptions{}
	}

	ctx, cancel := context.WithCancel(context.Background())

	return &Client{
		options:        opts,
		hooks:          opts.Hooks,
		hookCallbacks:  make(map[string]HookFunc),
		pendingControl: make(map[string]chan *ControlResponse),
		messages:       make(chan Message, 100),
		errors:         make(chan error, 10),
		ctx:            ctx,
		cancel:         cancel,
	}
}

// Connect establishes connection to the CLI
func (c *Client) Connect() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.connected {
		return nil
	}

	// Create transport
	c.transport = NewSubprocessTransport(&TransportOptions{
		CLIPath:   c.options.CLIPath,
		Cwd:       c.options.Cwd,
		Streaming: true,
	})

	// Start the subprocess
	if err := c.transport.StartWithOptions(c.ctx, &TransportOptions{
		CLIPath:   c.options.CLIPath,
		Cwd:       c.options.Cwd,
		Streaming: true,
	}, c.options); err != nil {
		return err
	}

	// Register hook callbacks
	c.registerHookCallbacks()

	// Start message reader
	c.wg.Add(1)
	go c.readMessages()

	c.connected = true
	return nil
}

// registerHookCallbacks converts hook matchers to callback IDs
func (c *Client) registerHookCallbacks() {
	for eventType, matchers := range c.hooks {
		for _, matcher := range matchers {
			for i, hook := range matcher.Hooks {
				callbackID := fmt.Sprintf("%s_%s_%d", eventType, matcher.Matcher, i)
				c.hookCallbacks[callbackID] = hook
			}
		}
	}
}

// readMessages reads and routes messages from the transport
func (c *Client) readMessages() {
	defer c.wg.Done()

	for {
		select {
		case <-c.ctx.Done():
			return
		case data, ok := <-c.transport.Read():
			if !ok {
				return
			}

			msg, err := ParseMessage(data)
			if err != nil {
				c.errors <- err
				continue
			}

			// Route the message
			c.routeMessage(msg, data)

		case err := <-c.transport.Errors():
			c.errors <- err
		}
	}
}

// routeMessage routes a message to the appropriate handler
func (c *Client) routeMessage(msg Message, rawData []byte) {
	switch m := msg.(type) {
	case *ControlRequest:
		// Handle control request from CLI
		go c.handleControlRequest(m, rawData)

	case *ControlResponse:
		// Match to pending request
		c.mu.RLock()
		ch, ok := c.pendingControl[m.RequestID]
		c.mu.RUnlock()
		if ok {
			ch <- m
		}

	case *SystemMessage:
		// Extract session ID from init message
		if m.Subtype == "init" {
			if sid, ok := m.Data["session_id"].(string); ok {
				c.sessionID = sid
			}
		}
		c.messages <- msg

	default:
		// Regular message
		c.messages <- msg
	}
}

// handleControlRequest handles incoming control requests from CLI
func (c *Client) handleControlRequest(req *ControlRequest, rawData []byte) {
	var response interface{}
	var err error

	switch req.Subtype {
	case "hook_callback":
		response, err = c.handleHookCallback(req)
	case "can_use_tool":
		response, err = c.handleCanUseTool(req)
	default:
		err = fmt.Errorf("unknown control request subtype: %s", req.Subtype)
	}

	// Send response
	resp := map[string]interface{}{
		"type":       "control_response",
		"request_id": req.RequestID,
	}

	if err != nil {
		resp["success"] = false
		resp["error"] = err.Error()
	} else {
		resp["success"] = true
		if response != nil {
			resp["data"] = response
		}
	}

	c.transport.WriteJSON(resp)
}

// handleHookCallback processes a hook callback request
func (c *Client) handleHookCallback(req *ControlRequest) (interface{}, error) {
	var data struct {
		CallbackID string                 `json:"callback_id"`
		Input      map[string]interface{} `json:"input"`
		ToolUseID  string                 `json:"tool_use_id"`
	}

	if err := json.Unmarshal(req.Data, &data); err != nil {
		return nil, err
	}

	callback, ok := c.hookCallbacks[data.CallbackID]
	if !ok {
		return nil, fmt.Errorf("unknown callback ID: %s", data.CallbackID)
	}

	// Convert input
	input := &HookInput{
		ToolName:  data.Input["tool_name"].(string),
		ToolInput: data.Input["tool_input"].(map[string]interface{}),
	}

	ctx := &HookContext{
		SessionID: c.sessionID,
		Cwd:       c.options.Cwd,
	}

	output, err := callback(input, data.ToolUseID, ctx)
	if err != nil {
		return nil, err
	}

	return output, nil
}

// handleCanUseTool processes a tool permission request
func (c *Client) handleCanUseTool(req *ControlRequest) (interface{}, error) {
	// Default: allow all tools
	return map[string]interface{}{
		"allow": true,
	}, nil
}

// Query sends a query to Claude and returns a channel for responses
func (c *Client) Query(prompt string) error {
	if !c.connected {
		if err := c.Connect(); err != nil {
			return err
		}
	}

	msg := map[string]interface{}{
		"type": "user",
		"message": map[string]interface{}{
			"role": "user",
			"content": []map[string]interface{}{
				{"type": "text", "text": prompt},
			},
		},
	}

	return c.transport.WriteJSON(msg)
}

// Messages returns the channel for receiving messages
func (c *Client) Messages() <-chan Message {
	return c.messages
}

// Errors returns the channel for receiving errors
func (c *Client) Errors() <-chan error {
	return c.errors
}

// SendControl sends a control request and waits for response
func (c *Client) SendControl(subtype string, data interface{}, timeout time.Duration) (*ControlResponse, error) {
	reqID := fmt.Sprintf("req_%d", atomic.AddUint64(&c.requestID, 1))

	// Create response channel
	respCh := make(chan *ControlResponse, 1)
	c.mu.Lock()
	c.pendingControl[reqID] = respCh
	c.mu.Unlock()

	defer func() {
		c.mu.Lock()
		delete(c.pendingControl, reqID)
		c.mu.Unlock()
	}()

	// Send request
	req := map[string]interface{}{
		"type":       "control",
		"request_id": reqID,
		"subtype":    subtype,
	}
	if data != nil {
		req["data"] = data
	}

	if err := c.transport.WriteJSON(req); err != nil {
		return nil, err
	}

	// Wait for response
	if timeout == 0 {
		timeout = 30 * time.Second
	}

	select {
	case resp := <-respCh:
		return resp, nil
	case <-time.After(timeout):
		return nil, NewTimeoutError(subtype)
	case <-c.ctx.Done():
		return nil, c.ctx.Err()
	}
}

// Interrupt sends an interrupt signal to stop the current operation
func (c *Client) Interrupt() error {
	_, err := c.SendControl("interrupt", nil, 5*time.Second)
	return err
}

// SetModel changes the model for subsequent queries
func (c *Client) SetModel(model string) error {
	_, err := c.SendControl("set_model", map[string]string{"model": model}, 5*time.Second)
	return err
}

// SetPermissionMode changes the permission mode
func (c *Client) SetPermissionMode(mode PermissionMode) error {
	_, err := c.SendControl("set_permission_mode", map[string]string{"mode": string(mode)}, 5*time.Second)
	return err
}

// Close closes the client connection
func (c *Client) Close() error {
	c.mu.Lock()
	if !c.connected {
		c.mu.Unlock()
		return nil
	}
	c.connected = false
	c.mu.Unlock()

	c.cancel()

	if c.transport != nil {
		c.transport.Close()
	}

	c.wg.Wait()

	close(c.messages)
	close(c.errors)

	return nil
}

// Wait waits for the CLI process to complete
func (c *Client) Wait() error {
	if c.transport == nil {
		return nil
	}
	return c.transport.Wait()
}

// GetSessionID returns the current session ID
func (c *Client) GetSessionID() string {
	return c.sessionID
}
