package provider

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/langfuse/terraform-provider-langfuse/langfuse"
)

var _ resource.Resource = &organizationMembershipResource{}
var _ resource.ResourceWithImportState = &organizationMembershipResource{}

func NewOrganizationMembershipResource() resource.Resource {
	return &organizationMembershipResource{}
}

type organizationMembershipResourceModel struct {
	ID                     types.String `tfsdk:"id"`
	Email                  types.String `tfsdk:"email"`
	Role                   types.String `tfsdk:"role"`
	Status                 types.String `tfsdk:"status"`
	UserID                 types.String `tfsdk:"user_id"`
	Username               types.String `tfsdk:"username"`
	Name                   types.String `tfsdk:"name"`
	OrganizationPublicKey  types.String `tfsdk:"organization_public_key"`
	OrganizationPrivateKey types.String `tfsdk:"organization_private_key"`
}

type organizationMembershipResource struct {
	ClientFactory langfuse.ClientFactory
}

func (r *organizationMembershipResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	clientFactory, ok := req.ProviderData.(langfuse.ClientFactory)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected langfuse.ClientFactory, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}

	r.ClientFactory = clientFactory
}

func (r *organizationMembershipResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_organization_membership"
}

func (r *organizationMembershipResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manage a user's role in a Langfuse organization using organization-scoped credentials. " +
			"The resource uses SCIM to create a user when necessary, which requires Enterprise support. " +
			"Destroy removes organization membership, not the user account. Changing email replaces the resource; changing organization credentials updates it in place. " +
			"The new credentials must belong to the same organization; to move a member to another organization, replace the resource. " +
			"If the stored credentials are rejected (401), for example because the API key was deleted, the membership is removed from state and recreated with the configured credentials on the next apply. " +
			"A 401 can also come from a wrong host or a proxy, and a destroy with rejected credentials leaves the member in the organization. " +
			"Import format: user_id,organization_public_key,organization_private_key. Import credentials are stored in state. " +
			"status and username are deprecated compatibility attributes because the API does not return them.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The user ID of the organization membership.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"email": schema.StringAttribute{
				Description: "The email address of the user to invite.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"role": schema.StringAttribute{
				Description: "The role to assign to the user. Valid values are: OWNER, ADMIN, MEMBER, VIEWER, NONE.",
				Required:    true,
			},
			"status": schema.StringAttribute{
				Description:        "Deprecated compatibility attribute. Langfuse does not return membership status; it remains an empty string for existing state compatibility.",
				Computed:           true,
				DeprecationMessage: "Langfuse does not return membership status. This attribute is deprecated and will be removed in a future major version.",
			},
			"user_id": schema.StringAttribute{
				Description: "The unique identifier of the user.",
				Computed:    true,
			},
			"username": schema.StringAttribute{
				Description:        "Deprecated compatibility attribute. Langfuse does not return a membership username; it remains an empty string for existing state compatibility.",
				Computed:           true,
				DeprecationMessage: "Langfuse does not return a membership username. This attribute is deprecated and will be removed in a future major version.",
			},
			"name": schema.StringAttribute{
				Description: "The name of the user, as returned by Langfuse.",
				Computed:    true,
			},
			"organization_public_key": schema.StringAttribute{
				Required:    true,
				Sensitive:   true,
				Description: "Organization public key to authenticate the call.",
			},
			"organization_private_key": schema.StringAttribute{
				Required:    true,
				Sensitive:   true,
				Description: "Organization private key to authenticate the call.",
			},
		},
	}
}

