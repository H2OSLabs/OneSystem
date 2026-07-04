package oneql

import (
	"fmt"
	"strings"
)

// SortField represents a single sort criterion.
type SortField struct {
	Field string // e.g. "name", "spec.pricing.unit_price"
	Desc  bool   // true = descending
}

// Query represents a parsed OneQL query
type Query struct {
	Filters     map[string]string   // Simple key:value filters
	Labels      map[string]string   // Label filters
	SpecFilters map[string]string   // Spec field filters
	Fields      []string            // Fields to return
	Operators   map[string]Operator // Comparison operators for numeric fields
	Sort        []SortField         // Sort criteria
}

// Operator represents a comparison operator
type Operator string

const (
	OpEqual              Operator = "="
	OpNotEqual           Operator = "!="
	OpGreaterThan        Operator = ">"
	OpGreaterThanOrEqual Operator = ">="
	OpLessThan           Operator = "<"
	OpLessThanOrEqual    Operator = "<="
	OpContains           Operator = "~"
)

// Parser parses OneQL query strings
type Parser struct{}

// NewParser creates a new OneQL parser
func NewParser() *Parser {
	return &Parser{}
}

// Parse parses a OneQL query string
// Syntax examples:
//   - "owner:me env:prod" - Simple filters
//   - "label.env:prod label.team:backend" - Label filters
//   - "spec.cpu>4 spec.memory>=8" - Spec filters with operators
//   - "owner:john --fields name,status" - Return specific fields
func (p *Parser) Parse(queryStr string) (*Query, error) {
	query := &Query{
		Filters:     make(map[string]string),
		Labels:      make(map[string]string),
		SpecFilters: make(map[string]string),
		Fields:      []string{},
		Operators:   make(map[string]Operator),
	}

	if queryStr == "" {
		return query, nil
	}

	// Split by whitespace
	tokens := strings.Fields(queryStr)

	for i := 0; i < len(tokens); i++ {
		token := tokens[i]

		// Handle --fields flag
		if token == "--fields" {
			if i+1 < len(tokens) {
				query.Fields = strings.Split(tokens[i+1], ",")
				i++ // Skip next token
				continue
			}
		}

		// Handle --sort flag: --sort name:asc,spec.pricing.unit_price:desc
		if token == "--sort" {
			if i+1 < len(tokens) {
				query.Sort = parseSortFields(tokens[i+1])
				i++
				continue
			}
		}

		// Parse key:value or key>value patterns
		if err := p.parseFilter(token, query); err != nil {
			return nil, err
		}
	}

	return query, nil
}

// parseFilter parses a single filter token
func (p *Parser) parseFilter(token string, query *Query) error {
	// Try to detect operator
	op, key, value := p.detectOperator(token)

	if key == "" {
		return fmt.Errorf("invalid filter format: %s", token)
	}

	// Handle label filters (prefix: label.)
	if strings.HasPrefix(key, "label.") {
		if op != OpEqual {
			return fmt.Errorf("labels do not support operator %s", op)
		}
		labelKey := strings.TrimPrefix(key, "label.")
		query.Labels[labelKey] = value
		return nil
	}

	// Handle spec filters (prefix: spec.)
	if strings.HasPrefix(key, "spec.") {
		specKey := strings.TrimPrefix(key, "spec.")
		query.SpecFilters[specKey] = value
		query.Operators[specKey] = op
		return nil
	}

	// Handle metadata filters (owner, name, etc.)
	if op != OpEqual {
		return fmt.Errorf("metadata filters do not support operator %s", op)
	}
	query.Filters[key] = value
	query.Operators[key] = op

	return nil
}

// detectOperator detects the operator in a filter token
func (p *Parser) detectOperator(token string) (Operator, string, string) {
	operators := []struct {
		op     Operator
		symbol string
	}{
		{OpGreaterThanOrEqual, ">="},
		{OpLessThanOrEqual, "<="},
		{OpNotEqual, "!="},
		{OpGreaterThan, ">"},
		{OpLessThan, "<"},
		{OpContains, "~"},
		{OpEqual, ":"}, // Default colon syntax
	}

	for _, opDef := range operators {
		if strings.Contains(token, opDef.symbol) {
			parts := strings.SplitN(token, opDef.symbol, 2)
			if len(parts) == 2 {
				return opDef.op, parts[0], parts[1]
			}
		}
	}

	return OpEqual, "", ""
}

