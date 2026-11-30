data "zohomail_mailbox" "support" {
  email_address = "support@example.com"
}

resource "zohomail_mailbox_alias" "sales" {
  mailbox_id  = data.zohomail_mailbox.support.mailbox_id
  email_alias = "sales@example.com"
}