func (r *organizationMembershipResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan organizationMembershipResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Validate role is one of the allowed values
	validRoles := []string{"OWNER", "ADMIN", "MEMBER", "VIEWER", "NONE"}
	role := plan.Role.ValueString()
	isValidRole := false
	for _, validRole := range validRoles {
		if role == validRole {
			isValidRole = true
			break
		}
	}
	if !isValidRole {
		resp.Diagnostics.AddError(
			"Invalid Role",
			fmt.Sprintf("Role must be one of: %s. Got: %s", strings.Join(validRoles, ", "), role),
		)
		return
	}

	organizationClient := r.ClientFactory.NewOrganizationClient(plan.OrganizationPublicKey.ValueString(), plan.OrganizationPrivateKey.ValueString())

	email := plan.Email.ValueString()

	// Check if the user already exists in the organization
	memberships, err := organizationClient.ListMemberships(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Error listing current memberships", err.Error())
		return
	}

	var existingMembership *langfuse.OrganizationMembership
	for i := range memberships {
		if strings.EqualFold(memberships[i].Email, email) {
			existingMembership = &memberships[i]
			break
		}
	}

	// If user doesn't exist in organization, create them via SCIM
	if existingMembership == nil {
		scimRequest := &langfuse.SCIMUserRequest{
			UserName: email,
			Active:   true,
			Emails: []struct {
				Value   string `json:"value"`
				Primary bool   `json:"primary"`
			}{
				{
					Value:   email,
					Primary: true,
				},
			},
		}

		scimUser, err := organizationClient.CreateSCIMUser(ctx, scimRequest)
		if err != nil {
			resp.Diagnostics.AddError(
				"Error creating user via SCIM",
				fmt.Sprintf("Failed to create user with email %s: %v. User may already exist in Langfuse system.", email, err),
			)
			return
		}

		// Refresh membership list to find the newly created user membership
		memberships, err := organizationClient.ListMemberships(ctx)
		if err != nil {
			resp.Diagnostics.AddError("Error listing memberships after SCIM user creation", err.Error())
			return
		}

		var newMembership *langfuse.OrganizationMembership
		for i := range memberships {
			if memberships[i].UserID == scimUser.ID {
				newMembership = &memberships[i]
				break
			}
		}

		if newMembership == nil {
			resp.Diagnostics.AddError(
				"Error finding new membership",
				fmt.Sprintf("User was created via SCIM but membership not found in organization. UserID: %s", scimUser.ID),
			)
			return
		}

		// Now update their role via membership endpoint
		updateRequest := &langfuse.UpdateMembershipRequest{
			UserID: scimUser.ID,
			Role:   role,
		}

		membership, err := organizationClient.UpdateMembership(ctx, newMembership.ID, updateRequest)
		if err != nil {
			resp.Diagnostics.AddError("Error updating membership role", err.Error())
			return
		}

		plan.ID = types.StringValue(membership.UserID)
		plan.Email = types.StringValue(membership.Email)
		plan.Role = types.StringValue(membership.Role)
		plan.Status = types.StringValue(membership.Status)
		plan.UserID = types.StringValue(membership.UserID)
		plan.Username = types.StringValue(membership.Username)
		plan.Name = types.StringValue(membership.Name)
	} else {
		// User already exists in organization, update their role
		updateRequest := &langfuse.UpdateMembershipRequest{
			UserID: existingMembership.UserID,
			Role:   role,
		}

		membership, err := organizationClient.UpdateMembership(ctx, existingMembership.ID, updateRequest)
		if err != nil {
			resp.Diagnostics.AddError("Error updating membership role", err.Error())
			return
		}

		plan.ID = types.StringValue(membership.UserID)
		plan.Email = types.StringValue(membership.Email)
		plan.Role = types.StringValue(membership.Role)
		plan.Status = types.StringValue(membership.Status)
		plan.UserID = types.StringValue(membership.UserID)
		plan.Username = types.StringValue(membership.Username)
		plan.Name = types.StringValue(membership.Name)
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *organizationMembershipResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state organizationMembershipResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if r.ClientFactory == nil {
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
		return
	}

	organizationClient := r.ClientFactory.NewOrganizationClient(state.OrganizationPublicKey.ValueString(), state.OrganizationPrivateKey.ValueString())

	membership, err := organizationClient.GetMembership(ctx, state.ID.ValueString())
	if err != nil {
		if errors.Is(err, langfuse.ErrMembershipNotFound) {
			resp.State.RemoveResource(ctx)
			return
		}
		if errors.Is(err, langfuse.ErrUnauthorized) {
			resp.Diagnostics.AddWarning("Organization credentials rejected",
				fmt.Sprintf("The stored organization credentials for %s were rejected (%v). The membership is removed from state and recreated with the configured credentials on the next apply. If the API key was not deleted, check the provider host and any proxy.", state.Email.ValueString(), err))
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading membership", err.Error())
		return
	}

	state.Email = types.StringValue(membership.Email)
	state.Role = types.StringValue(membership.Role)
	state.Status = types.StringValue(membership.Status)
	state.UserID = types.StringValue(membership.UserID)
	state.Username = types.StringValue(membership.Username)
	state.Name = types.StringValue(membership.Name)
	state.ID = membershipResourceID(state.ID, membership.UserID)

	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (r *organizationMembershipResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan organizationMembershipResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state organizationMembershipResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Validate role is one of the allowed values
	validRoles := []string{"OWNER", "ADMIN", "MEMBER", "VIEWER", "NONE"}
	role := plan.Role.ValueString()
	isValidRole := false
	for _, validRole := range validRoles {
		if role == validRole {
			isValidRole = true
			break
		}
	}
	if !isValidRole {
		resp.Diagnostics.AddError(
			"Invalid Role",
			fmt.Sprintf("Role must be one of: %s. Got: %s", strings.Join(validRoles, ", "), role),
		)
		return
	}

	organizationClient := r.ClientFactory.NewOrganizationClient(plan.OrganizationPublicKey.ValueString(), plan.OrganizationPrivateKey.ValueString())

	updateRequest := &langfuse.UpdateMembershipRequest{
		Role: role,
	}

	membership, err := organizationClient.UpdateMembership(ctx, state.ID.ValueString(), updateRequest)
	if err != nil {
		resp.Diagnostics.AddError("Error updating membership", err.Error())
		return
	}

	plan.ID = membershipResourceID(state.ID, membership.UserID)
	plan.Email = types.StringValue(membership.Email)
	plan.Role = types.StringValue(membership.Role)
	plan.Status = types.StringValue(membership.Status)
	plan.UserID = types.StringValue(membership.UserID)
	plan.Username = types.StringValue(membership.Username)
	plan.Name = types.StringValue(membership.Name)

	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func membershipResourceID(currentID types.String, userID string) types.String {
	if !currentID.IsNull() && !currentID.IsUnknown() && currentID.ValueString() != "" {
		return currentID
	}

	return types.StringValue(userID)
}

func (r *organizationMembershipResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state organizationMembershipResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	organizationClient := r.ClientFactory.NewOrganizationClient(state.OrganizationPublicKey.ValueString(), state.OrganizationPrivateKey.ValueString())

	err := organizationClient.RemoveMember(ctx, state.UserID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error removing member", err.Error())
		return
	}
}

func (r *organizationMembershipResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.Split(req.ID, ",")
	if len(parts) == 1 {
		resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
		return
	}
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		resp.Diagnostics.AddError("Invalid import format",
			"Import ID must be in format: user_id,organization_public_key,organization_private_key")
		return
	}
	client := r.ClientFactory.NewOrganizationClient(parts[1], parts[2])
	membership, err := client.GetMembership(ctx, parts[0])
	if err != nil {
		resp.Diagnostics.AddError("Error importing organization membership", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &organizationMembershipResourceModel{
		ID:                     types.StringValue(membership.UserID),
		Email:                  types.StringValue(membership.Email),
		Role:                   types.StringValue(membership.Role),
		Status:                 types.StringValue(membership.Status),
		UserID:                 types.StringValue(membership.UserID),
		Username:               types.StringValue(membership.Username),
		Name:                   types.StringValue(membership.Name),
		OrganizationPublicKey:  types.StringValue(parts[1]),
		OrganizationPrivateKey: types.StringValue(parts[2]),
	})...)
}
