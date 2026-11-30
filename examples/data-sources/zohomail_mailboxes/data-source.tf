data "zohomail_mailboxes" "all" {}

output "mailbox_ids" {
  value = { for m in data.zohomail_mailboxes.all.mailboxes : m.mailbox_address => m.mailbox_id }
}
