// Copyright (c) 2026 Kefjbo
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/kefapps/terraform-provider-zohomail/internal/zohomail"
)

var (
	_ datasource.DataSource              = &mailboxDataSource{}
	_ datasource.DataSourceWithConfigure = &mailboxDataSource{}
	_ datasource.DataSource              = &mailboxesDataSource{}
	_ datasource.DataSourceWithConfigure = &mailboxesDataSource{}
)

type mailboxDetailsModel struct {
	AccountID      string   `tfsdk:"account_id"`
	Country        string   `tfsdk:"country"`
	DisplayName    string   `tfsdk:"display_name"`
	EmailAddresses []string `tfsdk:"email_addresses"`
	FirstName      string   `tfsdk:"first_name"`
	Language       string   `tfsdk:"language"`
	LastName       string   `tfsdk:"last_name"`
	MailboxAddress string   `tfsdk:"mailbox_address"`
	MailboxID      string   `tfsdk:"mailbox_id"`
	MailboxStatus  string   `tfsdk:"mailbox_status"`
	Role           string   `tfsdk:"role"`
	TimeZone       string   `tfsdk:"time_zone"`
}

type mailboxDataSourceModel struct {
	mailboxDetailsModel
	EmailAddress types.String `tfsdk:"email_address"`
	ID           types.String `tfsdk:"id"`
}

type mailboxesDataSourceModel struct {
	ID        types.String          `tfsdk:"id"`
	Mailboxes []mailboxDetailsModel `tfsdk:"mailboxes"`
}

func mailboxDetailsAttributes() map[string]schema.Attribute {
	computedString := func(description string) schema.StringAttribute {
		return schema.StringAttribute{Computed: true, MarkdownDescription: description}
	}

	return map[string]schema.Attribute{
		"mailbox_id":      computedString("Zoho user identifier (zuid). Use it as `mailbox_id` on mailbox resources and as the `zohomail_mailbox` import ID."),
		"account_id":      computedString("Zoho Mail account identifier."),
		"mailbox_address": computedString("Primary mailbox address."),
		"display_name":    computedString("Display name."),
		"first_name":      computedString("First name."),
		"last_name":       computedString("Last name."),
		"role":            computedString("Organization role."),
		"country":         computedString("Country code."),
		"language":        computedString("Language code."),
		"time_zone":       computedString("Time zone."),
		"mailbox_status":  computedString("Mailbox status reported by Zoho Mail."),
		"email_addresses": schema.ListAttribute{
			Computed:            true,
			ElementType:         types.StringType,
			MarkdownDescription: "All addresses on the mailbox, including aliases, sorted.",
		},
	}
}

func mailboxDetailsFromRemote(remote zohomail.Mailbox) mailboxDetailsModel {
	return mailboxDetailsModel{
		AccountID:      remote.AccountID,
		Country:        remote.Country,
		DisplayName:    remote.DisplayName,
		EmailAddresses: sortedStrings(remote.EmailAddresses),
		FirstName:      remote.FirstName,
		Language:       remote.Language,
		LastName:       remote.LastName,
		MailboxAddress: remote.MailboxAddress,
		MailboxID:      remote.ZUID,
		MailboxStatus:  remote.MailboxStatus,
		Role:           remote.Role,
		TimeZone:       remote.TimeZone,
	}
}

// findMailboxByAddress matches the primary address or any alias, ignoring case.
func findMailboxByAddress(mailboxes []zohomail.Mailbox, address string) (zohomail.Mailbox, bool) {
	for _, mailbox := range mailboxes {
		if strings.EqualFold(mailbox.MailboxAddress, address) {
			return mailbox, true
		}

		if slices.ContainsFunc(mailbox.EmailAddresses, func(candidate string) bool {
			return strings.EqualFold(candidate, address)
		}) {
			return mailbox, true
		}
	}

	return zohomail.Mailbox{}, false
}

type mailboxDataSource struct {
	client *zohomail.Client
}

func NewMailboxDataSource() datasource.DataSource {
	return &mailboxDataSource{}
}

func (d *mailboxDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_mailbox"
}

func (d *mailboxDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configuredDataSourceClient(req, resp)
}

func (d *mailboxDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attributes := mailboxDetailsAttributes()
	attributes["email_address"] = schema.StringAttribute{
		Required:            true,
		MarkdownDescription: "Primary address or alias of the mailbox to look up.",
	}
	attributes["id"] = schema.StringAttribute{
		Computed:            true,
		MarkdownDescription: "Data source identifier. Equal to `mailbox_id`.",
	}

	resp.Schema = schema.Schema{
		MarkdownDescription: "Look up an existing Zoho Mail mailbox by primary address or alias.",
		Attributes:          attributes,
	}
}

func (d *mailboxDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var configured types.String

	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("email_address"), &configured)...)
	if resp.Diagnostics.HasError() {
		return
	}

	address := strings.TrimSpace(configured.ValueString())

	mailboxes, err := d.client.ListMailboxes(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Unable to list Zoho Mail mailboxes", err.Error())
		return
	}

	remote, ok := findMailboxByAddress(mailboxes, address)
	if !ok {
		resp.Diagnostics.AddError("Zoho Mail mailbox not found", fmt.Sprintf("No mailbox in the organization has the address %q.", address))
		return
	}

	state := mailboxDataSourceModel{
		mailboxDetailsModel: mailboxDetailsFromRemote(remote),
		EmailAddress:        configured,
		ID:                  types.StringValue(remote.ZUID),
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

type mailboxesDataSource struct {
	client *zohomail.Client
}

func NewMailboxesDataSource() datasource.DataSource {
	return &mailboxesDataSource{}
}

func (d *mailboxesDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_mailboxes"
}

func (d *mailboxesDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configuredDataSourceClient(req, resp)
}

func (d *mailboxesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "List every mailbox (user account) in the Zoho Mail organization.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Data source identifier. Equal to the organization ID.",
			},
			"mailboxes": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Mailboxes in the organization.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: mailboxDetailsAttributes(),
				},
			},
		},
	}
}

func (d *mailboxesDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	remote, err := d.client.ListMailboxes(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Unable to list Zoho Mail mailboxes", err.Error())
		return
	}

	state := mailboxesDataSourceModel{
		ID:        types.StringValue(d.client.OrganizationID()),
		Mailboxes: make([]mailboxDetailsModel, 0, len(remote)),
	}
	for _, mailbox := range remote {
		state.Mailboxes = append(state.Mailboxes, mailboxDetailsFromRemote(mailbox))
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}
