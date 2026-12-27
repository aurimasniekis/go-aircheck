# AirCheck as code: providers, channels, watchlists and settings.
#
#   export TF_VAR_aircheck_token=...   # Settings, API tokens
#   terraform init && terraform plan

terraform {
  required_providers {
    tl = {
      source = "aurimasniekis/terralink"
    }
  }
}

variable "aircheck_url" {
  type    = string
  default = "http://127.0.0.1:8090"
}

variable "aircheck_token" {
  type      = string
  sensitive = true
}

variable "tv24_key" {
  type        = string
  sensitive   = true
  default     = null
  description = "Without one, only today's schedule is available."
}

variable "tmdb_key" {
  type      = string
  sensitive = true
}

provider "tl" {
  endpoint = var.aircheck_url
  headers = {
    Authorization = "Bearer ${var.aircheck_token}"
  }
}

# ---- Where broadcasts come from ----

resource "tl_aircheck_provider" "power_hit_radio" {
  type = "power_hit_radio"
}

resource "tl_aircheck_provider" "tv24" {
  type    = "tv24"
  regions = ["LT", "LV", "EE"]
  secret  = var.tv24_key
}

# ---- Who knows films, series and music ----

resource "tl_aircheck_provider" "tmdb" {
  type   = "tmdb"
  secret = var.tmdb_key
}

resource "tl_aircheck_provider" "musicbrainz" {
  type = "musicbrainz"
}

resource "tl_aircheck_provider" "covers" {
  type = "cover_art_archive"
}

resource "tl_aircheck_settings" "metadata" {
  section = "metadata"
  values = jsonencode({
    movies    = ["tmdb"]
    series    = ["tmdb"]
    languages = ["lt-LT", "en-US"]
  })
}

# ---- What is collected ----

resource "tl_aircheck_channel" "power_hit_radio" {
  provider_ref = tl_aircheck_provider.power_hit_radio.slug
  external_id  = "power-hit-radio"
  favorite     = true
}

# The external_id of a television channel is in Settings, Channels, or in
# GET /api/v1/channels.
variable "tv_channels" {
  type        = map(string)
  default     = {}
  description = "Short names of channels with their external IDs."
}

resource "tl_aircheck_channel" "tv" {
  for_each     = var.tv_channels
  provider_ref = tl_aircheck_provider.tv24.slug
  external_id  = each.value
  slug         = each.key
  tags         = ["television"]
}

# ---- What not to miss ----

resource "tl_aircheck_watchlist" "good_films" {
  name   = "Good films tonight"
  target = "television"
  conditions = [
    { field = "category", values = ["movie"] },
    { field = "rating", op = "at_least", values = ["7.5"] },
    { field = "time", values = ["19:00-23:30"] },
  ]
  lead_minutes = [30]
}
