package server

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/sgbudje/runright-platform/internal/assistant"
)

func TestAssistantToolPermissionsCoverAllTools(t *testing.T) {
	for _, tool := range assistant.New(nil, assistant.Config{Provider: assistant.ProviderOllama}).AvailableTools() {
		if _, ok := assistantToolPermissions[tool.Name]; !ok {
			t.Errorf("tool %q is advertised to the model but has no permission mapping", tool.Name)
		}
	}
	for name, perm := range assistantToolPermissions {
		if perm == "" {
			continue
		}
		found := false
		for _, p := range allPermissions {
			if p == perm {
				found = true
			}
		}
		if !found {
			t.Errorf("tool %q maps to unknown permission %q", name, perm)
		}
	}
}

func TestAssistantToolAuthorizationAndActionLog(t *testing.T) {
	s := newPolicyTestServer(t)
	ctx := context.Background()
	stamp := time.Now().UnixNano()
	viewer := fmt.Sprintf("viewer-%d@test.local", stamp)
	admin := fmt.Sprintf("admin-%d@test.local", stamp)
	repo := fmt.Sprintf("test-org/authz-%d", stamp)

	if _, err := s.db.Exec(`INSERT INTO sso_users (email, provider, provider_id, role) VALUES ($1, 'test', $1, 'viewer'), ($2, 'test', $2, 'admin')`, viewer, admin); err != nil {
		t.Fatalf("seed users: %v", err)
	}
	t.Cleanup(func() {
		_, _ = s.db.Exec(`DELETE FROM sso_users WHERE email IN ($1, $2)`, viewer, admin)
		_, _ = s.db.Exec(`DELETE FROM policy_rules WHERE repository = $1`, repo)
		_, _ = s.db.Exec(`DELETE FROM assistant_action_log WHERE arguments LIKE $1`, "%"+repo+"%")
	})

	// Authorizer decisions.
	if err := s.authorizeAssistantTool(ctx, viewer, "create_policy"); err == nil || !strings.Contains(err.Error(), "forbidden") {
		t.Errorf("viewer must not create policies, got %v", err)
	}
	if err := s.authorizeAssistantTool(ctx, viewer, "update_user_role"); err == nil {
		t.Error("viewer must not change roles")
	}
	if err := s.authorizeAssistantTool(ctx, viewer, "list_alerts"); err != nil {
		t.Errorf("read-only tools stay open: %v", err)
	}
	if err := s.authorizeAssistantTool(ctx, admin, "create_policy"); err != nil {
		t.Errorf("admin should create policies: %v", err)
	}
	if err := s.authorizeAssistantTool(ctx, "", "create_policy"); err != nil {
		t.Errorf("static-key operator (empty identity) is owner: %v", err)
	}
	if err := s.authorizeAssistantTool(ctx, admin, "no_such_tool"); err == nil {
		t.Error("unmapped tools must be denied")
	}

	// End to end through the live assistant instance.
	args := json.RawMessage(fmt.Sprintf(`{"repository":%q,"max_cost_per_hour":0.5}`, repo))
	call := assistant.ToolCall{ID: "1", Name: "create_policy", Arguments: args}

	res, err := s.getAssistant().ExecuteTool(ctx, call, viewer, "")
	if err != nil {
		t.Fatal(err)
	}
	if res.Success {
		t.Fatal("viewer's create_policy must be rejected")
	}
	var n int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM policy_rules WHERE repository = $1`, repo).Scan(&n)
	if n != 0 {
		t.Fatalf("policy was created despite denial (%d rows)", n)
	}

	res, err = s.getAssistant().ExecuteTool(ctx, call, admin, "")
	if err != nil || !res.Success {
		t.Fatalf("admin create_policy = %+v, %v", res, err)
	}
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM policy_rules WHERE repository = $1`, repo).Scan(&n)
	if n != 1 {
		t.Fatalf("expected 1 policy, got %d", n)
	}

	// Both the denial and the success are logged, with no conversation (NULL, not an FK failure).
	var logged int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM assistant_action_log WHERE arguments LIKE $1 AND conversation_id IS NULL`, "%"+repo+"%").Scan(&logged)
	if logged != 2 {
		t.Fatalf("expected 2 action-log rows without a conversation, got %d", logged)
	}
}
