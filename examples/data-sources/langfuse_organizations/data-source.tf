data "langfuse_organizations" "all" {}

output "organization_ids" {
  value = [for organization in data.langfuse_organizations.all.organizations : organization.id]
}
