package tools

import (
	"testing"

	"github.com/difyz9/windows-mcp-go/internal/desktop"
)

func TestClickTool(t *testing.T) {
	service := desktop.NewService()
	tool := ClickTool(service)

	if tool.Name != "Click-Tool" {
		t.Errorf("Tool name mismatch. Expected 'Click-Tool', got '%s'", tool.Name)
	}

	if tool.Handler == nil {
		t.Error("Tool handler is nil")
	}

	// 测试参数验证
	tests := []struct {
		name    string
		params  map[string]interface{}
		wantErr bool
	}{
		{
			name: "valid parameters",
			params: map[string]interface{}{
				"loc":    []interface{}{100, 100},
				"button": "left",
				"clicks": 1,
			},
			wantErr: false,
		},
		{
			name: "invalid loc - not array",
			params: map[string]interface{}{
				"loc": "invalid",
			},
			wantErr: true,
		},
		{
			name: "invalid loc - wrong length",
			params: map[string]interface{}{
				"loc": []interface{}{100},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if testing.Short() && !tt.wantErr {
				t.Skip("Skipping interactive test in short mode")
			}

			_, err := tool.Handler(tt.params)
			if (err != nil) != tt.wantErr {
				t.Errorf("Handler() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestTypeTool(t *testing.T) {
	service := desktop.NewService()
	tool := TypeTool(service)

	if tool.Name != "Type-Tool" {
		t.Errorf("Tool name mismatch. Expected 'Type-Tool', got '%s'", tool.Name)
	}

	// 测试参数验证
	tests := []struct {
		name    string
		params  map[string]interface{}
		wantErr bool
	}{
		{
			name: "valid parameters",
			params: map[string]interface{}{
				"loc":  []interface{}{100, 100},
				"text": "Hello",
			},
			wantErr: false,
		},
		{
			name: "missing text",
			params: map[string]interface{}{
				"loc": []interface{}{100, 100},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if testing.Short() && !tt.wantErr {
				t.Skip("Skipping interactive test in short mode")
			}

			_, err := tool.Handler(tt.params)
			if (err != nil) != tt.wantErr {
				t.Errorf("Handler() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestStateTool(t *testing.T) {
	service := desktop.NewService()
	tool := StateTool(service)

	if tool.Name != "State-Tool" {
		t.Errorf("Tool name mismatch. Expected 'State-Tool', got '%s'", tool.Name)
	}

	// 测试获取状态
	params := map[string]interface{}{
		"use_vision": false,
		"use_dom":    false,
	}

	result, err := tool.Handler(params)
	if err != nil {
		t.Errorf("Handler() error = %v", err)
	}

	state, ok := result.(string)
	if !ok {
		t.Error("Result is not a string")
	}

	if len(state) == 0 {
		t.Error("State is empty")
	}

	t.Logf("State:\n%s", state)
}

func TestWaitTool(t *testing.T) {
	service := desktop.NewService()
	tool := WaitTool(service)

	params := map[string]interface{}{
		"duration": 1,
	}

	result, err := tool.Handler(params)
	if err != nil {
		t.Errorf("Handler() error = %v", err)
	}

	if result == nil {
		t.Error("Result is nil")
	}
}

func TestToInt(t *testing.T) {
	tests := []struct {
		name  string
		input interface{}
		want  int
		ok    bool
	}{
		{"int", 42, 42, true},
		{"int32", int32(42), 42, true},
		{"int64", int64(42), 42, true},
		{"float64", float64(42.0), 42, true},
		{"float32", float32(42.0), 42, true},
		{"string", "42", 0, false},
		{"nil", nil, 0, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := toInt(tt.input)
			if ok != tt.ok {
				t.Errorf("toInt() ok = %v, want %v", ok, tt.ok)
			}
			if ok && got != tt.want {
				t.Errorf("toInt() = %v, want %v", got, tt.want)
			}
		})
	}
}
