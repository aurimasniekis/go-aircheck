# Security policy

## Reporting a vulnerability

Please do not open a public issue for security problems.

Report vulnerabilities privately through GitHub: on the repository page open
**Security → Advisories → Report a vulnerability**. Include the affected
version or commit, the problem and its impact, and steps to reproduce it.

You will get an acknowledgement, and the advisory is used to agree on a fix
and a disclosure date. Please give a reasonable time to release a fix before
disclosing publicly.

## Supported versions

Security fixes are made on the `main` branch and, once there are releases, in
the latest one.

## Scope

Of particular interest:

- authentication, session, CSRF or setup-token weaknesses,
- an account, API token, MCP client or Terraform run doing more than its
  permissions allow,
- operations of a disabled module that still answer,
- exposure of stored secrets, tokens or webhook signing secrets,
- server-side request forgery through webhook, provider, artwork or identity
  provider URLs,
- text of broadcasters or metadata services that is run as code in the interface
  or an export,
- a limited token reading other channels or older history,
- tampering with the audit log going undetected.
