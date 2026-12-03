locals {
  smoke_hostname = "smoke.${var.domain}"
}

resource "cloudflare_zero_trust_tunnel_cloudflared" "orderly" {
  account_id = var.cloudflare_account_id
  name       = "orderly"
  config_src = "cloudflare"
}

resource "cloudflare_zero_trust_tunnel_cloudflared_config" "orderly" {
  account_id = var.cloudflare_account_id
  tunnel_id  = cloudflare_zero_trust_tunnel_cloudflared.orderly.id
  config = {
    ingress = [
      {
        hostname = local.smoke_hostname
        service  = "http://traefik.kube-system.svc.cluster.local:80"
      },
      { service = "http_status:404" },
    ]
  }
}

resource "cloudflare_dns_record" "smoke" {
  zone_id = data.cloudflare_zone.main.zone_id
  name    = local.smoke_hostname
  type    = "CNAME"
  content = "${cloudflare_zero_trust_tunnel_cloudflared.orderly.id}.cfargotunnel.com"
  proxied = true
  ttl     = 1
}
