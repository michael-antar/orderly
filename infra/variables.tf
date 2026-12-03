variable "domain" {
  description = "Apex domain registered on Cloudflare."
  type        = string
}

variable "cloudflare_account_id" {
  description = "Account that owns the zone and tunnel."
  type        = string
}

variable "state_passphrase" {
  description = "Off-host OpenTofu state and plan encryption passphrase."
  type        = string
  sensitive   = true
  ephemeral   = true
}
