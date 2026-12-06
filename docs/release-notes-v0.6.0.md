## Changes

- New `elg auth login|status|logout`: store the API key in the OS credential
  store (macOS Keychain, Windows Credential Manager, Linux Secret Service).
  `elg auth login` asks for the project and the key (hidden input), or reads the
  key from standard input, and saves a default profile, so no environment
  variables are needed afterwards.
- Key lookup: the profile's `--api-key-env` variable, then `ELG_API_KEY`, then
  the keychain. Environment variables still win, so CI and existing setups are
  unchanged.
- `elg config profile set` no longer requires `--api-key-env`.
