package api

import (
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

// Pi accepts a string or an array of content blocks for user messages. Only
// visible text and assistant tool calls are part of the conversation API.
type messageBlock struct {
	Type, Text, ID, Name string
	Arguments            json.RawMessage
}

var accountValue = regexp.MustCompile(`(?i)((?:\buser(?:[_. -]?name)?|\blogin|\bpass(?:[_. -]?word)?|\bpwd|\bpasswd|用户名|密码)["']?\s*[:=：]\s*)(?:"(?:[^"\\]|\\.)*"|'[^']*'|[^\s,;&}]+)`)

func (s server) message(line []byte, turn *int, include bool) any {
	var entry struct {
		Type    string
		Message struct {
			Role, ToolName, ToolCallID, StopReason string
			IsError                                bool
			Content                                json.RawMessage
		}
	}
	if json.Unmarshal(line, &entry) != nil || entry.Type != "message" {
		return nil
	}
	m := entry.Message
	switch m.Role {
	case "user", "toolResult":
	case "assistant":
		*turn++
	default:
		return nil
	}
	// Count earlier messages for stable turn numbers without decoding their payloads.
	if !include {
		return true
	}
	out := gin.H{"role": m.Role}
	if m.Role != "user" && *turn > 0 {
		out["turn"] = *turn
	}
	if m.Role == "assistant" {
		out["stopReason"] = s.events.Redact(m.StopReason)
	}
	if m.Role == "toolResult" {
		out["tool"] = s.events.Redact(m.ToolName)
		out["id"] = s.events.Redact(m.ToolCallID)
		out["isError"] = m.IsError
	}
	var blocks []messageBlock
	if m.Role == "user" && len(m.Content) > 0 && m.Content[0] == '"' {
		var text string
		if json.Unmarshal(m.Content, &text) == nil {
			blocks = []messageBlock{{Type: "text", Text: text}}
		}
	} else if json.Unmarshal(m.Content, &blocks) != nil {
		out["truncated"] = true
		return out
	}
	var texts []string
	var calls []gin.H
	for _, block := range blocks {
		switch block.Type {
		case "text":
			texts = append(texts, block.Text)
		case "toolCall":
			if m.Role != "assistant" {
				continue
			}
			if len(calls) >= 64 {
				out["truncated"] = true
				continue
			}
			call := gin.H{"id": s.events.Redact(block.ID), "tool": s.events.Redact(block.Name)}
			var args map[string]any
			switch {
			case len(block.Arguments) > 16<<10:
				call["argsOmitted"] = "size"
			case json.Unmarshal(block.Arguments, &args) != nil || args == nil:
			case s.events.PrivateArgs(args):
				call["argsOmitted"] = "credentials"
			default:
				call["args"] = args
			}
			calls = append(calls, call)
		}
	}
	if len(calls) > 0 {
		out["calls"] = calls
	}
	if len(texts) > 0 {
		text := accountValue.ReplaceAllString(strings.Join(texts, "\n"), `${1}"[redacted]"`)
		if m.Role == "user" {
			text = s.events.RedactMessage(text)
		} else {
			text = s.events.Redact(text)
		}
		// The initial prompt contains the complete task JSON. Keep it up to the
		// journal's line limit; bound lengthy page dumps and assistant responses.
		if len(text) > 64<<10 && (m.Role != "user" || *turn != 0) {
			n := 64 << 10
			for !utf8.RuneStart(text[n]) {
				n--
			}
			text = text[:n]
			out["truncated"] = true
		}
		out["text"] = text
	}
	return out
}
