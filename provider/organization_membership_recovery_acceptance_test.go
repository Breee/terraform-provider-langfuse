package provider

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/langfuse/terraform-provider-langfuse/langfuse"
)

// testAccMembershipRecoveryConfig manages one membership with the key named keyName.
func testAccMembershipRecoveryConfig(suffix int, keyName, role string) string {
	return fmt.Sprintf(`
provider "langfuse" {
  host          = %[1]q
  admin_api_key = %[2]q
}

resource "langfuse_organization" "recovery" {
  name = "acc-recovery-%[3]d"
}

resource "langfuse_organization_api_key" %[4]q {
  organization_id = langfuse_organization.recovery.id
}

resource "langfuse_organization_membership" "member" {
  email                    = "acc-recovery-%[3]d@example.com"
  role                     = %[5]q
  organization_public_key  = langfuse_organization_api_key.%[4]s.public_key
  organization_private_key = langfuse_organization_api_key.%[4]s.secret_key
}

data "langfuse_organizations" "all" {
  depends_on = [langfuse_organization.recovery]
}
`, os.Getenv("LANGFUSE_HOST"), os.Getenv("LANGFUSE_ADMIN_KEY"), suffix, keyName, role)
}

func testAccCheckOrganizationListed(s *terraform.State) error {
	org, ok := s.RootModule().Resources["langfuse_organization.recovery"]
	if !ok {
		return fmt.Errorf("langfuse_organization.recovery not in state")
	}
	list, ok := s.RootModule().Resources["data.langfuse_organizations.all"]
	if !ok {
		return fmt.Errorf("data.langfuse_organizations.all not in state")
	}
	for key, value := range list.Primary.Attributes {
		if value == org.Primary.ID && len(key) > len(".id") && key[len(key)-len(".id"):] == ".id" {
			return nil
		}
	}
	return fmt.Errorf("organization %s not listed by data.langfuse_organizations.all", org.Primary.ID)
}

// TestAccOrganizationMembershipRecoversFromDeletedKey deletes the organization key outside
// Terraform, as a user would in the Langfuse UI, and checks that the next apply converges.
func TestAccOrganizationMembershipRecoversFromDeletedKey(t *testing.T) {
	if os.Getenv("TF_ACC") != "1" {
		t.Skip("TF_ACC not set - skipping acceptance test")
	}
	testAccPreCheck(t)
	suffix := rand.Intn(1000000)

	var organizationID, deletedKeyID string
	captureKey := func(s *terraform.State) error {
		key := s.RootModule().Resources["langfuse_organization_api_key.first"]
		organizationID = key.Primary.Attributes["organization_id"]
		deletedKeyID = key.Primary.ID
		return nil
	}
	deleteKey := func() {
		client := langfuse.NewAdminClient(os.Getenv("LANGFUSE_HOST"), os.Getenv("LANGFUSE_ADMIN_KEY"))
		if err := client.DeleteOrganizationApiKey(context.Background(), organizationID, deletedKeyID); err != nil {
			t.Fatalf("delete organization key outside Terraform: %v", err)
		}
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckOrganizationsDestroyed,
		Steps: []resource.TestStep{
			{
				Config: testAccMembershipRecoveryConfig(suffix, "first", "MEMBER"),
				Check: resource.ComposeAggregateTestCheckFunc(
					captureKey,
					testAccCheckOrganizationListed,
					resource.TestCheckResourceAttr("langfuse_organization_membership.member", "role", "MEMBER"),
				),
			},
			{
				// The stored key no longer exists; a new key replaces it in configuration.
				PreConfig: deleteKey,
				Config:    testAccMembershipRecoveryConfig(suffix, "second", "MEMBER"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					func(*terraform.State) error {
						client := langfuse.NewAdminClient(os.Getenv("LANGFUSE_HOST"), os.Getenv("LANGFUSE_ADMIN_KEY"))
						if _, err := client.GetOrganizationApiKey(context.Background(), organizationID, deletedKeyID); err == nil {
							return fmt.Errorf("organization key %s still exists; the recovery path was not exercised", deletedKeyID)
						}
						return nil
					},
					resource.TestCheckResourceAttr("langfuse_organization_membership.member", "role", "MEMBER"),
					resource.TestCheckResourceAttrPair("langfuse_organization_membership.member", "organization_public_key", "langfuse_organization_api_key.second", "public_key"),
				),
			},
			{
				// Role changes keep working with the new key.
				Config: testAccMembershipRecoveryConfig(suffix, "second", "ADMIN"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("langfuse_organization_membership.member", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.TestCheckResourceAttr("langfuse_organization_membership.member", "role", "ADMIN"),
			},
		},
	})
}
