# Changelog

All notable changes to RunRight will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [1.6.0] - 2026-11-30

### Added

- **RunRight Cloud**: self-serve signup with a dedicated, isolated instance per customer (Fly.io), random friendly workspace slugs, and a signup-method chooser
- **Fly.io deployment, GitHub App integration, and self-hosting docs**
- **Workspace branding**: name, logo, accent colour, light/dark theme and font family with live preview
- **Free-plan usage caps** with a "Request a Quote" flow; plan limits are now environment-configurable and the seat cap is enforced
- **AI provider settings in the UI**: provider, model and API key configurable from Settings, key encrypted at rest when `RUNRIGHT_ENCRYPTION_KEY` is set
- **Semantic job retrieval**: `job_embeddings` (pgvector) is created at startup when RAG is enabled, completed jobs are indexed on ingest, and `RUNRIGHT_EMBEDDING_PROVIDER` selects `ollama` or `openai`
- Dashboard UI embedded in the backend binary for single-app cloud tenants

### Changed

- AI assistant is restricted to RunRight and CI/CD topics
- `job_embeddings` is no longer assumed by migrations; if pgvector is unavailable RAG is disabled with a startup warning
- Assistant job tools (snooze, archive, job details, high-waste list, savings report) read from `jobs` and `job_metadata`; snooze and archive ask for a repository when a job ID exists in several
- Assistant savings snapshot totals monthly cost and savings across the latest run of each job

### Fixed

- Assistant tools queried a table that does not exist (`job_summaries`)
- Assistant action log failed for tool calls without a conversation and blocked deleting conversations that had logged actions (migration 0028)
- Assistant summarisation and OpenAI embedding calls ignored a custom base URL and always called the vendor API
- Assistant savings totals reported only the last row's figures
- Enterprise SSO (Azure AD/Entra ID, Okta, OIDC) is usable; tenant re-login, claim and provisioning retry issues
- Session verified with the server before the login screen is shown; GitHub App page no longer loads forever

### Security

- **Assistant tool calls now enforce RBAC.** Each tool requires the same permission as its REST equivalent, and tools are denied when no authorizer is configured. Previously any signed-in user could change roles, policies, ownership and API keys through chat
- Closed the demo-SSO backdoor on Cloud tenants

## [1.5.0] - 2026-07-04

### Added

- **Email Notifications**: New email destination channel for alerts alongside Slack, Teams, and webhooks
  - Configure SMTP settings via environment variables (`RUNRIGHT_SMTP_HOST`, `RUNRIGHT_SMTP_USER`, `RUNRIGHT_SMTP_PASS`, `RUNRIGHT_SMTP_FROM`)
  - Customizable subject prefix per organization
  - Multiple email recipients supported
  - Works in demo mode without SMTP (logs to console)

- **Analytics Dashboard Improvements**:
  - Cost breakdown by repository, job, and runner type
  - Trend analysis with 7d, 30d, and 90d periods
  - Waste percentage visualization
  - Monthly savings projections

- **Alerts Page UX Enhancements**:
  - Search bar for filtering Alert Rules
  - Search bar for filtering Ownership mappings
  - Ownership form moved to top of tab for better discoverability
  - Email tab in Destinations with subject prefix and recipients management

- **Demo Seeding Improvements**:
  - Balanced cost distribution across repositories
  - Reduced GPU job frequency for more realistic data
  - Pool constraints with allowed instance series/families
  - Notification settings and delivery logs in seed data

### Changed

- Alert validation now accepts email as a valid destination channel
- Notification dispatcher includes email destinations when enabled
- Default email subject prefix set to `[RunRight]`

### Fixed

- Ownership entries now properly filter by search query
- Rules list shows "No rules match" empty state when filtered

## [1.4.0] - 2026-06-15

### Added

- Policy guardrails with max cost/hour limits
- Threshold-based alert rules (cost, waste percentage)
- Event-based alert rules (policy violation, high waste, daily summary)
- Multi-destination alert routing
- Ownership-based alert routing by team
- Delivery logs with retry scheduling

## [1.3.0] - 2026-05-20

### Added

- Microsoft Teams webhook support
- Custom webhook destinations for external integrations
- Alert rule enable/disable toggle
- Repository-scoped and job-scoped rules

## [1.2.0] - 2026-04-10

### Added

- Multi-destination Slack webhooks
- Alert rules management UI
- Daily summary notifications at 09:00 UTC

## [1.1.0] - 2026-03-01

### Added

- GCP instance catalog alongside AWS
- Currency conversion support
- Prometheus metrics export

## [1.0.0] - 2026-01-15

### Added

- Initial release
- CPU, memory, disk I/O, and thread profiling
- AWS instance recommendations
- Self-hosted dashboard and API
- GitHub Actions integration
- OTLP, Prometheus, and JSON export modes
