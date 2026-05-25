package main

import (
	"context"
	"fmt"
	"strings"
	"time"
)

type GeneratedMedia struct {
	Name      string
	Type      string
	Extension string
	Content   []byte
}

type AIResult struct {
	Output TaskOutput
	Media  *GeneratedMedia
}

type AIProvider interface {
	Name() string
	Run(ctx context.Context, input TaskInput) (AIResult, error)
}

type AIHub struct {
	providers       map[string]AIProvider
	defaultProvider AIProvider
}

func NewAIHub() *AIHub {
	mock := &MockProvider{}
	return &AIHub{
		providers: map[string]AIProvider{
			"text":    mock,
			"image":   mock,
			"video":   mock,
			"audio":   mock,
			"generic": mock,
		},
		defaultProvider: mock,
	}
}

func (h *AIHub) Run(ctx context.Context, input TaskInput) (AIResult, error) {
	provider, ok := h.providers[strings.ToLower(input.NodeType)]
	if !ok {
		provider = h.defaultProvider
	}
	return provider.Run(ctx, input)
}

type MockProvider struct{}

func (p *MockProvider) Name() string {
	return "mock"
}

func (p *MockProvider) Run(ctx context.Context, input TaskInput) (AIResult, error) {
	select {
	case <-ctx.Done():
		return AIResult{}, ctx.Err()
	case <-time.After(500 * time.Millisecond):
	}

	prompt := strings.TrimSpace(input.Prompt)
	if prompt == "" {
		prompt = "未提供提示词"
	}
	summary := fmt.Sprintf("已生成 %s 输出：%s", input.NodeType, shorten(prompt, 60))

	result := AIResult{
		Output: TaskOutput{Summary: summary},
	}
	if isMediaType(input.NodeType) {
		content := []byte(fmt.Sprintf("FlowVid mock output for %s: %s", input.NodeType, prompt))
		result.Media = &GeneratedMedia{
			Name:      fmt.Sprintf("%s 输出", input.NodeType),
			Type:      input.NodeType,
			Extension: "txt",
			Content:   content,
		}
		result.Output.MediaURL = "pending"
	}
	return result, nil
}

func isMediaType(nodeType string) bool {
	switch strings.ToLower(nodeType) {
	case "image", "video", "audio":
		return true
	default:
		return false
	}
}

func shorten(value string, max int) string {
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	return string(runes[:max]) + "..."
}
