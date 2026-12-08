# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.2.0] - 2026-12-08

### Added

- `langfuse_organizations` data source: lists every organization of the
  instance with the provider's admin API key. Use it to apply the same
  configuration to all organizations, including ones created in the UI
  ([#37](https://github.com/Breee/terraform-provider-langfuse/issues/37)).

  ```hcl
  data "langfuse_organizations" "all" {}

  resource "langfuse_organization_api_key" "per_org" {
    for_each        = toset([for o in data.langfuse_organizations.all.organizations : o.id])
    organization_id = each.key
  }
  ```

### Changed

- `langfuse_organization_membership`: changing `organization_public_key` or
  `organization_private_key` now updates memberships in place instead of
  replacing them. Rotating the organization key no longer removes and re-adds
  every member. The new key must belong to the same organization; to move a
  member to another organization, replace the resource ([#38](https://github.com/Breee/terraform-provider-langfuse/issues/38)).

  ```hcl
  resource "langfuse_organization_membership" "alice" {
    email                    = "alice@example.com"
    role                     = "ADMIN"
    # A new key from a replaced langfuse_organization_api_key is an in-place update.
    organization_public_key  = langfuse_organization_api_key.org.public_key
    organization_private_key = langfuse_organization_api_key.org.secret_key
  }
  ```

### Fixed

- `langfuse_organization_membership`: when the stored organization key had
  been deleted (for example in the Langfuse UI), every plan failed with
  `401 Invalid credentials. Confirm that you've configured the correct host.`
  The membership is now removed from state with a warning and recreated with
  the configured key on the next apply. Nobody is removed from the
  organization. See
  [`langfuse_organization_membership`](docs/resources/organization_membership.md)
  for the limits of this recovery ([#38](https://github.com/Breee/terraform-provider-langfuse/issues/38)).
- `langfuse_organization_membership`: existing members are matched by email
  case-insensitively, as Langfuse does. A member stored as
  `Person@Example.com` and configured as `person@example.com` no longer causes
  a failing SCIM create ([#38](https://github.com/Breee/terraform-provider-langfuse/issues/38)).

## [0.1.0] - 2025-08-26

### Added
- **Initial release** of the Terraform Provider for Langfuse
- **Provider Configuration**
  - `host` - Configurable Langfuse instance URL (defaults to https://app.langfuse.com)
  - `admin_api_key` - Admin API key for authentication (supports LANGFUSE_ADMIN_KEY env var)
- **Resource: `langfuse_organization`**
  - Create, read, update, and delete Langfuse organizations
  - Required `name` attribute for organization display name
  - Optional `metadata` attribute for key-value pairs (map of strings)
  - Computed `id` attribute containing organization identifier
  - Graceful handling of deletion when organization has existing projects
- **Resource: `langfuse_organization_api_key`**
  - Generate and manage API keys for organizations
  - Required `organization_id` attribute linking to parent organization
  - Computed sensitive `public_key` and `secret_key` attributes
  - API keys only returned at creation time (UseStateForUnknown plan modifier)
  - Automatic resource replacement when organization changes
- **Resource: `langfuse_project`**
  - Create, read, update, and delete projects within organizations
  - Required attributes: `name`, `organization_id`, `organization_public_key`, `organization_private_key`
  - Optional `retention_days` attribute for data retention configuration
  - Optional `metadata` attribute for key-value pairs (map of strings)
  - Computed `id` attribute containing project identifier
  - Uses organization client authentication for project operations
- **Resource: `langfuse_project_api_key`**
  - Generate and manage API keys for projects
  - Required attributes: `project_id`, `organization_public_key`, `organization_private_key`
  - Computed sensitive `public_key` and `secret_key` attributes
  - API keys only returned at creation time (UseStateForUnknown plan modifier)
  - Automatic resource replacement when project changes

### Technical Features
- **Terraform Plugin Framework** - Built using the modern Terraform Plugin Framework v1.15+
- **Client Architecture** - Modular client factory pattern with separate admin and organization clients
- **Mock Generation** - Complete mock infrastructure using gomock for unit testing
- **Comprehensive Testing**
  - Unit tests for all resources with mocked dependencies
  - Acceptance tests using real Langfuse instance via Docker Compose
  - Single comprehensive workflow test covering all resource dependencies
  - Test infrastructure with PostgreSQL, ClickHouse, Redis, and MinIO
  - Health check scripts for reliable test setup
- **Development Tools**
  - Makefile with test automation and environment management
  - Docker Compose setup for local development and testing
  - Automatic mock generation with `go generate`

### Documentation
- Comprehensive README.md with installation, configuration, and usage examples
- Detailed testing guide (TESTING.md) with unit and acceptance test instructions
- Complete resource documentation with all arguments and attributes
- Example Terraform configuration demonstrating full workflow

### Dependencies
- Go 1.24+ support
- Terraform >= 1.5 compatibility
- HashiCorp Terraform Plugin Framework v1.15.1
- HashiCorp Terraform Plugin Testing v1.13.3
- Enterprise license key requirement for admin operations

### Security
- Sensitive attribute handling for all API keys and credentials
- Environment variable support for secure credential management
- No API key values logged or exposed in terraform plan/apply output

---

**Full Changelog**: https://github.com/langfuse/terraform-provider-langfuse/commits/v0.1.0
