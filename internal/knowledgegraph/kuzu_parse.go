package knowledgegraph

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// KuzuParsedTable stores best-effort structured rows parsed from Kuzu CLI output.
type KuzuParsedTable struct {
	// Columns contains the parsed column labels in result order.
	Columns []string `json:"columns,omitempty"`
	// Rows contains parsed cell values keyed by column label.
	Rows []map[string]string `json:"rows,omitempty"`
	// Truncated reports whether rows were omitted because MaxRows was reached.
	Truncated bool `json:"truncated,omitempty"`
	// Format identifies the parser branch: csv, tsv, json, markdown, box, rowset, error, or text.
	Format string `json:"format"`
	// ErrorLines contains diagnostic lines that appear to be Kuzu parser, binder, runtime, or system errors.
	ErrorLines []string `json:"error_lines,omitempty"`
	// Warning contains a non-fatal parser limitation explanation.
	Warning string `json:"warning,omitempty"`
}

var kuzuErrorLinePattern = regexp.MustCompile(`(?i)(error|exception|failed|invalid input|syntax|binder|runtime|catalog|io error|segmentation|panic)`)

// ParseKuzuOutput converts common Kuzu CLI output modes into compact JSON-friendly rows.
func ParseKuzuOutput(output string, maxRows int) KuzuParsedTable {
	if maxRows <= 0 {
		maxRows = 100
	}
	lines, errors := cleanedKuzuOutputLines(output)
	if len(lines) == 0 {
		return KuzuParsedTable{Format: chooseKuzuEmptyFormat(errors), ErrorLines: errors}
	}
	if table, ok := parseDelimitedKuzuOutput(lines, ',', maxRows); ok {
		table.Format = "csv"
		table.ErrorLines = errors
		return table
	}
	if table, ok := parseDelimitedKuzuOutput(lines, '\t', maxRows); ok {
		table.Format = "tsv"
		table.ErrorLines = errors
		return table
	}
	if table, ok := parseJSONKuzuOutput(lines, maxRows); ok {
		table.ErrorLines = errors
		return table
	}
	if table, ok := parseMarkdownKuzuOutput(lines, maxRows); ok {
		table.ErrorLines = errors
		return table
	}
	if table, ok := parseBoxKuzuOutput(lines, maxRows); ok {
		table.ErrorLines = errors
		return table
	}
	if table, ok := parseRowsetKuzuOutput(lines, maxRows); ok {
		table.ErrorLines = errors
		return table
	}
	format := "text"
	warning := "Output did not match CSV, TSV, Markdown, box, or rowset output; use output_preview for diagnostics."
	if len(errors) > 0 {
		format = "error"
		warning = "Kuzu CLI output contains error diagnostics; inspect output_preview and error_lines."
	}
	return KuzuParsedTable{Format: format, ErrorLines: errors, Warning: warning}
}

func cleanedKuzuOutputLines(output string) ([]string, []string) {
	output = strings.ReplaceAll(output, "\r\n", "\n")
	result := make([]string, 0)
	errors := make([]string, 0)
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(line, "kuzu>"))
		if line == "" || strings.HasPrefix(line, "Opened the database") || strings.HasPrefix(line, "Enter ") || strings.HasPrefix(line, "Query execution time") || strings.HasPrefix(line, "Time:") {
			continue
		}
		if kuzuErrorLinePattern.MatchString(line) {
			errors = append(errors, boundedKuzuOutput(line, 400))
		}
		result = append(result, line)
	}
	return result, errors
}

func chooseKuzuEmptyFormat(errors []string) string {
	if len(errors) > 0 {
		return "error"
	}
	return "text"
}

func parseDelimitedKuzuOutput(lines []string, comma rune, maxRows int) (KuzuParsedTable, bool) {
	if len(lines) < 2 || !strings.ContainsRune(lines[0], comma) {
		return KuzuParsedTable{}, false
	}
	reader := csv.NewReader(strings.NewReader(strings.Join(lines, "\n")))
	reader.Comma = comma
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil || len(records) < 2 || len(records[0]) == 0 {
		return KuzuParsedTable{}, false
	}
	columns := normalizeKuzuColumns(records[0])
	rows := make([]map[string]string, 0, minKuzuInt(len(records)-1, maxRows))
	truncated := false
	for _, record := range records[1:] {
		if len(rows) >= maxRows {
			truncated = true
			break
		}
		row := make(map[string]string, len(columns))
		for index, column := range columns {
			if index < len(record) {
				row[column] = strings.TrimSpace(record[index])
			}
		}
		rows = append(rows, row)
	}
	return KuzuParsedTable{Columns: columns, Rows: rows, Truncated: truncated}, true
}

func parseJSONKuzuOutput(lines []string, maxRows int) (KuzuParsedTable, bool) {
	text := strings.TrimSpace(strings.Join(lines, "\n"))
	if !strings.HasPrefix(text, "[") && !strings.HasPrefix(text, "{") {
		return KuzuParsedTable{}, false
	}
	var decoded any
	if err := json.Unmarshal([]byte(text), &decoded); err != nil {
		return KuzuParsedTable{}, false
	}
	rows := make([]map[string]string, 0)
	columns := make([]string, 0)
	appendRow := func(row map[string]any) {
		out := make(map[string]string, len(row))
		for key, value := range row {
			column := normalizeToken(key)
			if column == "" {
				continue
			}
			if !containsKuzuColumn(columns, column) {
				columns = append(columns, column)
			}
			out[column] = kuzuJSONCell(value)
		}
		rows = append(rows, out)
	}
	switch typed := decoded.(type) {
	case []any:
		for _, item := range typed {
			if len(rows) >= maxRows {
				return KuzuParsedTable{Columns: columns, Rows: rows, Truncated: true, Format: "json"}, true
			}
			if row, ok := item.(map[string]any); ok {
				appendRow(row)
			}
		}
	case map[string]any:
		if nested, ok := typed["rows"].([]any); ok {
			for _, item := range nested {
				if len(rows) >= maxRows {
					return KuzuParsedTable{Columns: columns, Rows: rows, Truncated: true, Format: "json"}, true
				}
				if row, ok := item.(map[string]any); ok {
					appendRow(row)
				}
			}
		} else {
			appendRow(typed)
		}
	}
	if len(columns) == 0 || len(rows) == 0 {
		return KuzuParsedTable{}, false
	}
	return KuzuParsedTable{Columns: normalizeKuzuColumns(columns), Rows: rows, Format: "json"}, true
}

