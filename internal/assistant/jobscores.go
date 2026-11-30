package assistant

import (
	"context"
	"fmt"
	"strings"
)

// allTimeDays is the lookback passed as $1 to jobScoresCTE when no window applies.
const allTimeDays = 36500

// jobScoresCTE scores the latest completed run of every (job_id, repository) within the
// lookback window passed as $1 (days). Waste follows the notifier's definition:
// 100 minus the higher of p95 CPU and p95 memory utilisation. Monthly savings come from
// the top stored recommendation and only count when it is a real reduction.
// Queries append a SELECT over the "scored" CTE and use $2 onwards for their own args.
const jobScoresCTE = `
WITH runs AS (
	SELECT j.job_id,
	       COALESCE(j.repository, '') AS repository,
	       j.summary,
	       j.recommendations,
	       j.created_at,
	       COUNT(*) OVER w AS run_count,
	       AVG(j.duration_seconds) OVER w AS avg_duration
	FROM jobs j
	WHERE j.status = 'completed'
	  AND j.created_at >= NOW() - ($1::int * INTERVAL '1 day')
	WINDOW w AS (PARTITION BY j.job_id, COALESCE(j.repository, ''))
), latest AS (
	SELECT DISTINCT ON (job_id, repository) *
	FROM runs
	ORDER BY job_id, repository, created_at DESC
), scored AS (
	SELECT l.job_id,
	       l.repository,
	       l.run_count,
	       l.avg_duration,
	       COALESCE((l.summary->>'cpu_percent_p95')::numeric, 0) AS cpu_p95,
	       COALESCE((l.summary->>'mem_used_gib_p95')::numeric, 0) AS mem_p95,
	       COALESCE(l.summary->'detected_machine'->>'id', '') AS detected_machine,
	       COALESCE(l.recommendations->0->'machine'->>'id', '') AS top_recommend,
	       COALESCE((l.recommendations->0->>'current_monthly_usd')::numeric, 0) AS current_monthly,
	       GREATEST(0, LEAST(100, 100 - GREATEST(
	           COALESCE((l.summary->>'cpu_percent_p95')::numeric, 0),
	           CASE WHEN COALESCE((l.summary->>'mem_total_gib')::numeric, 0) > 0
	                THEN COALESCE((l.summary->>'mem_used_gib_p95')::numeric, 0)
	                     / (l.summary->>'mem_total_gib')::numeric * 100
	                ELSE 0 END))) AS waste_percent,
	       CASE WHEN COALESCE((l.recommendations->0->>'cost_delta_percent')::numeric, 0) < -0.5
	            THEN COALESCE((l.recommendations->0->>'current_monthly_usd')::numeric, 0)
	               - COALESCE((l.recommendations->0->>'estimated_monthly_usd')::numeric, 0)
	            ELSE 0 END AS monthly_savings
	FROM latest l
)
`

// resolveJobRepository returns the single repository a job_id belongs to so metadata
// writes never silently hit same-named jobs in other repositories.
func (a *Assistant) resolveJobRepository(ctx context.Context, jobID, repository string) (string, error) {
	if strings.TrimSpace(jobID) == "" {
		return "", fmt.Errorf("job_id is required")
	}
	rows, err := a.db.QueryContext(ctx, `
		SELECT DISTINCT COALESCE(repository, '')
		FROM jobs
		WHERE job_id = $1 AND ($2 = '' OR COALESCE(repository, '') = $2)
	`, jobID, repository)
	if err != nil {
		return "", fmt.Errorf("failed to look up job: %w", err)
	}
	defer rows.Close()

	var repos []string
	for rows.Next() {
		var r string
		if err := rows.Scan(&r); err != nil {
			return "", err
		}
		repos = append(repos, r)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}

	switch len(repos) {
	case 0:
		return "", fmt.Errorf("job %q not found", jobID)
	case 1:
		return repos[0], nil
	default:
		return "", fmt.Errorf("job %q exists in several repositories (%s); specify which repository", jobID, strings.Join(repos, ", "))
	}
}
