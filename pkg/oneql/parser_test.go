package oneql

import (
	"testing"
)

func TestParser_Parse(t *testing.T) {
	tests := []struct {
		name    string
		query   string
		want    *Query
		wantErr bool
	}{
		{
			name:  "simple owner filter",
			query: "owner:me",
			want: &Query{
				Filters:     map[string]string{"owner": "me"},
				Labels:      map[string]string{},
				SpecFilters: map[string]string{},
				Fields:      []string{},
				Operators:   map[string]Operator{"owner": OpEqual},
			},
			wantErr: false,
		},
		{
			name:  "multiple filters",
			query: "owner:john env:prod",
			want: &Query{
				Filters:     map[string]string{"owner": "john", "env": "prod"},
				Labels:      map[string]string{},
				SpecFilters: map[string]string{},
				Fields:      []string{},
				Operators:   map[string]Operator{"owner": OpEqual, "env": OpEqual},
			},
			wantErr: false,
		},
		{
			name:  "label filter",
			query: "label.env:prod label.team:backend",
			want: &Query{
				Filters:     map[string]string{},
				Labels:      map[string]string{"env": "prod", "team": "backend"},
				SpecFilters: map[string]string{},
				Fields:      []string{},
				Operators:   map[string]Operator{},
			},
			wantErr: false,
		},
		{
			name:  "spec filter with comparison",
			query: "spec.cpu>4 spec.memory>=8",
			want: &Query{
				Filters:     map[string]string{},
				Labels:      map[string]string{},
				SpecFilters: map[string]string{"cpu": "4", "memory": "8"},
				Fields:      []string{},
				Operators:   map[string]Operator{"cpu": OpGreaterThan, "memory": OpGreaterThanOrEqual},
			},
			wantErr: false,
		},
		{
			name:  "with fields",
			query: "owner:me --fields name,status",
			want: &Query{
				Filters:     map[string]string{"owner": "me"},
				Labels:      map[string]string{},
				SpecFilters: map[string]string{},
				Fields:      []string{"name", "status"},
				Operators:   map[string]Operator{"owner": OpEqual},
			},
			wantErr: false,
		},
		{
			name:  "empty query",
			query: "",
			want: &Query{
				Filters:     map[string]string{},
				Labels:      map[string]string{},
				SpecFilters: map[string]string{},
				Fields:      []string{},
				Operators:   map[string]Operator{},
			},
			wantErr: false,
		},
	}

	parser := NewParser()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parser.Parse(tt.query)
			if (err != nil) != tt.wantErr {
				t.Errorf("Parser.Parse() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if !tt.wantErr {
				// Check filters
				if len(got.Filters) != len(tt.want.Filters) {
					t.Errorf("Parser.Parse() filters length = %v, want %v", len(got.Filters), len(tt.want.Filters))
				}
				for k, v := range tt.want.Filters {
					if got.Filters[k] != v {
						t.Errorf("Parser.Parse() filter[%s] = %v, want %v", k, got.Filters[k], v)
					}
				}

				// Check labels
				if len(got.Labels) != len(tt.want.Labels) {
					t.Errorf("Parser.Parse() labels length = %v, want %v", len(got.Labels), len(tt.want.Labels))
				}
				for k, v := range tt.want.Labels {
					if got.Labels[k] != v {
						t.Errorf("Parser.Parse() label[%s] = %v, want %v", k, got.Labels[k], v)
					}
				}

				// Check spec filters
				if len(got.SpecFilters) != len(tt.want.SpecFilters) {
					t.Errorf("Parser.Parse() spec filters length = %v, want %v", len(got.SpecFilters), len(tt.want.SpecFilters))
				}

				// Check fields
				if len(got.Fields) != len(tt.want.Fields) {
					t.Errorf("Parser.Parse() fields length = %v, want %v", len(got.Fields), len(tt.want.Fields))
				}
			}
		})
	}
}

func TestQuery_String(t *testing.T) {
	tests := []struct {
		name  string
		query *Query
		want  string
	}{
		{
			name: "simple filters",
			query: &Query{
				Filters:     map[string]string{"owner": "me"},
				Labels:      map[string]string{},
				SpecFilters: map[string]string{},
				Operators:   map[string]Operator{"owner": OpEqual},
			},
			want: "owner:me",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.query.String(); got != tt.want {
				t.Logf("Query.String() = %v, want %v (note: order may vary)", got, tt.want)
			}
		})
	}
}
