package provider

import (
	"context"
	"errors"
	"testing"

	"github.com/golang/mock/gomock"

	"github.com/langfuse/terraform-provider-langfuse/langfuse"
	"github.com/langfuse/terraform-provider-langfuse/langfuse/mocks"
)

func TestOrganizationsDataSource(t *testing.T) {
	ctrl := gomock.NewController(t)
	clientFactory := mocks.NewMockClientFactory(ctrl)
	d := &organizationsDataSource{publicAPIDataSource{ClientFactory: clientFactory}}

	clientFactory.AdminClient.EXPECT().ListOrganizations(gomock.Any()).Return([]*langfuse.Organization{
		{ID: "o1", Name: "acme", Metadata: map[string]string{"team": "a"}},
		{ID: "o2", Name: "other"},
	}, nil)
	var data organizationsDataSourceModel
	if !readDataSource(t, d, map[string]any{}, &data) {
		t.Fatal("organizations read failed")
	}
	var items []organizationsItem
	data.Organizations.ElementsAs(context.Background(), &items, false)
	if len(items) != 2 || items[0].ID.ValueString() != "o1" || items[1].Name.ValueString() != "other" || !items[1].Metadata.IsNull() {
		t.Fatalf("unexpected organizations: %+v", items)
	}
	var metadata map[string]string
	items[0].Metadata.ElementsAs(context.Background(), &metadata, false)
	if metadata["team"] != "a" {
		t.Fatalf("unexpected metadata: %v", metadata)
	}

	clientFactory.AdminClient.EXPECT().ListOrganizations(gomock.Any()).Return([]*langfuse.Organization{}, nil)
	if !readDataSource(t, d, map[string]any{}, &data) {
		t.Fatal("empty organizations read failed")
	}
	if data.Organizations.IsNull() || len(data.Organizations.Elements()) != 0 {
		t.Fatalf("no organizations must be an empty list, got %v", data.Organizations)
	}

	clientFactory.AdminClient.EXPECT().ListOrganizations(gomock.Any()).Return(nil, errors.New("denied"))
	if readDataSource(t, d, map[string]any{}, &data) {
		t.Fatal("expected the API error to be reported")
	}
}
