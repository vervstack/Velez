package clickhouse

import (
	"regexp"
	"strings"

	"go.redsock.ru/rerrors"

	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/service/user_errors"
)

var (
	replicatedPathPattern = regexp.MustCompile(`(?i)Replicated\s*\(\s*'((?:[^'\\]|\\.)*)'`)
	ifNotExistsPattern    = regexp.MustCompile(`(?i)^IF\s+NOT\s+EXISTS\b`)
)

// CombineDatabaseRows merges system.databases, table counts and disk bytes into DatabaseInfo rows.
func CombineDatabaseRows(dbs, tableCounts, partSizes []map[string]any) []DatabaseInfo {
	tablesByDB := make(map[string]uint64, len(tableCounts))
	for _, row := range tableCounts {
		tablesByDB[StringValue(row, "database")] = Uint64Value(row, "table_count")
	}

	sizeByDB := make(map[string]uint64, len(partSizes))
	for _, row := range partSizes {
		sizeByDB[StringValue(row, "database")] = Uint64Value(row, "size_bytes")
	}

	out := make([]DatabaseInfo, 0, len(dbs))
	for _, row := range dbs {
		name := StringValue(row, "name")
		if name == "" {
			continue
		}

		out = append(out, DatabaseInfo{
			Name:       name,
			Engine:     StringValue(row, "engine"),
			TableCount: tablesByDB[name],
			SizeBytes:  sizeByDB[name],
		})
	}

	return out
}

// NormalizeReplicatedDatabaseDDL converts SHOW CREATE DATABASE output into an
// IF NOT EXISTS Replicated database statement with explicit 3-argument engine form.
func NormalizeReplicatedDatabaseDDL(name, showCreate string) (string, error) {
	err := domain.ValidateClickhouseDatabaseName(name)
	if err != nil {
		return "", rerrors.Wrap(err)
	}

	path := "/clickhouse/databases/" + name
	match := replicatedPathPattern.FindStringSubmatch(showCreate)

	if len(match) > 1 && match[1] != "" {
		path = unescapeClickhouseString(match[1])
	}

	escapedPath := escapeClickhouseString(path)
	quotedName := domain.QuoteClickhouseIdentifier(name)

	engine := "Replicated('" + escapedPath + "', '{shard}', '{replica}')"

	return "CREATE DATABASE IF NOT EXISTS " + quotedName + " ENGINE = " + engine, nil
}

// AddIfNotExistsDDL inserts IF NOT EXISTS into a CREATE DATABASE or CREATE TABLE DDL statement
// exactly once, stripping OR REPLACE if present.
func AddIfNotExistsDDL(ddl string) (string, error) {
	trimmed := strings.TrimSpace(ddl)
	upper := strings.ToUpper(trimmed)

	var keyword, rest string

	switch {
	case strings.HasPrefix(upper, "CREATE DATABASE "):
		keyword, rest = "CREATE DATABASE ", trimmed[len("CREATE DATABASE "):]
	case strings.HasPrefix(upper, "CREATE OR REPLACE DATABASE "):
		keyword, rest = "CREATE DATABASE ", trimmed[len("CREATE OR REPLACE DATABASE "):]
	case strings.HasPrefix(upper, "CREATE TABLE "):
		keyword, rest = "CREATE TABLE ", trimmed[len("CREATE TABLE "):]
	case strings.HasPrefix(upper, "CREATE OR REPLACE TABLE "):
		keyword, rest = "CREATE TABLE ", trimmed[len("CREATE OR REPLACE TABLE "):]
	default:
		return "", rerrors.Wrap(user_errors.ErrClickhouseDDLUnsupported, "not a CREATE DATABASE or CREATE TABLE statement")
	}

	trimmedRest := strings.TrimLeft(rest, " \t\n\r")
	if ifNotExistsPattern.MatchString(trimmedRest) {
		return keyword + trimmedRest, nil
	}

	return keyword + "IF NOT EXISTS " + trimmedRest, nil
}

func escapeClickhouseString(value string) string {
	return strings.ReplaceAll(strings.ReplaceAll(value, `\`, `\\`), `'`, `\'`)
}

func unescapeClickhouseString(value string) string {
	var b strings.Builder

	b.Grow(len(value))

	for i := 0; i < len(value); i++ {
		if value[i] == '\\' && i+1 < len(value) && (value[i+1] == '\\' || value[i+1] == '\'') {
			i++
		}

		b.WriteByte(value[i])
	}

	return b.String()
}
