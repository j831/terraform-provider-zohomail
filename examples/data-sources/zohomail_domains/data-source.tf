data "zohomail_domains" "all" {}

output "domain_names" {
  value = data.zohomail_domains.all.domains[*].domain_name
}
