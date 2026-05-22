package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"
)

// LoadEnvFileIfExists loads dotenv-style KEY=VALUE assignments from path without overwriting already exported variables.
func LoadEnvFileIfExists(path string) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to open environment file %s: %w", path, err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 16*1024), 1024*1024)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		key, value, ok, err := parseEnvLine(scanner.Text())
		if err != nil {
			return fmt.Errorf("invalid environment file %s at line %d: %w", path, lineNumber, err)
		}
		if !ok {
			continue
		}
		if _, exists := os.LookupEnv(key); exists {
			continue
		}
		if err := os.Setenv(key, value); err != nil {
			return fmt.Errorf("failed to set %s from %s: %w", key, path, err)
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("failed to read environment file %s: %w", path, err)
	}
	return nil
}

// parseEnvLine parses one conservative dotenv assignment and reports whether it contained data.
func parseEnvLine(line string) (string, string, bool, error) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return "", "", false, nil
	}
	trimmed = strings.TrimPrefix(trimmed, "export ")
	index := strings.IndexByte(trimmed, '=')
	if index <= 0 {
		return "", "", false, errors.New("expected KEY=VALUE")
	}
	key := strings.TrimSpace(trimmed[:index])
	if !environmentNamePattern.MatchString(key) {
		return "", "", false, fmt.Errorf("invalid environment variable name %q", key)
	}
	value := strings.TrimSpace(trimmed[index+1:])
	unquoted, err := unquoteEnvValue(value)
	if err != nil {
		return "", "", false, err
	}
	return key, unquoted, true, nil
}

// unquoteEnvValue removes matching single or double quotes from a dotenv value.
func unquoteEnvValue(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	if strings.HasPrefix(value, "\"") || strings.HasPrefix(value, "'") {
		quote := value[0]
		if len(value) < 2 || value[len(value)-1] != quote {
			return "", errors.New("unterminated quoted value")
		}
		inner := value[1 : len(value)-1]
		if quote == '\'' {
			return inner, nil
		}
		inner = strings.ReplaceAll(inner, `\\`, `\`)
		inner = strings.ReplaceAll(inner, `\"`, `"`)
		inner = strings.ReplaceAll(inner, `\n`, "\n")
		inner = strings.ReplaceAll(inner, `\r`, "\r")
		inner = strings.ReplaceAll(inner, `\t`, "\t")
		return inner, nil
	}
	if hash := strings.Index(value, " #"); hash >= 0 {
		value = strings.TrimSpace(value[:hash])
	}
	return value, nil
}
