// Copyright (c) 2026 Kefjbo
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

const (
	testDomainsResponse  = `{"status":{"code":200},"data":{"domainVO":[{"domainName":"example.com","domainId":"1","primary":true,"dkimDetailList":[{"selector":"zmail","isDefault":true,"dkimId":"dk-1"}]}]}}`
	testDomainResponse   = `{"status":{"code":200},"data":{"domainName":"example.com","domainId":"1","primary":true,"catchAllAddress":"support@example.com"}}`
	testAccountsResponse = `{"status":{"code":200},"data":[` +
		`{"zuid":1001,"accountId":"2002","role":"admin","emailAddress":[{"mailId":"jay@example.com","isPrimary":true},{"mailId":"info@example.com","isAlias":true}]},` +
		`{"zuid":1003,"accountId":"2004","role":"member","emailAddress":[{"mailId":"support@example.com","isPrimary":true}]}]}`
)

func jsonResponder(t *testing.T, routes map[string]string) roundTripFunc {
	t.Helper()

	return func(req *http.Request) (*http.Response, error) {
		body, ok := routes[req.URL.Path]
		if !ok {
			t.Fatalf("unexpected request path: %s", req.URL.Path)
		}

		return &http.Response{
			Status:     "200 OK",
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(body)),
		}, nil
	}
}

// readDataSource runs Read with the given config attributes set and all others null.
func readDataSource(t *testing.T, ds datasource.DataSource, config map[string]string) (tfsdk.State, bool) {
	t.Helper()

	ctx := context.Background()
	schemaResp := &datasource.SchemaResponse{}
	ds.Schema(ctx, datasource.SchemaRequest{}, schemaResp)

	objectType := schemaResp.Schema.Type().TerraformType(ctx).(tftypes.Object)
	values := map[string]tftypes.Value{}
	for name, attrType := range objectType.AttributeTypes {
		if value, ok := config[name]; ok {
			values[name] = tftypes.NewValue(tftypes.String, value)
			continue
		}

		values[name] = tftypes.NewValue(attrType, nil)
	}

	raw := tftypes.NewValue(objectType, values)
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema, Raw: raw}}
	ds.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: schemaResp.Schema, Raw: raw}}, resp)
	if resp.Diagnostics.HasError() {
		t.Logf("diagnostics: %v", resp.Diagnostics)
		return resp.State, false
	}

	return resp.State, true
}

func TestDomainsDataSourceRead(t *testing.T) {
	t.Parallel()

	ds := &domainsDataSource{client: testZohoClient(t, jsonResponder(t, map[string]string{
		"/api/organization/org/domains": testDomainsResponse,
	}))}

	state, ok := readDataSource(t, ds, nil)
	if !ok {
		t.Fatal("unexpected read error")
	}

	var dkimID types.String
	state.GetAttribute(context.Background(), path.Root("domains").AtListIndex(0).AtName("dkim").AtListIndex(0).AtName("dkim_id"), &dkimID)
	if dkimID.ValueString() != "dk-1" {
		t.Fatalf("unexpected dkim_id: %q", dkimID.ValueString())
	}
}

func TestDomainDataSourceRead(t *testing.T) {
	t.Parallel()

	ds := &domainDataSource{client: testZohoClient(t, jsonResponder(t, map[string]string{
		"/api/organization/org/domains/example.com": testDomainResponse,
	}))}

	state, ok := readDataSource(t, ds, map[string]string{"domain_name": "example.com"})
	if !ok {
		t.Fatal("unexpected read error")
	}

	var catchAll types.String
	state.GetAttribute(context.Background(), path.Root("catch_all_address"), &catchAll)
	if catchAll.ValueString() != "support@example.com" {
		t.Fatalf("unexpected catch_all_address: %q", catchAll.ValueString())
	}
}

func TestMailboxDataSourceFindsAlias(t *testing.T) {
	t.Parallel()

	ds := &mailboxDataSource{client: testZohoClient(t, jsonResponder(t, map[string]string{
		"/api/organization/org/accounts": testAccountsResponse,
	}))}

	state, ok := readDataSource(t, ds, map[string]string{"email_address": "INFO@example.com"})
	if !ok {
		t.Fatal("unexpected read error")
	}

	var id, mailboxAddress types.String
	state.GetAttribute(context.Background(), path.Root("id"), &id)
	state.GetAttribute(context.Background(), path.Root("mailbox_address"), &mailboxAddress)
	if id.ValueString() != "1001" || mailboxAddress.ValueString() != "jay@example.com" {
		t.Fatalf("unexpected mailbox: id=%q address=%q", id.ValueString(), mailboxAddress.ValueString())
	}
}

func TestMailboxDataSourceNotFound(t *testing.T) {
	t.Parallel()

	ds := &mailboxDataSource{client: testZohoClient(t, jsonResponder(t, map[string]string{
		"/api/organization/org/accounts": testAccountsResponse,
	}))}

	if _, ok := readDataSource(t, ds, map[string]string{"email_address": "nobody@example.com"}); ok {
		t.Fatal("expected an error for an unknown address")
	}
}

func TestMailboxesDataSourceRead(t *testing.T) {
	t.Parallel()

	ds := &mailboxesDataSource{client: testZohoClient(t, jsonResponder(t, map[string]string{
		"/api/organization/org/accounts": testAccountsResponse,
	}))}

	state, ok := readDataSource(t, ds, nil)
	if !ok {
		t.Fatal("unexpected read error")
	}

	var mailboxes types.List
	state.GetAttribute(context.Background(), path.Root("mailboxes"), &mailboxes)
	if len(mailboxes.Elements()) != 2 {
		t.Fatalf("expected 2 mailboxes, got %d", len(mailboxes.Elements()))
	}
}
