# Agent instructions

- This repository is the Langfuse **Terraform provider**. Keep changes scoped
  here; do not confuse it with the separate Crossplane provider.
- Follow [`CONTRIBUTING.md`](CONTRIBUTING.md) for the development flow.
- Follow [`ai-docs/API_GENERATION.md`](ai-docs/API_GENERATION.md) for generated
  API inputs, outputs, and known boundaries.
- `openapi/*.yml` are vendored inputs; keep source specs unchanged by hand and
  put corrections in overlays.
- Never hand-edit generated files. Change inputs/configuration, then run
  `make generate` to refresh upstream specs and regenerate all outputs.
  Use `make generate-local` to regenerate from vendored specs without refreshing
  them; CI uses this path through `make check-generated`.
- Terraform resource schemas and lifecycle/state compatibility remain
  hand-maintained in `provider/`; the generated clients do not generate complete
  resources.
- Run `make build`, `make test`, `make check-generated`, and `golangci-lint run`
  for Go changes.
- Do not commit credentials, local `.env` files, Terraform state, or generated
  local binaries.

## Hard rule: never hack around limitations

If the Langfuse API, the OpenAPI spec, or a tool has a limitation that may be a
bug or a design gap (missing endpoint, ignored `null`, wrong status code):

1. Stop. Do not work around it (no warn-only destroy, sentinel values, no-op
   reads, or retries that hide the error).
2. Record it in [`ai-docs/caveats.md`](ai-docs/caveats.md) (next C-number) with
   the exact symptom and versions.
3. Write a submittable report in `ai-docs/upstream/<project>-<slug>.md` (repro,
   expected vs actual, versions). Search for an existing upstream issue or
   discussion first and link it.
4. Tell the user and let them decide. A workaround ships only after the user
   approves it; note the approval in the caveat entry.

## Hard rules for issues

Load the `project-management` skill (`.opencode/skills/project-management/`)
before creating, starting, or closing work.

Every issue must contain these sections, in this order:

- **WHAT**: the concrete change, including affected resources, endpoints, and files.
- **WHY**: the user or maintenance problem it solves.
- **HOW**: the intended approach, design decisions, and known constraints.
- **DONE**: a checklist of objectively verifiable completion criteria.
- **GOOD**: the quality bar beyond done, such as an empty follow-up plan, import
  support, drift handling, secrets kept out of state and logs, and documented
  limitations.
- **PROOF**: how completion is demonstrated. Before closing, post the evidence
  as an issue comment: the commit, the commands run, and their decisive output
  (acceptance test results against the local stack, `make check-generated`,
  `golangci-lint run`). Never include credentials or license keys.

Additional rules:

- Do not close an issue without posted proof; "should work" is not proof.
- Every new resource or data source ships with examples under `examples/`,
  unit tests, and an acceptance test run against the local stack.
- If the API cannot support part of the Terraform lifecycle (for example, no
  delete endpoint), state the limitation in the issue and in the resource docs.

## Hard rules for releases

Always follow [Semantic Versioning](https://semver.org/spec/v2.0.0.html).
Decide the bump from what users of the provider see, not from the size of the
diff:

| Bump | When | Examples |
|---|---|---|
| MAJOR | Existing configuration or state breaks, or behaviour changes in a way users must act on | removing or renaming a resource or attribute; making an optional attribute required; a plan that now shows replacement for unchanged configuration |
| MINOR | New, backwards-compatible capability | a new resource or data source; a new optional attribute; an attribute that no longer forces replacement |
| PATCH | Backwards-compatible fixes only | a crash or wrong error fixed; a refresh that now succeeds; docs-only changes |

While the version is `0.x`, breaking changes and new features bump MINOR and
fixes bump PATCH; the release notes must still mark breaking changes as
**Breaking**. Never ship a breaking change or a new feature as a patch
release, including from the automated weekly release.

Every release has release notes, kept under `## [Unreleased]` in
[`CHANGELOG.md`](CHANGELOG.md) ([Keep a Changelog](https://keepachangelog.com/en/1.1.0/))
while the work is in progress and moved under the version heading when the tag
is cut. Release notes:

- Are written for provider users, not maintainers: what changed for them,
  why it matters, and what they need to do.
- Group entries under **Breaking**, **Added**, **Changed**, **Fixed**,
  **Deprecated**, **Removed**, **Security**; omit empty groups.
- Link the issue or pull request for every entry.
- Include a short, working HCL example for every new resource, data source,
  or attribute, and a before/after example plus migration steps (commands,
  `moved`/`removed` blocks, `state` operations) for every breaking change.
- Name resources and attributes exactly (`langfuse_organization_membership`,
  `organization_public_key`), never vaguely ("membership improvements").
- Never contain credentials, license keys, or internal hostnames.

Example of a good entry:

````markdown
## [0.2.0] - 2026-12-08

### Added

- `langfuse_organizations` data source: lists every organization of the
  instance with the provider's admin API key (#37).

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
  replacing them, so rotating the organization key no longer removes and
  re-adds every member (#38).

### Fixed

- `langfuse_organization_membership`: when the stored organization key was
  deleted in the Langfuse UI, every plan failed with
  `401 Invalid credentials`. The membership is now removed from state with a
  warning and recreated with the configured key on the next apply (#38,
  caveat C11).
- `langfuse_organization_membership`: existing members are matched by email
  case-insensitively, so `Person@Example.com` no longer fails with a SCIM
  conflict (#38).
````

A bad entry, for contrast: `- improve membership handling`.
