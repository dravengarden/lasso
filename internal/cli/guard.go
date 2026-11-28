package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/spf13/cobra"

	"github.com/dravengarden/lasso/internal/config"
	"github.com/dravengarden/lasso/internal/gitguard"
	"github.com/dravengarden/lasso/internal/ui"
)

type guardTarget struct {
	Name          string
	Repo          string
	DefaultBranch string
}

type guardRow struct {
	Name          string            `json:"name"`
	Repo          string            `json:"repo"`
	DefaultBranch string            `json:"default_branch"`
	State         string            `json:"state"`
	Detail        string            `json:"detail,omitempty"`
	Hooks         map[string]string `json:"hooks,omitempty"`
}

func newGuardCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "guard",
		Short: "Install, inspect, or remove runtime-agnostic Git safety guards",
		Long: `guard manages deterministic Git hooks (pre-commit, reference-transaction, pre-push)
in the common Git directory of the workspace root and registered external checkouts.

These guards run inside Git itself across every agent runtime and shell:
  - refuse direct commits in the stable main worktree (LASSO_ALLOW_STABLE_COMMIT=1)
  - refuse git stash writes to shared refs/stash (LASSO_ALLOW_STASH=1)
  - refuse deleting or non-fast-forward updating/pushing the default branch
    (LASSO_ALLOW_NON_FF=1 / LASSO_ALLOW_FORCE_PUSH=1)`,
	}
	cmd.AddCommand(newGuardInstallCmd(), newGuardStatusCmd(), newGuardRemoveCmd())
	return cmd
}

func newGuardInstallCmd() *cobra.Command {
	var (
		only             []string
		includeWorkspace bool
		format           string
	)
	cmd := &cobra.Command{
		Use:   "install",
		Short: "Install or update Lasso Git guards in stable checkouts",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runGuardAction(cmd.Context(), "install", only, includeWorkspace, format)
		},
	}
	cmd.Flags().StringSliceVar(&only, "only", nil, "comma-separated subset of projects")
	cmd.Flags().BoolVar(&includeWorkspace, "include-workspace", true, "also manage guards on the workspace root repository")
	cmd.Flags().StringVar(&format, "format", "table", "table|json")
	return cmd
}

func newGuardStatusCmd() *cobra.Command {
	var (
		only             []string
		includeWorkspace bool
		format           string
	)
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Inspect Lasso Git guard status across stable checkouts",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runGuardAction(cmd.Context(), "status", only, includeWorkspace, format)
		},
	}
	cmd.Flags().StringSliceVar(&only, "only", nil, "comma-separated subset of projects")
	cmd.Flags().BoolVar(&includeWorkspace, "include-workspace", true, "also inspect guards on the workspace root repository")
	cmd.Flags().StringVar(&format, "format", "table", "table|json")
	return cmd
}

func newGuardRemoveCmd() *cobra.Command {
	var (
		only             []string
		includeWorkspace bool
		format           string
		yes              bool
	)
	cmd := &cobra.Command{
		Use:   "remove",
		Short: "Remove only Lasso-managed Git guards from stable checkouts",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !yes {
				return fmt.Errorf("refusing to remove Git guards without --yes")
			}
			return runGuardAction(cmd.Context(), "remove", only, includeWorkspace, format)
		},
	}
	cmd.Flags().StringSliceVar(&only, "only", nil, "comma-separated subset of projects")
	cmd.Flags().BoolVar(&includeWorkspace, "include-workspace", true, "also remove guards from the workspace root repository")
	cmd.Flags().StringVar(&format, "format", "table", "table|json")
	cmd.Flags().BoolVar(&yes, "yes", false, "confirm removal")
	return cmd
}

func runGuardAction(ctx context.Context, action string, only []string, includeWorkspace bool, format string) error {
	r, root, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	targets, err := resolveGuardTargets(ctx, r, root, only, includeWorkspace)
	if err != nil {
		return err
	}

	rows := make([]guardRow, 0, len(targets))
	failures := 0
	for _, tgt := range targets {
		var (
			st  gitguard.Status
			err error
		)
		switch action {
		case "install":
			st, err = gitguard.Install(ctx, tgt.Repo, tgt.DefaultBranch)
		case "status":
			st, err = gitguard.Inspect(ctx, tgt.Repo, tgt.DefaultBranch)
		case "remove":
			st, err = gitguard.Remove(ctx, tgt.Repo)
		default:
			return fmt.Errorf("unknown guard action %q", action)
		}
		row := guardRow{
			Name:          tgt.Name,
			Repo:          tgt.Repo,
			DefaultBranch: st.DefaultBranch,
			State:         st.State,
			Detail:        st.Detail,
			Hooks:         st.Hooks,
		}
		if err != nil {
			row.State = "error"
			row.Detail = err.Error()
			failures++
		}
		rows = append(rows, row)
	}

	if format == "json" {
		if err := json.NewEncoder(os.Stdout).Encode(rows); err != nil {
			return err
		}
	} else {
		t := ui.Table("Git guards (" + action + ")")
		t.AppendHeader(rowOf("project", "branch", "state", "detail"))
		for _, row := range rows {
			t.AppendRow(rowOf(row.Name, row.DefaultBranch, row.State, row.Detail))
		}
		t.Render()
	}

	if failures > 0 {
		return fmt.Errorf("%d repository guard operation(s) failed", failures)
	}
	return nil
}

func resolveGuardTargets(ctx context.Context, r *config.Root, root string, only []string, includeWorkspace bool) ([]guardTarget, error) {
	names := r.Names()
	slices.Sort(names)
	names, err := filterSetupNames(names, only)
	if err != nil {
		return nil, err
	}

	mainRoot := workspaceMainRoot(ctx, root)
	var targets []guardTarget
	if includeWorkspace && len(only) == 0 {
		wsName, err := workspaceProjectName(r, root, mainRoot)
		if err != nil {
			return nil, err
		}
		if _, err := os.Stat(filepath.Join(mainRoot, ".git")); err == nil {
			targets = append(targets, guardTarget{
				Name:          wsName,
				Repo:          mainRoot,
				DefaultBranch: "",
			})
		}
	}

	for _, name := range names {
		p, err := r.MustGet(name)
		if err != nil || !p.IsExternal() {
			continue
		}
		dir := stableCheckoutDir(r, root, mainRoot, name)
		if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
			continue
		}
		targets = append(targets, guardTarget{
			Name:          name,
			Repo:          dir,
			DefaultBranch: p.DefaultBranch,
		})
	}
	return targets, nil
}
