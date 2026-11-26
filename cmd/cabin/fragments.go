package main

import (
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/JulienVdG/AI-Cabin/internal/cabin"
	"github.com/JulienVdG/AI-Cabin/internal/embedded"
	"github.com/JulienVdG/AI-Cabin/internal/fragments"
	"github.com/JulienVdG/AI-Cabin/internal/writestrategy"

	"github.com/spf13/cobra"
)

var (
	fragmentsForce   bool // fragmentsForce is the --force flag for materialize.
	fragmentsShowAll bool // fragmentsShowAll is the --all flag for diff.
	fragmentsDryRun  bool // fragmentsDryRun is the --dry-run flag for prune.
)

// fragmentsCmd manages the cabin's local fragment override layer (<cabin>/fragments/).
var fragmentsCmd = &cobra.Command{
	Use:   "fragments",
	Short: "Manage the local fragment override layer (<cabin>/fragments/)",
	Long: `Manage the local fragment override layer of a cabin (<cabin>/fragments/).

The override layer shadows the embedded fragments file-by-file (first-wins,
like $PATH): a file present in <cabin>/fragments/ replaces the embedded one
with the same relative path, for the active bundles (header agents:/features:,
agents: [pi] activating base and agent-pi).

materialize copies every fragment of the active bundles from the embedded layer
into <cabin>/fragments/ so they can be edited in place. Existing files are
skipped; --force overwrites them.

diff shows what the override layer differs from the embedded layer: a unified
diff of each differing file, plus the local-only files (prune keeps them) and
the embedded files in effect. Exit 0 when the layers are in sync, 1
otherwise (git-style). --all also lists the byte-identical files.

prune removes every file that has become byte-identical to the embedded layer
(and the dirs that become empty, down to <cabin>/fragments/ itself when it is
the last thing left). Only the genuine overrides survive. --dry-run lists what
would be removed.

list lists every bundle of the fragment fallback chain (layers and embedded)
with its blueprint help and its enabled state for the cabin (header
agents:/features:).
`,
}

var fragmentsMaterializeCmd = &cobra.Command{
	Use:   "materialize",
	Short: "Copy the active bundles' embedded fragments into <cabin>/fragments/",
	Long: `Copy every fragment of the active bundles (header agents:/features:)
from the embedded layer into <cabin>/fragments/ so they can be edited in
place. Existing files are skipped; --force overwrites them.`,
	Args: cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		bundles, targetDir, ref, err := resolveFragments(args[0])
		if err != nil {
			printValidateError(os.Stderr, err, args[0])
			os.Exit(1)
		}
		var creator writestrategy.FileCreator = writestrategy.SkipCreator{}
		if fragmentsForce {
			creator = writestrategy.TruncateCreator{}
		}
		written, skipped, err := fragments.MaterializeOverride(ref, bundles, targetDir, creator)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		if len(written) > 0 {
			fmt.Printf("Materialized %d fragment(s) into %s:\n", len(written), targetDir)
			for _, p := range written {
				fmt.Printf("  %s\n", p)
			}
		}
		if skipped > 0 {
			if len(written) > 0 {
				fmt.Printf("Skipped %d existing file(s) (pass --force to overwrite)\n", skipped)
			} else {
				fmt.Printf("Nothing to materialize (%d file(s) already present; pass --force to overwrite)\n", skipped)
			}
		}
	},
}

