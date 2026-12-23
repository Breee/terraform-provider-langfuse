# ClickHouse migration 0048 fails on a fresh installation

Project: langfuse/langfuse. Caveat C12.
Existing issue: [#21929](https://github.com/langfuse/langfuse/issues/21929)
(closed); upstream fix merged in [#21942](https://github.com/langfuse/langfuse/pull/21942).

## Versions

- Langfuse web and worker: 4.77.0
- ClickHouse: 26.12.1.2964
- Self-hosted Docker Compose stack at provider commit `1fbde01`

## Reproduction

Start a fresh acceptance stack using `testdata/docker-compose.yml` at the
commit above with an Enterprise license configured, e.g. `make testacc`.
The CI job uses a fresh runner and tears down its volumes afterward.
See the [failed job](https://github.com/Breee/terraform-provider-langfuse/actions/runs/51299044977/job/158470507134).

## Expected

ClickHouse migrations complete and Langfuse starts so acceptance tests can run.

## Actual

Migration 0048 attempts to enable `enable_block_number_column` and
`enable_block_offset_column` on the existing `scores` table. ClickHouse rejects
the change with code 36 because the settings can only be enabled when the table
is created; enabling them later can cause lightweight updates and deletes to
affect unintended rows. Langfuse exits, and Compose fails before tests start.

Upstream's merged fix changes the table creation migrations and makes 0048 a
no-op. It has not been verified in this provider's acceptance stack.
