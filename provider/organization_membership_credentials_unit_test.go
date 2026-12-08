package provider

import (
	"context"
	"fmt"
	"testing"

	"github.com/golang/mock/gomock"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	resschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/langfuse/terraform-provider-langfuse/langfuse"
	"github.com/langfuse/terraform-provider-langfuse/langfuse/mocks"
)

// credentialRecordingFactory records the key pairs used to build organization clients.
type credentialRecordingFactory struct {
	langfuse.ClientFactory
	organizationClient langfuse.OrganizationClient
	publicKeys         []string
}

func (f *credentialRecordingFactory) NewOrganizationClient(publicKey, _ string) langfuse.OrganizationClient {
	f.publicKeys = append(f.publicKeys, publicKey)
	return f.organizationClient
}

func membershipTestSchema(t *testing.T, r *organizationMembershipResource) resource.SchemaResponse {
	t.Helper()
	var schemaResp resource.SchemaResponse
	r.Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics from Schema: %v", schemaResp.Diagnostics)
	}
	return schemaResp
}

func membershipModel(publicKey string) organizationMembershipResourceModel {
	return organizationMembershipResourceModel{
		ID:                     types.StringValue("user-123"),
		Email:                  types.StringValue("person@example.com"),
		Role:                   types.StringValue("MEMBER"),
		Status:                 types.StringValue(""),
		UserID:                 types.StringValue("user-123"),
		Username:               types.StringValue(""),
		Name:                   types.StringValue("Person Example"),
		OrganizationPublicKey:  types.StringValue(publicKey),
		OrganizationPrivateKey: types.StringValue("private"),
	}
}

func TestOrganizationMembershipResourceReadRemovesStateOnRejectedCredentials(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	ctrl := gomock.NewController(t)
	clientFactory := mocks.NewMockClientFactory(ctrl)
	r := NewOrganizationMembershipResource().(*organizationMembershipResource)
	r.ClientFactory = clientFactory
	schemaResp := membershipTestSchema(t, r)

	clientFactory.OrganizationClient.EXPECT().
		GetMembership(ctx, "user-123").
		Return(nil, fmt.Errorf("listing memberships: %w", langfuse.ErrUnauthorized))

	priorState := tfsdk.State{Schema: schemaResp.Schema}
	if diags := priorState.Set(ctx, membershipModel("deleted")); diags.HasError() {
		t.Fatalf("failed to create prior state: %v", diags)
	}
	resp := resource.ReadResponse{State: priorState}
	r.Read(ctx, resource.ReadRequest{State: priorState}, &resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("rejected credentials must not fail the refresh: %v", resp.Diagnostics)
	}
	if resp.Diagnostics.WarningsCount() != 1 {
		t.Errorf("expected one warning, got %v", resp.Diagnostics)
	}
	if !resp.State.Raw.IsNull() {
		t.Error("the membership must be removed from state")
	}
}

func TestOrganizationMembershipResourceCreateMatchesEmailCaseInsensitively(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	ctrl := gomock.NewController(t)
	clientFactory := mocks.NewMockClientFactory(ctrl)
	r := NewOrganizationMembershipResource().(*organizationMembershipResource)
	r.ClientFactory = clientFactory
	schemaResp := membershipTestSchema(t, r)

	clientFactory.OrganizationClient.EXPECT().
		ListMemberships(ctx).
		Return([]langfuse.OrganizationMembership{{ID: "user-123", UserID: "user-123", Email: "Person@Example.com"}}, nil)
	// No SCIM call: the existing member is found despite the different case.
	clientFactory.OrganizationClient.EXPECT().
		UpdateMembership(ctx, "user-123", &langfuse.UpdateMembershipRequest{UserID: "user-123", Role: "ADMIN"}).
		Return(&langfuse.OrganizationMembership{ID: "user-123", UserID: "user-123", Email: "person@example.com", Role: "ADMIN"}, nil)

	plan := tfsdk.Plan{Schema: schemaResp.Schema, Raw: tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), map[string]tftypes.Value{
		"id":                       tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
		"email":                    tftypes.NewValue(tftypes.String, "person@example.com"),
		"role":                     tftypes.NewValue(tftypes.String, "ADMIN"),
		"status":                   tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
		"user_id":                  tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
		"username":                 tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
		"name":                     tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
		"organization_public_key":  tftypes.NewValue(tftypes.String, "public"),
		"organization_private_key": tftypes.NewValue(tftypes.String, "private"),
	})}
	resp := resource.CreateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	r.Create(ctx, resource.CreateRequest{Plan: plan}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics from Create: %v", resp.Diagnostics)
	}
}

func TestOrganizationMembershipResourceUpdateUsesPlannedCredentials(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	ctrl := gomock.NewController(t)
	mockFactory := mocks.NewMockClientFactory(ctrl)
	factory := &credentialRecordingFactory{ClientFactory: mockFactory, organizationClient: mockFactory.OrganizationClient}
	r := NewOrganizationMembershipResource().(*organizationMembershipResource)
	r.ClientFactory = factory
	schemaResp := membershipTestSchema(t, r)

	mockFactory.OrganizationClient.EXPECT().
		UpdateMembership(ctx, "user-123", &langfuse.UpdateMembershipRequest{Role: "MEMBER"}).
		Return(&langfuse.OrganizationMembership{ID: "user-123", UserID: "user-123", Email: "person@example.com", Role: "MEMBER"}, nil)

	state := tfsdk.State{Schema: schemaResp.Schema}
	plan := tfsdk.Plan{Schema: schemaResp.Schema}
	if diags := state.Set(ctx, membershipModel("old")); diags.HasError() {
		t.Fatalf("failed to create state: %v", diags)
	}
	if diags := plan.Set(ctx, membershipModel("new")); diags.HasError() {
		t.Fatalf("failed to create plan: %v", diags)
	}
	resp := resource.UpdateResponse{State: state}
	r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics from Update: %v", resp.Diagnostics)
	}
	if len(factory.publicKeys) != 1 || factory.publicKeys[0] != "new" {
		t.Errorf("Update must authenticate with the planned credentials, used %v", factory.publicKeys)
	}
}

func TestOrganizationMembershipResourceCredentialsDoNotRequireReplace(t *testing.T) {
	t.Parallel()

	r := NewOrganizationMembershipResource().(*organizationMembershipResource)
	schemaResp := membershipTestSchema(t, r)
	for _, name := range []string{"organization_public_key", "organization_private_key"} {
		attr, ok := schemaResp.Schema.Attributes[name].(resschema.StringAttribute)
		if !ok {
			t.Fatalf("%q must be a string attribute", name)
		}
		if len(attr.PlanModifiers) != 0 {
			t.Errorf("%q must not force replacement; rotating the key updates memberships in place", name)
		}
	}
}
