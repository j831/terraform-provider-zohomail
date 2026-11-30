// Copyright (c) 2026 Kefjbo
// SPDX-License-Identifier: Apache-2.0

package zohomail

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestClientListDomains(t *testing.T) {
	t.Parallel()

	client := testClient(t, http.MethodGet, "/api/organization/org/domains", "",
		`{"status":{"code":200},"data":{"domainVO":[`+
			`{"domainName":"example.com","domainId":"1","primary":true,"mailHostingEnabled":true,"verificationStatus":true,"mxstatus":"enabled","spfstatus":false,"catchAllAddress":"support@example.com","dkimDetailList":[{"selector":"zmail","isDefault":true,"dkimId":"dk-1"}]},`+
			`{"domainName":"example.net","domainId":"2","isDomainAlias":true}`+
			`]}}`)

	got, err := client.ListDomains(context.Background())
	if err != nil {
		t.Fatalf("ListDomains returned error: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 domains, got %d", len(got))
	}
	if got[0].DomainName != testDomainExample || !got[0].IsPrimary || got[0].CatchAllAddress != testSupportEmail {
		t.Fatalf("unexpected first domain: %#v", got[0])
	}
	if len(got[0].DKIMDetails) != 1 || got[0].DKIMDetails[0].DKIMID != "dk-1" {
		t.Fatalf("unexpected DKIM details: %#v", got[0].DKIMDetails)
	}
	if !got[1].IsDomainAlias {
		t.Fatalf("expected second domain to be an alias: %#v", got[1])
	}
}

func TestClientListMailboxesPaginates(t *testing.T) {
	t.Parallel()

	const total = mailboxPageSize + 3
	var starts []int

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != testOrgAccountsPath {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}

		start, _ := strconv.Atoi(r.URL.Query().Get("start"))
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		starts = append(starts, start)

		var items []string
		for i := start; i < total && i < start+limit; i++ {
			items = append(items, fmt.Sprintf(`{"zuid":%d,"accountId":"a%d","role":"member","emailAddress":[{"mailId":"user%d@example.com","isPrimary":true}]}`, 1000+i, i, i))
		}

		_, _ = io.WriteString(w, `{"status":{"code":200},"data":[`+strings.Join(items, ",")+`]}`)
	}))
	t.Cleanup(server.Close)

	client := &Client{accessToken: "token", baseURL: server.URL, httpClient: server.Client(), organizationID: "org"}

	got, err := client.ListMailboxes(context.Background())
	if err != nil {
		t.Fatalf("ListMailboxes returned error: %v", err)
	}
	if len(got) != total {
		t.Fatalf("expected %d mailboxes, got %d", total, len(got))
	}
	if len(starts) != 2 || starts[0] != 0 || starts[1] != mailboxPageSize {
		t.Fatalf("unexpected page starts: %v", starts)
	}
	if got[0].Role != "member" || got[0].MailboxAddress != "user0@example.com" {
		t.Fatalf("expected role and primary address fallbacks, got %#v", got[0])
	}
}

func TestClientListMailboxesAcceptsSingleObject(t *testing.T) {
	t.Parallel()

	client := testClient(t, http.MethodGet, testOrgAccountsPath, "",
		`{"status":{"code":200},"data":{"zuid":1001,"accountId":"2002","mailboxAddress":"support@example.com","roleName":"admin"}}`)

	got, err := client.ListMailboxes(context.Background())
	if err != nil {
		t.Fatalf("ListMailboxes returned error: %v", err)
	}
	if len(got) != 1 || got[0].ZUID != "1001" || got[0].Role != "admin" {
		t.Fatalf("unexpected mailboxes: %#v", got)
	}
}

func TestConvertDKIMFallsBackToIsVerified(t *testing.T) {
	t.Parallel()

	verified, unverified := true, false

	cases := []struct {
		name string
		raw  rawDKIM
		want string
	}{
		{name: "isVerified true", raw: rawDKIM{IsVerified: &verified}, want: "true"},
		{name: "isVerified false", raw: rawDKIM{IsVerified: &unverified}, want: "false"},
		{name: "dkimStatus wins", raw: rawDKIM{DKIMStatus: "verified", IsVerified: &unverified}, want: "verified"},
		{name: "neither present", raw: rawDKIM{}, want: ""},
	}

	for _, tc := range cases {
		if got := convertDKIM(tc.raw).Status; got != tc.want {
			t.Errorf("%s: got status %q want %q", tc.name, got, tc.want)
		}
	}
}

func TestClientGetDomainReadsDKIMIsVerified(t *testing.T) {
	t.Parallel()

	client := testClient(t, http.MethodGet, testDomainPath, "",
		`{"status":{"code":200},"data":{"domainName":"example.com","dkimstatus":true,"dkimDetailList":[{"isDefault":true,"isVerified":true,"selector":"zoho","publicKey":"v=DKIM1; k=rsa; p=abc","hashType":"sha256","dkimId":"dk-1"}]}}`)

	got, err := client.GetDomain(context.Background(), testDomainExample)
	if err != nil {
		t.Fatalf("GetDomain returned error: %v", err)
	}
	if len(got.DKIMDetails) != 1 || got.DKIMDetails[0].Status != "true" {
		t.Fatalf("expected verified DKIM detail, got %#v", got.DKIMDetails)
	}
}