func kuzuJSONCell(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case float64, bool:
		return fmt.Sprint(typed)
	default:
		data, err := json.Marshal(typed)
		if err != nil {
			return fmt.Sprint(typed)
		}
		return string(data)
	}
}

func parseMarkdownKuzuOutput(lines []string, maxRows int) (KuzuParsedTable, bool) {
	content := make([][]string, 0)
	for _, line := range lines {
		if !strings.HasPrefix(line, "|") || !strings.HasSuffix(line, "|") {
			continue
		}
		line = strings.Trim(line, "|")
		parts := splitKuzuMarkdownLine(line)
		if len(parts) == 0 || markdownSeparatorRow(parts) {
			continue
		}
		content = append(content, parts)
	}
	if len(content) < 2 {
		return KuzuParsedTable{}, false
	}
	return rowsFromKuzuTableContent(content, maxRows, "markdown"), true
}

func parseBoxKuzuOutput(lines []string, maxRows int) (KuzuParsedTable, bool) {
	content := make([][]string, 0)
	for _, line := range lines {
		if !strings.Contains(line, "|") && !strings.Contains(line, "|") {
			continue
		}
		if strings.ContainsAny(line, "┌┬┐+┼┤+┴┘╞╪╡") {
			continue
		}
		line = strings.Trim(line, "||")
		parts := splitKuzuTableLine(line)
		if len(parts) > 0 && !markdownSeparatorRow(parts) {
			content = append(content, parts)
		}
	}
	if len(content) < 2 {
		return KuzuParsedTable{}, false
	}
	return rowsFromKuzuTableContent(content, maxRows, "box"), true
}

func parseRowsetKuzuOutput(lines []string, maxRows int) (KuzuParsedTable, bool) {
	rows := make([]map[string]string, 0)
	columns := make([]string, 0)
	current := map[string]string{}
	for _, line := range lines {
		if strings.HasPrefix(line, "{") || strings.HasPrefix(line, "[") {
			return KuzuParsedTable{}, false
		}
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			if len(current) > 0 {
				rows = append(rows, current)
				current = map[string]string{}
			}
			continue
		}
		key := normalizeToken(parts[0])
		value := strings.TrimSpace(parts[1])
		if key == "" {
			continue
		}
		if _, ok := current[key]; ok && len(current) > 0 {
			rows = append(rows, current)
			current = map[string]string{}
		}
		current[key] = value
		if !containsKuzuColumn(columns, key) {
			columns = append(columns, key)
		}
	}
	if len(current) > 0 {
		rows = append(rows, current)
	}
	if len(columns) == 0 || len(rows) == 0 {
		return KuzuParsedTable{}, false
	}
	truncated := false
	if len(rows) > maxRows {
		rows = rows[:maxRows]
		truncated = true
	}
	return KuzuParsedTable{Columns: columns, Rows: rows, Truncated: truncated, Format: "rowset"}, true
}

func rowsFromKuzuTableContent(content [][]string, maxRows int, format string) KuzuParsedTable {
	columns := normalizeKuzuColumns(content[0])
	rows := make([]map[string]string, 0, minKuzuInt(len(content)-1, maxRows))
	truncated := false
	for _, record := range content[1:] {
		if len(rows) >= maxRows {
			truncated = true
			break
		}
		row := make(map[string]string, len(columns))
		for index, column := range columns {
			if index < len(record) {
				row[column] = record[index]
			}
		}
		rows = append(rows, row)
	}
	return KuzuParsedTable{Columns: columns, Rows: rows, Truncated: truncated, Format: format}
}

func splitKuzuMarkdownLine(line string) []string {
	parts := strings.Split(line, "|")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			result = append(result, part)
		}
	}
	return result
}

func markdownSeparatorRow(parts []string) bool {
	if len(parts) == 0 {
		return false
	}
	for _, part := range parts {
		part = strings.TrimSpace(part)
		part = strings.Trim(part, ":-")
		if part != "" {
			return false
		}
	}
	return true
}

func splitKuzuTableLine(line string) []string {
	separator := "|"
	if !strings.Contains(line, separator) {
		separator = "|"
	}
	parts := strings.Split(line, separator)
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			result = append(result, part)
		}
	}
	return result
}

func normalizeKuzuColumns(columns []string) []string {
	result := make([]string, 0, len(columns))
	seen := map[string]int{}
	for index, column := range columns {
		column = normalizeToken(column)
		if column == "" {
			column = "column_" + string(rune('a'+index%26))
		}
		if seen[column] > 0 {
			seen[column]++
			column = column + "_" + strings.TrimSpace(string(rune('0'+seen[column]%10)))
		} else {
			seen[column] = 1
		}
		result = append(result, column)
	}
	return result
}

func containsKuzuColumn(columns []string, value string) bool {
	for _, column := range columns {
		if column == value {
			return true
		}
	}
	return false
}

func minKuzuInt(left int, right int) int {
	if left < right {
		return left
	}
	return right
}