var fragmentsDiffCmd = &cobra.Command{
	Use:   "diff",
	Short: "Show what the override layer differs from the embedded layer",
	Long: `Show the difference between <cabin>/fragments/ and the embedded layer:
a unified diff of each differing file, the local-only files (prune keeps
them) and the embedded files in effect. Exit 0 when the layers are in sync
(git-style). --all also lists the byte-identical files.`,
	Args: cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		bundles, targetDir, ref, err := resolveFragments(args[0])
		if err != nil {
			printValidateError(os.Stderr, err, args[0])
			os.Exit(1)
		}
		report, err := fragments.Diff(ref, bundles, targetDir, true)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		if report.HasDiffs() {
			fmt.Printf("%d file(s) differ from the embedded layer:\n\n", len(report.Differs))
			for _, d := range report.Differs {
				fmt.Printf("=== %s ===\n%s", d.Rel, d.Diff)
			}
			if len(report.OverrideOnly) > 0 {
				fmt.Printf("\n%d local file(s) the embedded layer does not know about:\n", len(report.OverrideOnly))
				for _, p := range report.OverrideOnly {
					fmt.Printf("  %s\n", p)
				}
			}
			if len(report.EmbeddedOnly) > 0 {
				fmt.Printf("\n%d embedded file(s) with no local copy (in effect from the embedded layer):\n", len(report.EmbeddedOnly))
				for _, p := range report.EmbeddedOnly {
					fmt.Printf("  %s\n", p)
				}
			}
			if fragmentsShowAll && len(report.Identical) > 0 {
				fmt.Printf("\n%d identical to the embedded layer:\n", len(report.Identical))
				for _, p := range report.Identical {
					fmt.Printf("  %s\n", p)
				}
			}
		} else {
			fmt.Printf("Override layer in sync with the embedded layer (%d file(s) in effect).\n", len(report.EmbeddedOnly))
		}
		fmt.Printf("Summary: %d differ, %d override-only, %d embedded-only, %d identical\n",
			len(report.Differs), len(report.OverrideOnly), len(report.EmbeddedOnly), len(report.Identical))
		if report.HasDiffs() {
			os.Exit(1)
		}
	},
}

var fragmentsPruneCmd = &cobra.Command{
	Use:   "prune",
	Short: "Remove files that are no longer redundant against the embedded layer",
	Long: `Remove every file in the override layer that has become byte-identical
to the embedded layer (and the dirs that become empty, down to
<cabin>/fragments/ itself when it is the last thing left). Only the genuine
overrides survive: the differing files and the local-only files. --dry-run
lists what would be removed.`,
	Args: cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		bundles, targetDir, ref, err := resolveFragments(args[0])
		if err != nil {
			printValidateError(os.Stderr, err, args[0])
			os.Exit(1)
		}
		result, err := fragments.Prune(ref, bundles, targetDir, fragmentsDryRun)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		if len(result.Files) == 0 && len(result.Dirs) == 0 {
			fmt.Println("Nothing to prune.")
			return
		}
		verb := "Would prune"
		dirVerb := "Would remove"
		if !fragmentsDryRun {
			verb = "Pruned"
			dirVerb = "Removed"
		}
		if len(result.Files) > 0 {
			fmt.Printf("%s %d file(s) identical to the embedded layer:\n", verb, len(result.Files))
			for _, p := range result.Files {
				fmt.Printf("  %s\n", p)
			}
		}
		if len(result.Dirs) > 0 {
			fmt.Printf("%s %d empty dir(s):\n", dirVerb, len(result.Dirs))
			for _, d := range result.Dirs {
				fmt.Printf("  %s/\n", filepath.Join(targetDir, d))
			}
		}
		if fragmentsDryRun {
			fmt.Println("Nothing removed (dry run).")
		}
	},
}

// listBundles writes one block per bundle.
//
// Each block has the name line (with the (enabled) marker when the bundle is active).
// The blueprint help is indented by two spaces, or the "(no help available)" marker when the bundle has no help.
// Blocks are separated by blank lines.
func listBundles(w io.Writer, names []string, active map[string]bool, help map[string]string) {
	first := true
	for _, name := range names {
		if !first {
			fmt.Fprintln(w, "")
			first = false
		}
		if active[name] {
			fmt.Fprintf(w, "%s (enabled)\n", name)
		} else {
			fmt.Fprintln(w, name)
		}
		txt := help[name]
		switch {
		case txt != "":
			for _, line := range strings.Split(strings.TrimSuffix(txt, "\n"), "\n") {
				fmt.Fprintf(w, "  %s\n", line)
			}
		default:
			fmt.Fprintln(w, "  (no help available)")
		}
	}
}

