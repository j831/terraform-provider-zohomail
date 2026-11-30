// Copyright (c) 2026 Kefjbo
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/kefapps/terraform-provider-zohomail/internal/zohomail"
)

var (
	_ datasource.DataSource              = &domainDataSource{}
	_ datasource.DataSourceWithConfigure = &domainDataSource{}
	_ datasource.DataSource              = &domainsDataSource{}
	_ datasource.DataSourceWithConfigure = &domainsDataSource{}
)

type domainDetailsModel struct {
	CatchAllAddress           string            `tfsdk:"catch_all_address"`
	DKIM                      []domainDKIMModel `tfsdk:"dkim"`
	DomainID                  string            `tfsdk:"domain_id"`
	DomainName                string            `tfsdk:"domain_name"`
	IsDomainAlias             bool              `tfsdk:"is_domain_alias"`
	IsPrimary                 bool              `tfsdk:"is_primary"`
	MailHostingEnabled        bool              `tfsdk:"mail_hosting_enabled"`
	MXStatus                  string            `tfsdk:"mx_status"`
	SPFStatus                 string            `tfsdk:"spf_status"`
	SubdomainStrippingEnabled bool              `tfsdk:"subdomain_stripping_enabled"`
	VerificationStatus        string            `tfsdk:"verification_status"`
}

type domainDKIMModel struct {
	DKIMID    string `tfsdk:"dkim_id"`
	IsDefault bool   `tfsdk:"is_default"`
	PublicKey string `tfsdk:"public_key"`
	Selector  string `tfsdk:"selector"`
	Status    string `tfsdk:"status"`
}

type domainDataSourceModel struct {
	domainDetailsModel
	ID types.String `tfsdk:"id"`
}

type domainsDataSourceModel struct {
	Domains []domainDetailsModel `tfsdk:"domains"`
	ID      types.String         `tfsdk:"id"`
}

func domainDetailsAttributes(lookupByName bool) map[string]schema.Attribute {
	domainName := schema.StringAttribute{
		Computed:            true,
		MarkdownDescription: "Zoho Mail domain name.",
	}
	if lookupByName {
		domainName = schema.StringAttribute{
			Required:            true,
			MarkdownDescription: "Zoho Mail domain name to look up.",
		}
	}

	return map[string]schema.Attribute{
		"domain_name": domainName,
		"domain_id": schema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "Zoho Mail domain identifier.",
		},
		"catch_all_address": schema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "Catch-all address configured for the domain, if any.",
		},
		"is_domain_alias": schema.BoolAttribute{
			Computed:            true,
			MarkdownDescription: "Whether the domain is an alias of another domain.",
		},
		"is_primary": schema.BoolAttribute{
			Computed:            true,
			MarkdownDescription: "Whether the domain is the organization's primary domain.",
		},
		"mail_hosting_enabled": schema.BoolAttribute{
			Computed:            true,
			MarkdownDescription: "Whether mail hosting is enabled for the domain.",
		},
		"mx_status": schema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "MX verification status reported by Zoho Mail.",
		},
		"spf_status": schema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "SPF verification status reported by Zoho Mail.",
		},
		"subdomain_stripping_enabled": schema.BoolAttribute{
			Computed:            true,
			MarkdownDescription: "Whether subdomain stripping is enabled.",
		},
		"verification_status": schema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "Domain ownership verification status.",
		},
		"dkim": schema.ListNestedAttribute{
			Computed:            true,
			MarkdownDescription: "DKIM selectors configured for the domain.",
			NestedObject: schema.NestedAttributeObject{
				Attributes: map[string]schema.Attribute{
					"dkim_id": schema.StringAttribute{
						Computed:            true,
						MarkdownDescription: "DKIM selector identifier. Combine with the domain name to import `zohomail_domain_dkim`.",
					},
					"selector": schema.StringAttribute{
						Computed:            true,
						MarkdownDescription: "DKIM selector name.",
					},
					"is_default": schema.BoolAttribute{
						Computed:            true,
						MarkdownDescription: "Whether this selector is the default for the domain.",
					},
					"public_key": schema.StringAttribute{
						Computed:            true,
						MarkdownDescription: "Public key to publish in DNS, when returned by Zoho Mail.",
					},
					"status": schema.StringAttribute{
						Computed:            true,
						MarkdownDescription: "DKIM verification status.",
					},
				},
			},
		},
	}
}

func domainDetailsFromRemote(remote zohomail.Domain) domainDetailsModel {
	details := domainDetailsModel{
		CatchAllAddress:           remote.CatchAllAddress,
		DKIM:                      make([]domainDKIMModel, 0, len(remote.DKIMDetails)),
		DomainID:                  remote.DomainID,
		DomainName:                remote.DomainName,
		IsDomainAlias:             remote.IsDomainAlias,
		IsPrimary:                 remote.IsPrimary,
		MailHostingEnabled:        remote.MailHostingEnabled,
		MXStatus:                  remote.MXStatus,
		SPFStatus:                 remote.SPFStatus,
		SubdomainStrippingEnabled: remote.SubDomainStripping,
		VerificationStatus:        remote.VerificationStatus,
	}

	for _, dkim := range remote.DKIMDetails {
		details.DKIM = append(details.DKIM, domainDKIMModel{
			DKIMID:    dkim.DKIMID,
			IsDefault: dkim.IsDefault,
			PublicKey: dkim.PublicKey,
			Selector:  dkim.Selector,
			Status:    dkim.Status,
		})
	}

	return details
}

type domainDataSource struct {
	client *zohomail.Client
}

func NewDomainDataSource() datasource.DataSource {
	return &domainDataSource{}
}

func (d *domainDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_domain"
}

func (d *domainDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configuredDataSourceClient(req, resp)
}

func (d *domainDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attributes := domainDetailsAttributes(true)
	attributes["id"] = schema.StringAttribute{
		Computed:            true,
		MarkdownDescription: "Data source identifier. Equal to `domain_name`.",
	}

	resp.Schema = schema.Schema{
		MarkdownDescription: "Read an existing Zoho Mail domain, including verification state and DKIM selectors.",
		Attributes:          attributes,
	}
}

func (d *domainDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var configured types.String

	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("domain_name"), &configured)...)
	if resp.Diagnostics.HasError() {
		return
	}

	domainName := strings.TrimSpace(configured.ValueString())

	remote, err := d.client.GetDomain(ctx, domainName)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read Zoho Mail domain", err.Error())
		return
	}

	state := domainDataSourceModel{
		domainDetailsModel: domainDetailsFromRemote(*remote),
		ID:                 types.StringValue(domainName),
	}
	if state.DomainName == "" {
		state.DomainName = domainName
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

type domainsDataSource struct {
	client *zohomail.Client
}

func NewDomainsDataSource() datasource.DataSource {
	return &domainsDataSource{}
}

func (d *domainsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_domains"
}

func (d *domainsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = configuredDataSourceClient(req, resp)
}

func (d *domainsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "List every domain in the Zoho Mail organization.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Data source identifier. Equal to the organization ID.",
			},
			"domains": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Domains in the organization.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: domainDetailsAttributes(false),
				},
			},
		},
	}
}

func (d *domainsDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	remote, err := d.client.ListDomains(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Unable to list Zoho Mail domains", err.Error())
		return
	}

	state := domainsDataSourceModel{
		Domains: make([]domainDetailsModel, 0, len(remote)),
		ID:      types.StringValue(d.client.OrganizationID()),
	}
	for _, domain := range remote {
		state.Domains = append(state.Domains, domainDetailsFromRemote(domain))
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}
