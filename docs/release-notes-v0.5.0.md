## Changes

- New `elg database` commands (alias `elg dbaas`) for GleSYS managed databases:
  `list`, `get`, `plans`, `engines`, `cost`, `create`, `connection`, `allowlist`
  and `delete`; `db create|delete` for databases inside an instance; and
  `user create|permissions|reset-password|delete`.
  Deletes and password resets require confirmation; every mutation supports `--dry-run`.
- Passwords and connection strings are never printed by default: use
  `--secret-output-file` or a deliberate `--show-secrets`. `connectionstring`
  fields are now redacted like other secrets.
- Output no longer redacts fields named exactly `key`; no API secret uses that
  name, and it hid database plan keys.
