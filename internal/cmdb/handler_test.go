package cmdb

import "testing"

func TestParsePositiveQuery(t *testing.T) {
	tests := []struct {
		name         string
		raw          string
		defaultValue int
		maximum      int
		want         int
		wantErr      bool
	}{
		{name: "default", raw: "", defaultValue: 20, maximum: 100, want: 20},
		{name: "valid", raw: " 7 ", defaultValue: 1, want: 7},
		{name: "not integer", raw: "many", defaultValue: 1, wantErr: true},
		{name: "zero", raw: "0", defaultValue: 1, wantErr: true},
		{name: "over maximum", raw: "101", defaultValue: 20, maximum: 100, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parsePositiveQuery(tt.raw, tt.defaultValue, tt.maximum)
			if (err != nil) != tt.wantErr || got != tt.want {
				t.Fatalf("got=%d err=%v", got, err)
			}
		})
	}
}
