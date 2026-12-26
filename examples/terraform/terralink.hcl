# Where the definitions of the resources come from. Pin them with
# digest = "sha256:…" from /.well-known/terralink once it works.
link "aircheck" {
  source = "http://127.0.0.1:8090/terralink/v1/links/aircheck/schema"
}
