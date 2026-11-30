package server

import (
	"context"
	"fmt"
)

// assistantToolPermissions maps every assistant tool to the permission its REST
// equivalent requires. An empty string marks a read-only tool open to any signed-in user.
// Keep in step with the route middleware in server.go.
var assistantToolPermissions = map[string]string{
	"create_alert_rule": PermAlertsManage,
	"create_alert":      PermAlertsManage,
	"list_alerts":       "",
	"delete_alert":      PermAlertsManage,
	"toggle_alert":      PermAlertsManage,

	"create_policy": PermPoliciesManage,
	"update_policy": PermPoliciesManage,
	"delete_policy": PermPoliciesManage,

	"snooze_job":              PermJobsManage,
	"archive_job":             PermJobsManage,
	"get_job_details":         "",
	"list_high_waste_jobs":    "",
	"generate_savings_report": "",
	"get_repository_costs":    "",
	"get_recommendations":     "",
	"analyze_page":            "",

	"create_role":      PermTeamManage,
	"list_roles":       "",
	"delete_role":      PermTeamManage,
	"list_users":       PermTeamManage,
	"update_user_role": PermTeamManage,

	// Lists every user's keys, unlike the self-scoped REST listing.
	"create_api_key": PermAPIKeysManage,
	"list_api_keys":  PermAPIKeysManage,
	"revoke_api_key": PermAPIKeysManage,

	"set_repository_ownership":    PermOwnershipManage,
	"list_repository_ownership":   "",
	"remove_repository_ownership": PermOwnershipManage,

	"create_label": PermPoliciesManage,
	"list_labels":  "",
	"delete_label": PermPoliciesManage,

	"search_audit_logs": PermAuditView,
}

// authorizeAssistantTool enforces the caller's role permissions for a tool call,
// matching what the equivalent REST route would require.
func (s *Server) authorizeAssistantTool(ctx context.Context, userEmail, toolName string) error {
	perm, known := assistantToolPermissions[toolName]
	if !known {
		return fmt.Errorf("unknown tool: %s", toolName)
	}
	if perm == "" {
		return nil
	}
	role := s.getUserRoleByEmail(ctx, userEmail)
	if !hasPermissionInList(s.getPermissionsForRole(ctx, role), perm) {
		return fmt.Errorf("forbidden: tool %s requires %s, which role %q does not have", toolName, perm, role)
	}
	return nil
}
