package assistant

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func jobsTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://runright:runright@localhost:5435/runright?sslmode=disable"
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Ping(); err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	var jobs, meta sql.NullString
	_ = db.QueryRow(`SELECT to_regclass('jobs')::text, to_regclass('job_metadata')::text`).Scan(&jobs, &meta)
	if !jobs.Valid || !meta.Valid {
		t.Skip("schema not migrated (run the server tests once to apply migrations)")
	}
	return db
}

func insertScoredJob(t *testing.T, db *sql.DB, jobID, repo string, cpuP95, memP95, memTotal, currentMonthly, estimatedMonthly float64) {
	t.Helper()
	summary, _ := json.Marshal(map[string]any{
		"job_id":           jobID,
		"repository":       repo,
		"duration_seconds": 60,
		"cpu_percent_p95":  cpuP95,
		"mem_used_gib_p95": memP95,
		"mem_total_gib":    memTotal,
		"detected_machine": map[string]any{"id": "c5.xlarge"},
	})
	recs := []map[string]any{}
	if estimatedMonthly > 0 {
		recs = append(recs, map[string]any{
			"machine":               map[string]any{"id": "rec-machine"},
			"current_monthly_usd":   currentMonthly,
			"estimated_monthly_usd": estimatedMonthly,
			"cost_delta_percent":    (estimatedMonthly - currentMonthly) / currentMonthly * 100,
		})
	}
	recsJSON, _ := json.Marshal(recs)
	_, err := db.Exec(`
		INSERT INTO jobs (job_id, repository, start_time, end_time, duration_seconds, summary, recommendations, status, created_at)
		VALUES ($1, $2, NOW(), NOW(), 60, $3, $4, 'completed', NOW())`,
		jobID, repo, summary, recsJSON)
	if err != nil {
		t.Fatalf("insert job: %v", err)
	}
}

func runTool(t *testing.T, a *Assistant, name, args string) *ToolResult {
	t.Helper()
	res, err := a.ExecuteTool(context.Background(), ToolCall{ID: "t", Name: name, Arguments: json.RawMessage(args)}, "tester@example.com", "")
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return res
}

func TestJobToolsAndSavingsAgainstRealSchema(t *testing.T) {
	db := jobsTestDB(t)
	stamp := time.Now().UnixNano()
	repo := fmt.Sprintf("test-org/ast-%d", stamp)
	otherRepo := repo + "-b"
	heavy := fmt.Sprintf("ci-heavy-%d", stamp)
	busy := fmt.Sprintf("ci-busy-%d", stamp)

	t.Cleanup(func() {
		_, _ = db.Exec(`DELETE FROM jobs WHERE repository IN ($1, $2)`, repo, otherRepo)
		_, _ = db.Exec(`DELETE FROM job_metadata WHERE repository IN ($1, $2)`, repo, otherRepo)
		_, _ = db.Exec(`DELETE FROM assistant_action_log WHERE arguments LIKE $1`, "%"+fmt.Sprint(stamp)+"%")
	})

	// 92% waste with a $6/mo saving, and a busy job with no recommendation.
	insertScoredJob(t, db, heavy, repo, 8, 1, 16, 12, 6)
	insertScoredJob(t, db, busy, repo, 90, 8, 16, 0, 0)

	a := New(db, Config{Provider: ProviderOllama})
	a.SetToolAuthorizer(func(context.Context, string, string) error { return nil })

	snap, err := a.fetchSavingsSummary(context.Background(), repo)
	if err != nil {
		t.Fatalf("fetchSavingsSummary: %v", err)
	}
	if snap == nil || snap.TotalCurrentCostUSD != 12 || snap.TotalPotentialSavingsUSD != 6 || snap.SavingsPercent != 50 {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}
	if len(snap.TopSavingsOpportunities) != 1 || snap.TopSavingsOpportunities[0].RecommendedMachine != "rec-machine" {
		t.Fatalf("unexpected opportunities: %+v", snap.TopSavingsOpportunities)
	}

	res := runTool(t, a, "get_job_details", fmt.Sprintf(`{"job_id":%q}`, heavy))
	if !res.Success || !strings.Contains(res.Result, "Waste: 92.0%") || !strings.Contains(res.Result, "Monthly savings potential: $6.00") || !strings.Contains(res.Result, "Recommended: rec-machine") {
		t.Fatalf("get_job_details = %+v", res)
	}

	res = runTool(t, a, "list_high_waste_jobs", fmt.Sprintf(`{"repository":%q,"min_waste_percent":30}`, repo))
	if !res.Success || !strings.Contains(res.Result, heavy) || strings.Contains(res.Result, busy) {
		t.Fatalf("list_high_waste_jobs = %+v", res)
	}

	res = runTool(t, a, "generate_savings_report", fmt.Sprintf(`{"repository":%q}`, repo))
	if !res.Success || !strings.Contains(res.Result, "Total Jobs Analyzed:** 2") || !strings.Contains(res.Result, "$6.00") {
		t.Fatalf("generate_savings_report = %+v", res)
	}

	// Same job_id in a second repository makes an unscoped snooze ambiguous.
	insertScoredJob(t, db, heavy, otherRepo, 8, 1, 16, 12, 6)
	res = runTool(t, a, "snooze_job", fmt.Sprintf(`{"job_id":%q}`, heavy))
	if res.Success || !strings.Contains(res.Error, "several repositories") {
		t.Fatalf("ambiguous snooze should fail, got %+v", res)
	}
	res = runTool(t, a, "snooze_job", fmt.Sprintf(`{"job_id":%q,"repository":%q,"duration_days":3}`, heavy, repo))
	if !res.Success {
		t.Fatalf("snooze_job = %+v", res)
	}
	res = runTool(t, a, "list_high_waste_jobs", fmt.Sprintf(`{"repository":%q}`, repo))
	if strings.Contains(res.Result, heavy) {
		t.Fatalf("snoozed job should be hidden: %s", res.Result)
	}

	res = runTool(t, a, "archive_job", fmt.Sprintf(`{"job_id":%q,"repository":%q}`, busy, repo))
	if !res.Success {
		t.Fatalf("archive_job = %+v", res)
	}
	res = runTool(t, a, "generate_savings_report", fmt.Sprintf(`{"repository":%q}`, repo))
	if !strings.Contains(res.Result, "Total Jobs Analyzed:** 1") {
		t.Fatalf("archived job should be excluded: %s", res.Result)
	}

	res = runTool(t, a, "archive_job", `{"job_id":"does-not-exist"}`)
	if res.Success || !strings.Contains(res.Error, "not found") {
		t.Fatalf("unknown job should fail, got %+v", res)
	}
}
