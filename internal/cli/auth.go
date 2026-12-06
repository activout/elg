package cli

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/activout/elg/internal/config"
	"github.com/spf13/cobra"
	"github.com/zalando/go-keyring"
	"golang.org/x/term"
)

const keyringService = "elg"

// keychainAccount names a profile's keychain entry; no profile means "default".
func keychainAccount(profile string) string {
	if profile == "" {
		return "default"
	}
	return profile
}

// resolveKey: the profile's named variable (strict), then ELG_API_KEY, then the OS keychain.
func (a *app) resolveKey(p config.Profile) (key, source string, err error) {
	if p.APIKeyEnv != "" {
		if key = a.getenv(p.APIKeyEnv); key == "" {
			return "", "", invalid("credential environment variable " + p.APIKeyEnv + " is missing; no fallback key was used")
		}
		return key, "environment " + p.APIKeyEnv, nil
	}
	if key = a.getenv("ELG_API_KEY"); key != "" {
		return key, "environment ELG_API_KEY", nil
	}
	key, err = keyring.Get(keyringService, keychainAccount(a.profile))
	if errors.Is(err, keyring.ErrNotFound) {
		return "", "", invalid("no API key: run `elg auth login` or set ELG_API_KEY")
	}
	if err != nil {
		return "", "", invalid("OS keychain unavailable (" + err.Error() + "); set ELG_API_KEY instead")
	}
	return key, "os keychain", nil
}

// selectProfile applies --profile, ELG_PROFILE and the saved default.
func (a *app) selectProfile(cfg config.Config) {
	if !a.root.PersistentFlags().Changed("profile") {
		a.profile = a.getenv("ELG_PROFILE")
	}
	if a.profile == "" {
		a.profile = cfg.DefaultProfile
	}
}

func (a *app) authCommands() *cobra.Command {
	root := &cobra.Command{Use: "auth", Short: "Store the API key in the OS keychain"}
	root.AddCommand(command("login", "Store a profile's API key in the OS keychain", cobra.NoArgs, func(c *cobra.Command, args []string) error {
		if err := a.settings(); err != nil {
			return err
		}
		cfg, err := config.Load(a.configPath)
		if err != nil {
			return invalid(err.Error())
		}
		a.selectProfile(cfg)
		if a.profile == "" {
			a.profile = "default"
		}
		p := cfg.Profiles[a.profile]
		if a.root.PersistentFlags().Changed("project") {
			p.Project = a.project
		}
		interactive := a.inputTTY && !a.nonInteractive
		if p.Project == "" {
			if !interactive {
				return invalid("project is required: use --project")
			}
			fmt.Fprint(a.err, "GleSYS project (for example CL12345): ")
			line, err := a.readLine(c.Context())
			if err != nil {
				return err
			}
			p.Project = strings.TrimSpace(line)
		}
		if err := config.Validate(p); err != nil {
			return invalid(err.Error())
		}
		var key string
		if interactive {
			fmt.Fprintf(a.err, "API key for %s (input hidden): ", p.Project)
			b, err := term.ReadPassword(int(a.in.(*os.File).Fd()))
			fmt.Fprintln(a.err)
			if err != nil {
				return err
			}
			key = string(b)
		} else {
			key, err = a.readLine(c.Context()) // piped: printf %s "$KEY" | elg auth login
			if err != nil && key == "" {
				return invalid("no API key on standard input")
			}
		}
		if key = strings.TrimSpace(key); key == "" {
			return invalid("no API key given")
		}
		a.key = key // redacts it from any error message
		if err := keyring.Set(keyringService, keychainAccount(a.profile), key); err != nil {
			return invalid("cannot write to the OS keychain (" + err.Error() + "); set ELG_API_KEY instead")
		}
		p.APIKeyEnv = "" // the keychain now holds this profile's key
		return a.changeConfig(c, a.profile, p, func(cfg *config.Config) error {
			cfg.Profiles[a.profile] = p
			if cfg.DefaultProfile == "" {
				cfg.DefaultProfile = a.profile
			}
			return nil
		})
	}))
	root.AddCommand(command("logout", "Remove a profile's API key from the OS keychain", cobra.NoArgs, func(c *cobra.Command, args []string) error {
		if err := a.settings(); err != nil {
			return err
		}
		cfg, err := config.Load(a.configPath)
		if err != nil {
			return invalid(err.Error())
		}
		a.selectProfile(cfg)
		a.meta = map[string]any{"command": "auth logout"}
		if err := keyring.Delete(keyringService, keychainAccount(a.profile)); err != nil && !errors.Is(err, keyring.ErrNotFound) {
			return invalid("cannot remove the key from the OS keychain (" + err.Error() + ")")
		}
		return a.operation("logout", keychainAccount(a.profile))
	}))
	root.AddCommand(command("status", "Show where the API key comes from, without its value", cobra.NoArgs, func(c *cobra.Command, args []string) error {
		if err := a.settings(); err != nil {
			return err
		}
		cfg, err := config.Load(a.configPath)
		if err != nil {
			return invalid(err.Error())
		}
		a.selectProfile(cfg)
		source := "none"
		_, s, err := a.resolveKey(cfg.Profiles[a.profile])
		if err == nil {
			source = s
		}
		return a.write(map[string]any{"profile": keychainAccount(a.profile), "key_source": source}, map[string]any{"command": "auth status"})
	}))
	return root
}
