# Terraform

Aircheck can be configured with Terraform through
[TerraLink](https://github.com/aurimasniekis/terraform-provider-terralink). There
is no provider of its own to install.

| Resource | For | Import by |
| -------- | --- | --------- |
| `tl_aircheck_provider` | A broadcast or metadata provider | ID or short name |
| `tl_aircheck_channel` | A channel that is collected | ID or short name |
| `tl_aircheck_watchlist` | A watchlist | ID or short name |
| `tl_aircheck_token_limit` | Channels and history a token, and so an MCP client, may read | the token's ID |
| `tl_aircheck_webhook` | A webhook and its events | ID |
| `tl_aircheck_settings` | One section: `general`, `retention`, `collection`, `metadata`, `mcp`, `pulse`, `webhooks` | the section's name |

**Settings → Terraform** lists every attribute. API tokens themselves are made in
the interface: Terraform would keep them in its state.

## Set it up

Make a token with `terralink:manage` and the permissions for what you configure,
such as `providers:manage` and `channels:manage`. Then tell TerraLink where
the definitions are, in `terralink.hcl`:

```hcl
link "aircheck" {
  source = "https://aircheck.example.com/terralink/v1/links/aircheck/schema"
}
```

A whole example is in
[`examples/terraform`](https://github.com/aurimasniekis/go-aircheck/tree/main/examples/terraform).

## How it behaves

- **Drift.** A change in the interface appears in the next plan. `apply` puts the
  configuration back.
- **History is safe.** Destroying a channel stops collecting it and keeps what it
  has. A provider that still has channels with history is not deleted. Corrections
  of matches are not touched by Terraform.
- **Secrets.** A provider's `secret` is sensitive and is in Terraform's state.
  After an import it is empty and the stored one stays. The secrets of settings
  are write-only.
- **Settings** always exist. Destroying a section's resource puts the defaults
  back.
