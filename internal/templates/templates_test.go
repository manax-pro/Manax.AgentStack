package templates

import (
	"strings"
	"testing"

	"manax/agent-stack/internal/config"
)

// TestWebUIEnvQuotesPassword verifies that .env rendering does not emit raw shell metacharacters for passwords.
func TestWebUIEnvQuotesPassword(t *testing.T) {
	t.Parallel()

	env := WebUIEnv(config.Default(), `a b"c`)
	if !strings.Contains(env, `HERMES_WEBUI_PASSWORD="a b\"c"`) {
		t.Fatalf("password was not quoted as expected:\n%s", env)
	}
	if !strings.Contains(env, `HERMES_HOME="/home/manax_agent/.hermes"`) {
		t.Fatalf("path values should be quoted in dotenv output:\n%s", env)
	}
}