// bundleAttrs returns the render attrs for the named bundle.
//
// It merges the cabin's authored_with record with the bundle's header attrs; bundle attrs win.
// An inactive name, or a bundle without attrs, returns the authored_with record alone.
func bundleAttrs(base map[string]any, bundles []cabin.FeatureRef, name string) map[string]any {
	for _, b := range bundles {
		if b.Name == name && len(b.Attrs) > 0 {
			out := make(map[string]any, len(base)+len(b.Attrs))
			maps.Copy(out, base)
			maps.Copy(out, b.Attrs)
			return out
		}
	}
	return base
}

// fragmentsListCmd lists the cabin's active bundles with the help text of their blueprint.yaml.
//
// The path must be a cabin (ai-cabin: header); the active bundles come from its header (agents:/features:).
var fragmentsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all fragment bundles with their help and enabled state",
	Long: `List every bundle of the fragment fallback chain (layers and embedded)
with the help text of its blueprint.yaml and its enabled state for the cabin
at <cabin> (header agents:/features:). Bundles without a help text are listed
with a marker.
`,
	Args: cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		bundles, _, merged, _, err := resolveCabinFragments(args[0])
		if err != nil {
			printValidateError(os.Stderr, err, args[0])
			os.Exit(1)
		}
		h, _, herr := cabin.Header(args[0])
		if herr != nil {
			printValidateError(os.Stderr, herr, args[0])
			os.Exit(1)
		}
		active := make(map[string]bool)
		for _, b := range bundles {
			active[b.Name] = true
		}
		names, cerr := fragments.CatalogNames(merged)
		if cerr != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", cerr)
			os.Exit(1)
		}
		// An active bundle missing from the chain is still listed so the user
		// sees the broken reference instead of a silent gap.
		missing := make(map[string]bool)
		for _, b := range bundles {
			if !slices.Contains(names, b.Name) {
				missing[b.Name] = true
			}
		}
		var extra []string
		for n := range missing {
			extra = append(extra, n)
		}
		sort.Strings(extra)
		all := make([]string, 0, len(names)+len(extra))
		all = append(all, names...)
		all = append(all, extra...)
		help := make(map[string]string)
		var firstErr error
		for _, name := range all {
			txt, herr := fragments.ReadHelp(merged, name, bundleAttrs(h.AuthoredWith.ToMap(), bundles, name))
			if herr != nil {
				if firstErr == nil {
					firstErr = fmt.Errorf("%q: %w", name, herr)
				}
				continue
			}
			help[name] = txt
		}
		listBundles(os.Stdout, all, active, help)
		if firstErr != nil {
			fmt.Fprintf(os.Stderr, "Warning: %v\n", firstErr)
			os.Exit(1)
		}
	},
}

// resolveFragments resolves the cabin at path for the fragment commands.
//
// It returns the active bundles, the override target dir and the embedded reference tree.
func resolveFragments(path string) (bundles []cabin.FeatureRef, targetDir string, ref fs.FS, err error) {
	h, normalizedPath, herr := cabin.Header(path)
	if herr != nil {
		return nil, "", nil, herr
	}
	bundles = cabin.ActiveBundles(h)
	targetDir = filepath.Join(normalizedPath, fragmentsSubdir)
	ref, err = embedded.Fragments()
	return bundles, targetDir, ref, err
}

func init() {
	authoringCmd.AddCommand(fragmentsCmd)
	fragmentsCmd.AddCommand(fragmentsMaterializeCmd)
	fragmentsCmd.AddCommand(fragmentsDiffCmd)
	fragmentsCmd.AddCommand(fragmentsPruneCmd)
	fragmentsCmd.AddCommand(fragmentsListCmd)
	fragmentsMaterializeCmd.Flags().BoolVar(&fragmentsForce, "force", false, "overwrite existing files instead of skipping them")
	fragmentsDiffCmd.Flags().BoolVar(&fragmentsShowAll, "all", false, "also list the files identical to the embedded layer")
	fragmentsPruneCmd.Flags().BoolVar(&fragmentsDryRun, "dry-run", false, "list what would be removed")
}
