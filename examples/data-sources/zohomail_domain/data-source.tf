data "zohomail_domain" "example" {
  domain_name = "example.com"
}

output "example_dkim_selectors" {
  value = data.zohomail_domain.example.dkim[*].selector
}
