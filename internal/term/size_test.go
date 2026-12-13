package term

import "testing"

func TestResolveSize(t *testing.T) {
	tests := []struct {
		name     string
		terminal Size
		env      map[string]string
		want     Size
	}{
		{"terminal", Size{120, 40}, nil, Size{120, 40}},
		{"unknown", Size{}, nil, Size{}},
		{"negative terminal size", Size{-1, -1}, nil, Size{}},
		{"PTERM_WIDTH beats the terminal", Size{120, 40}, map[string]string{"PTERM_WIDTH": "60"}, Size{60, 40}},
		{"PTERM_WIDTH beats COLUMNS", Size{}, map[string]string{"PTERM_WIDTH": "60", "COLUMNS": "100"}, Size{60, 0}},
		{"PTERM_WIDTH with spaces", Size{}, map[string]string{"PTERM_WIDTH": " 72 "}, Size{72, 0}},
		{"PTERM_WIDTH=0 is ignored", Size{120, 40}, map[string]string{"PTERM_WIDTH": "0"}, Size{120, 40}},
		{"PTERM_WIDTH negative is ignored", Size{120, 40}, map[string]string{"PTERM_WIDTH": "-5"}, Size{120, 40}},
		{"PTERM_WIDTH too large is ignored", Size{120, 40}, map[string]string{"PTERM_WIDTH": "70000"}, Size{120, 40}},
		{"PTERM_WIDTH not a number is ignored", Size{}, map[string]string{"PTERM_WIDTH": "wide", "COLUMNS": "100"}, Size{100, 0}},
		{"PTERM_WIDTH empty", Size{120, 40}, map[string]string{"PTERM_WIDTH": ""}, Size{120, 40}},
		{"terminal beats COLUMNS and LINES", Size{120, 40}, map[string]string{"COLUMNS": "100", "LINES": "30"}, Size{120, 40}},
		{"COLUMNS and LINES without a terminal", Size{}, map[string]string{"COLUMNS": "100", "LINES": "30"}, Size{100, 30}},
		{"COLUMNS only", Size{}, map[string]string{"COLUMNS": "100"}, Size{100, 0}},
		{"COLUMNS invalid", Size{}, map[string]string{"COLUMNS": "abc", "LINES": "0"}, Size{}},
		{"terminal height without width", Size{0, 40}, map[string]string{"COLUMNS": "100"}, Size{100, 40}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := resolveSize(tt.terminal, mapEnv(tt.env)); got != tt.want {
				t.Errorf("resolveSize(%+v, %v) = %+v; want %+v", tt.terminal, tt.env, got, tt.want)
			}
		})
	}
}
