terraform {
  required_version = ">= 1.13.0"

  backend "s3" {
    key                         = "cloudflare.tfstate"
    region                      = "auto"
    use_path_style              = true
    skip_credentials_validation = true
    skip_region_validation      = true
    skip_requesting_account_id  = true
    skip_metadata_api_check     = true
    skip_s3_checksum            = true
  }

  encryption {
    key_provider "pbkdf2" "r2" {
      passphrase = var.state_passphrase
    }
    method "aes_gcm" "r2" {
      keys = key_provider.pbkdf2.r2
    }
    state {
      method   = method.aes_gcm.r2
      enforced = true
    }
    plan {
      method   = method.aes_gcm.r2
      enforced = true
    }
  }

  required_providers {
    cloudflare = {
      source  = "cloudflare/cloudflare"
      version = "~> 5.28"
    }
  }
}
