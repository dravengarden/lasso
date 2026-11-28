// Package cli wires together the cobra command tree for `lasso`.
package cli

import (
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/dravengarden/lasso/internal/config"
)

const APIVersion = 2

// Version and BuildRevision are set via -ldflags. Defaults identify a local
// development build without pretending it matches a deployed closure.
var (
	Version       = "dev"
	BuildRevision = "unknown"
)

// NewRoot builds and returns the root command. Each subcommand lives in
// its own file. Native agent runtimes and hosted control planes own live
// sessions; Lasso owns multi-repo project identity, stable checkout bootstrap,
// Git-layer safety guards, state-free worktree hygiene, and minimal work items.
func NewRoot() *cobra.Command {
	var workspaceRoot string
	root := &cobra.Command{
		Use:   "lasso",
		Short: "Multi-repo Git workspace & worktree hygiene CLI",
		Long: `lasso — multi-repo Git workspace & worktree hygiene CLI for agent hosts.

Manage project identity, stable checkouts, runtime-agnostic Git guards,
state-free worktree placement/GC, and minimal durable work items. The workspace
root is identified by project-defs/registry.toml. Resolution uses --root, then
LASSO_ROOT (COLUMBUS_ROOT accepted during migration), then walks up from cwd.`,
		Version:           Version,
		SilenceUsage:      true,
		SilenceErrors:     false,
		DisableAutoGenTag: true,
		PersistentPreRunE: func(_ *cobra.Command, _ []string) error {
			if strings.TrimSpace(workspaceRoot) == "" {
				return nil
			}
			return os.Setenv(config.RootEnv, workspaceRoot)
		},
	}
	root.PersistentFlags().StringVar(&workspaceRoot, "root", "", "workspace root (overrides LASSO_ROOT and cwd discovery)")
	root.AddCommand(
		newVersionCmd(),
		newSetupCmd(),
		newGuardCmd(),
		newProjectCmd(),
		newWorkItemCmd(),
		newWorktreeCmd(),
	)

	return root
}