// ToRepositoryFilters converts OneQL query to repository filters
func (q *Query) ToRepositoryFilters() map[string]interface{} {
	filters := make(map[string]interface{})

	// Add metadata filters
	for k, v := range q.Filters {
		filters[k] = v
	}

	// Add label filters
	for k, v := range q.Labels {
		filters[k] = v
	}

	return filters
}

// HasSpecFilters checks if query has spec filters
func (q *Query) HasSpecFilters() bool {
	return len(q.SpecFilters) > 0
}

// GetSpecFilter returns a spec filter value and operator
func (q *Query) GetSpecFilter(key string) (string, Operator, bool) {
	value, ok := q.SpecFilters[key]
	if !ok {
		return "", OpEqual, false
	}

	op, opOk := q.Operators[key]
	if !opOk {
		op = OpEqual
	}

	return value, op, true
}

// parseSortFields parses a comma-separated sort specification.
// Format: "field1:asc,field2:desc" — direction defaults to asc.
func parseSortFields(s string) []SortField {
	var result []SortField
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		sf := SortField{}
		if idx := strings.LastIndex(part, ":"); idx > 0 {
			dir := strings.ToLower(part[idx+1:])
			if dir == "asc" || dir == "desc" {
				sf.Field = part[:idx]
				sf.Desc = dir == "desc"
			} else {
				sf.Field = part // colon is part of the field name
			}
		} else {
			sf.Field = part
		}
		result = append(result, sf)
	}
	return result
}

// ToOrderClauses returns SQL-safe order-by clauses for the sort fields.
// Metadata fields (name, owner, namespace) use metadata->> accessor.
// Spec fields (spec.*) use the JSONB accessor.
// Returns nil if no sort fields are specified.
func (q *Query) ToOrderClauses() []string {
	if len(q.Sort) == 0 {
		return nil
	}
	var clauses []string
	for _, sf := range q.Sort {
		dir := "ASC"
		if sf.Desc {
			dir = "DESC"
		}

		var col string
		switch {
		case strings.HasPrefix(sf.Field, "spec."):
			// Nested spec field: spec.pricing.unit_price → spec->'pricing'->>'unit_price'
			specKey := strings.TrimPrefix(sf.Field, "spec.")
			col = buildSpecAccessor(specKey)
		case sf.Field == "name" || sf.Field == "owner" || sf.Field == "namespace":
			col = fmt.Sprintf("metadata->>'%s'", sf.Field)
		case sf.Field == "kind":
			col = "kind"
		case sf.Field == "created_at":
			col = "metadata->>'created_at'"
		case sf.Field == "updated_at":
			col = "metadata->>'updated_at'"
		default:
			col = fmt.Sprintf("metadata->>'%s'", sf.Field)
		}
		clauses = append(clauses, fmt.Sprintf("%s %s", col, dir))
	}
	return clauses
}

// buildSpecAccessor builds a JSONB accessor for nested spec keys.
// e.g. "pricing.unit_price" → spec->'pricing'->>'unit_price'
func buildSpecAccessor(key string) string {
	parts := strings.Split(key, ".")
	if len(parts) == 1 {
		return fmt.Sprintf("spec->>'%s'", parts[0])
	}
	var b strings.Builder
	b.WriteString("spec")
	for i, p := range parts {
		if i == len(parts)-1 {
			b.WriteString(fmt.Sprintf("->>'%s'", p))
		} else {
			b.WriteString(fmt.Sprintf("->'%s'", p))
		}
	}
	return b.String()
}

// String returns a string representation of the query
func (q *Query) String() string {
	parts := []string{}

	for k, v := range q.Filters {
		parts = append(parts, fmt.Sprintf("%s:%s", k, v))
	}

	for k, v := range q.Labels {
		parts = append(parts, fmt.Sprintf("label.%s:%s", k, v))
	}

	for k, v := range q.SpecFilters {
		op := q.Operators[k]
		if op == OpEqual {
			parts = append(parts, fmt.Sprintf("spec.%s:%s", k, v))
		} else {
			parts = append(parts, fmt.Sprintf("spec.%s%s%s", k, op, v))
		}
	}

	if len(q.Fields) > 0 {
		parts = append(parts, fmt.Sprintf("--fields %s", strings.Join(q.Fields, ",")))
	}

	if len(q.Sort) > 0 {
		var sortParts []string
		for _, sf := range q.Sort {
			dir := "asc"
			if sf.Desc {
				dir = "desc"
			}
			sortParts = append(sortParts, fmt.Sprintf("%s:%s", sf.Field, dir))
		}
		parts = append(parts, fmt.Sprintf("--sort %s", strings.Join(sortParts, ",")))
	}

	return strings.Join(parts, " ")
}
