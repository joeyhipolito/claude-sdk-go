package claudesdk

import (
	"encoding/json"
	"fmt"
)

// ParseMessage parses a raw JSON message into a typed Message
func ParseMessage(data []byte) (Message, error) {
	// First, parse to get the type
	var raw map[string]interface{}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, NewJSONDecodeError(string(data), err)
	}

	msgType, ok := raw["type"].(string)
	if !ok {
		return nil, NewMessageParseError("missing 'type' field", raw)
	}

	switch msgType {
	case MessageTypeUser:
		return parseUserMessage(data)
	case MessageTypeAssistant:
		return parseAssistantMessage(data)
	case MessageTypeSystem:
		return parseSystemMessage(data)
	case MessageTypeResult:
		return parseResultMessage(data)
	case MessageTypeStream:
		return parseStreamEvent(data)
	case "control":
		return parseControlRequest(data)
	case "control_response":
		return parseControlResponse(data)
	default:
		return nil, NewMessageParseError(fmt.Sprintf("unknown message type: %s", msgType), raw)
	}
}

func parseUserMessage(data []byte) (*UserMessage, error) {
	var msg UserMessage
	if err := json.Unmarshal(data, &msg); err != nil {
		return nil, err
	}
	return &msg, nil
}

func parseAssistantMessage(data []byte) (*AssistantMessage, error) {
	var msg AssistantMessage
	if err := json.Unmarshal(data, &msg); err != nil {
		return nil, err
	}
	return &msg, nil
}

func parseSystemMessage(data []byte) (*SystemMessage, error) {
	var msg SystemMessage
	if err := json.Unmarshal(data, &msg); err != nil {
		return nil, err
	}
	return &msg, nil
}

func parseResultMessage(data []byte) (*ResultMessage, error) {
	var msg ResultMessage
	if err := json.Unmarshal(data, &msg); err != nil {
		return nil, err
	}
	return &msg, nil
}

func parseStreamEvent(data []byte) (*StreamEvent, error) {
	var msg StreamEvent
	if err := json.Unmarshal(data, &msg); err != nil {
		return nil, err
	}
	return &msg, nil
}

func parseControlRequest(data []byte) (*ControlRequest, error) {
	var msg ControlRequest
	if err := json.Unmarshal(data, &msg); err != nil {
		return nil, err
	}
	return &msg, nil
}

func parseControlResponse(data []byte) (*ControlResponse, error) {
	var msg ControlResponse
	if err := json.Unmarshal(data, &msg); err != nil {
		return nil, err
	}
	return &msg, nil
}

// ExtractText extracts all text content from a message
func ExtractText(msg Message) string {
	switch m := msg.(type) {
	case *AssistantMessage:
		var text string
		// Use GetContent() to handle both nested and direct formats
		for _, block := range m.GetContent() {
			if block.Type == BlockTypeText {
				text += block.Text
			}
		}
		return text
	case *UserMessage:
		var text string
		for _, block := range m.Content {
			if block.Type == BlockTypeText {
				text += block.Text
			}
		}
		return text
	case *StreamEvent:
		return m.Content
	case *ResultMessage:
		// Don't extract from ResultMessage - text is already captured from AssistantMessage
		// The Result field contains duplicate content
		return ""
	default:
		return ""
	}
}

// ExtractToolUse extracts tool use blocks from an assistant message
func ExtractToolUse(msg *AssistantMessage) []ContentBlock {
	var tools []ContentBlock
	for _, block := range msg.Content {
		if block.Type == BlockTypeToolUse {
			tools = append(tools, block)
		}
	}
	return tools
}

// ExtractToolResults extracts tool result blocks from a message
func ExtractToolResults(msg Message) []ContentBlock {
	var results []ContentBlock

	var content []ContentBlock
	switch m := msg.(type) {
	case *UserMessage:
		content = m.Content
	case *AssistantMessage:
		content = m.Content
	default:
		return nil
	}

	for _, block := range content {
		if block.Type == BlockTypeToolResult {
			results = append(results, block)
		}
	}
	return results
}

// IsControlMessage checks if a message is a control protocol message
func IsControlMessage(msg Message) bool {
	switch msg.(type) {
	case *ControlRequest, *ControlResponse:
		return true
	default:
		return false
	}
}

// IsResultMessage checks if a message indicates completion
func IsResultMessage(msg Message) bool {
	_, ok := msg.(*ResultMessage)
	return ok
}

// GetMessageCost returns cost info if available
func GetMessageCost(msg Message) *CostInfo {
	if result, ok := msg.(*ResultMessage); ok {
		return result.Cost
	}
	return nil
}
