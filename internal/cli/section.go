package cli

import (
	"context"
	"fmt"
	"io"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/risubrevis/docs-library-mcp/internal/config"
	"github.com/risubrevis/docs-library-mcp/internal/core"
)

// sectionJSON is the machine-readable shape of one section for CLI output;
// breadcrumb and heading level already reflect the stored hierarchy.
type sectionJSON struct {
	ID           int64  `json:"id"`
	LibraryID    string `json:"library_id"`
	ParentID     *int64 `json:"parent_id"`
	Title        string `json:"title"`
	Breadcrumb   string `json:"breadcrumb"`
	HeadingLevel int    `json:"heading_level"`
	SortOrder    int    `json:"sort_order"`
	Active       bool   `json:"active"`
}

// sectionNodeJSON nests one section with its children for tree output.
type sectionNodeJSON struct {
	Section  sectionJSON       `json:"section"`
	Children []sectionNodeJSON `json:"children"`
}

func newSectionJSON(section core.Section) sectionJSON {
	return sectionJSON{
		ID:           section.ID,
		LibraryID:    section.LibraryID,
		ParentID:     section.ParentID,
		Title:        section.Title,
		Breadcrumb:   section.Breadcrumb,
		HeadingLevel: section.HeadingLevel,
		SortOrder:    section.SortOrder,
		Active:       section.IsActive,
	}
}

func newSectionListJSON(sections []core.Section) []sectionJSON {
	sectionsJSON := make([]sectionJSON, len(sections))
	for i, section := range sections {
		sectionsJSON[i] = newSectionJSON(section)
	}
	return sectionsJSON
}

func sectionNodesJSON(nodes []*core.SectionNode) []sectionNodeJSON {
	nodesJSON := make([]sectionNodeJSON, len(nodes))
	for i, node := range nodes {
		nodesJSON[i] = sectionNodeJSON{
			Section:  newSectionJSON(*node.Section),
			Children: sectionNodesJSON(node.Children),
		}
	}
	return nodesJSON
}

func newSectionCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "section",
		Short: "Inspect and manage a library's stored sections",
		Long: `Lists a library's sections and toggles, moves, or deletes individual sections by id.

Section ids appear in lib show --tree and section list. Moves reposition a section among its siblings (--up, --down) or change its parent (--parent <section-id>, rebuilding the breadcrumbs of the whole subtree). Deleting cascades to child sections and asks for confirmation unless --force is passed.`,
		Example: `docs-library-mcp section list vue
  docs-library-mcp section move 42 --up`,
		Args: noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(
		newSectionListCmd(),
		newSectionEnableCmd(),
		newSectionDisableCmd(),
		newSectionMoveCmd(),
		newSectionDeleteCmd(),
	)
	return cmd
}

type sectionListOptions struct {
	dbPath string
	json   bool
}

func newSectionListCmd() *cobra.Command {
	opts := sectionListOptions{}
	cmd := &cobra.Command{
		Use:   "list <library-id>",
		Short: "List a library's sections in display order",
		Long: `Prints every section of the library with its id, heading level, state, and breadcrumb, ordered by display position. The breadcrumb shows where each section sits in the hierarchy.

Active and inactive sections both appear; the state column tells them apart. --json emits the same data as a JSON array.`,
		Example: `docs-library-mcp section list vue
  docs-library-mcp section list vue --json`,
		Args: exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSectionList(cmd, args[0], opts)
		},
	}
	cmd.Flags().BoolVar(&opts.json, "json", false, "emit the listing as machine-readable JSON")
	cmd.Flags().StringVar(&opts.dbPath, "db", config.Default().DBPath, "SQLite database file")
	return cmd
}

func runSectionList(cmd *cobra.Command, libraryID string, opts sectionListOptions) error {
	dbPath, err := resolveDatabasePath(cmd, opts.dbPath)
	if err != nil {
		return err
	}
	db, err := openDatabase(dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	sections, err := lookupSections(cmd.Context(), core.NewSectionService(db), libraryID)
	if err != nil {
		return err
	}

	if opts.json {
		return writeJSON(cmd, newSectionListJSON(sections))
	}
	printSections(cmd.OutOrStdout(), libraryID, sections)
	return nil
}

// lookupSections fails with an error naming the missing library id, since that
// is the identifier section list callers actually control.
func lookupSections(ctx context.Context, service *core.SectionService, libraryID string) ([]core.Section, error) {
	sections, err := service.List(ctx, libraryID)
	if err != nil {
		if core.IsNotFound(err) {
			return nil, fmt.Errorf("library %q not found; see lib list --all", libraryID)
		}
		return nil, fmt.Errorf("load sections of library %q: %w", libraryID, err)
	}
	return sections, nil
}

func printSections(out io.Writer, libraryID string, sections []core.Section) {
	if len(sections) == 0 {
		fmt.Fprintf(out, "no sections in library %q\n", libraryID)
		return
	}
	idWidth := 0
	for _, section := range sections {
		if width := len(strconv.FormatInt(section.ID, 10)); width > idWidth {
			idWidth = width
		}
	}
	fmt.Fprintf(out, "%d sections in library %q:\n", len(sections), libraryID)
	for _, section := range sections {
		fmt.Fprintf(out, "  #%-*d  h%d  %-8s  %s\n",
			idWidth, section.ID, section.HeadingLevel, activeStateLabel(section.IsActive), section.Breadcrumb)
	}
}

func parseSectionID(rawID string) (int64, error) {
	id, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil {
		return 0, usageErrorf("invalid section id %q: must be an integer", rawID)
	}
	return id, nil
}

// lookupSection fails before any write with an error naming the missing id.
func lookupSection(ctx context.Context, service *core.SectionService, id int64) (*core.Section, error) {
	section, err := service.Get(ctx, id)
	if err != nil {
		if core.IsNotFound(err) {
			return nil, fmt.Errorf("section %d not found; see section list <library-id>", id)
		}
		return nil, fmt.Errorf("load section %d: %w", id, err)
	}
	return section, nil
}

type sectionStateOptions struct {
	dbPath string
	json   bool
}

func newSectionEnableCmd() *cobra.Command {
	opts := sectionStateOptions{}
	cmd := &cobra.Command{
		Use:   "enable <section-id>",
		Short: "Mark a section as active so search resumes returning it",
		Long: `Sets the section's active flag to true. Parent and child sections are unaffected.

The change persists and is visible through section list and search.`,
		Example: `docs-library-mcp section enable 42
  docs-library-mcp section enable 42 --json`,
		Args: exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSectionSetState(cmd, args[0], opts, true)
		},
	}
	cmd.Flags().BoolVar(&opts.json, "json", false, "emit the section as machine-readable JSON")
	cmd.Flags().StringVar(&opts.dbPath, "db", config.Default().DBPath, "SQLite database file")
	return cmd
}

func newSectionDisableCmd() *cobra.Command {
	opts := sectionStateOptions{}
	cmd := &cobra.Command{
		Use:   "disable <section-id>",
		Short: "Mark a section as inactive so search skips it",
		Long: `Sets the section's active flag to false. Parent and child sections are unaffected.

The change persists and is visible through section list, where the section shows as inactive.`,
		Example: `docs-library-mcp section disable 42
  docs-library-mcp section disable 42 --json`,
		Args: exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSectionSetState(cmd, args[0], opts, false)
		},
	}
	cmd.Flags().BoolVar(&opts.json, "json", false, "emit the section as machine-readable JSON")
	cmd.Flags().StringVar(&opts.dbPath, "db", config.Default().DBPath, "SQLite database file")
	return cmd
}

func runSectionSetState(cmd *cobra.Command, rawID string, opts sectionStateOptions, active bool) error {
	id, err := parseSectionID(rawID)
	if err != nil {
		return err
	}

	dbPath, err := resolveDatabasePath(cmd, opts.dbPath)
	if err != nil {
		return err
	}
	db, err := openDatabase(dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	service := core.NewSectionService(db)
	if _, err := lookupSection(cmd.Context(), service, id); err != nil {
		return err
	}

	var section *core.Section
	if active {
		section, err = service.Enable(cmd.Context(), id)
	} else {
		section, err = service.Disable(cmd.Context(), id)
	}
	if err != nil {
		return fmt.Errorf("set section %d state: %w", id, err)
	}

	if opts.json {
		return writeJSON(cmd, newSectionJSON(*section))
	}
	fmt.Fprintf(cmd.OutOrStdout(), "section %d (%s) is now %s\n", id, section.Title, activeStateLabel(section.IsActive))
	return nil
}

type sectionMoveOptions struct {
	dbPath string
	json   bool
	up     bool
	down   bool
	parent string
}

func newSectionMoveCmd() *cobra.Command {
	opts := sectionMoveOptions{}
	cmd := &cobra.Command{
		Use:   "move <section-id>",
		Short: "Reposition a section among its siblings or under a new parent",
		Long: `Moves a section in one of three ways; pass exactly one action:

  --up            swap the section one slot earlier among its siblings
  --down          swap the section one slot later among its siblings
  --parent <sid>  make the section a child of the given section, appended after that parent's existing children

Reparenting rebuilds the breadcrumbs of the section and its whole subtree. A section cannot be moved under itself or one of its own descendants.`,
		Example: `docs-library-mcp section move 42 --down
  docs-library-mcp section move 42 --parent 7 --json`,
		Args: exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSectionMove(cmd, args[0], opts)
		},
	}
	cmd.Flags().BoolVar(&opts.up, "up", false, "swap the section one slot earlier among its siblings")
	cmd.Flags().BoolVar(&opts.down, "down", false, "swap the section one slot later among its siblings")
	cmd.Flags().StringVar(&opts.parent, "parent", "", "make the section a child of this section id")
	cmd.Flags().BoolVar(&opts.json, "json", false, "emit the moved section as machine-readable JSON")
	cmd.Flags().StringVar(&opts.dbPath, "db", config.Default().DBPath, "SQLite database file")
	return cmd
}

func runSectionMove(cmd *cobra.Command, rawID string, opts sectionMoveOptions) error {
	id, err := parseSectionID(rawID)
	if err != nil {
		return err
	}

	dbPath, err := resolveDatabasePath(cmd, opts.dbPath)
	if err != nil {
		return err
	}
	db, err := openDatabase(dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	service := core.NewSectionService(db)
	if _, err := lookupSection(cmd.Context(), service, id); err != nil {
		return err
	}

	section, err := moveSection(cmd.Context(), service, id, opts)
	if err != nil {
		return fmt.Errorf("move section %d: %w", id, err)
	}

	if opts.json {
		return writeJSON(cmd, newSectionJSON(*section))
	}
	fmt.Fprintf(cmd.OutOrStdout(), "moved section %d (%s)\n", id, section.Title)
	return nil
}

// moveSection dispatches the single requested action; exactly-one validation
// happens before any database work so bad invocations never open the file.
func moveSection(ctx context.Context, service *core.SectionService, id int64, opts sectionMoveOptions) (*core.Section, error) {
	if err := exactlyOneMoveAction(opts); err != nil {
		return nil, err
	}
	switch {
	case opts.up:
		return service.MoveUp(ctx, id)
	case opts.down:
		return service.MoveDown(ctx, id)
	default:
		parentID, err := parseSectionID(opts.parent)
		if err != nil {
			return nil, fmt.Errorf("invalid --parent %q: %w", opts.parent, err)
		}
		return service.Reparent(ctx, id, &parentID)
	}
}

// exactlyOneMoveAction keeps the three move flags single-choice so a stray
// flag can never double-apply a move.
func exactlyOneMoveAction(opts sectionMoveOptions) error {
	requested := []bool{opts.up, opts.down, opts.parent != ""}
	count := 0
	for _, flag := range requested {
		if flag {
			count++
		}
	}
	switch {
	case count == 0:
		return usageErrorf("no move requested: pass --up, --down, or --parent <section-id>")
	case count > 1:
		return usageErrorf("only one move action allowed: pass a single --up, --down, or --parent <section-id>")
	}
	return nil
}

type sectionDeleteOptions struct {
	dbPath string
	force  bool
}

func newSectionDeleteCmd() *cobra.Command {
	opts := sectionDeleteOptions{}
	cmd := &cobra.Command{
		Use:   "delete <section-id>",
		Short: "Delete a section together with its child sections",
		Long: `Removes the section and cascades the deletion to every child under it. This cannot be undone.

		Without --force the command asks for confirmation on an interactive terminal. In a non-interactive context — pipes, scripts, agents — it refuses to run and leaves the section untouched; pass --force to approve the deletion from automation.`,
		Example: `docs-library-mcp section delete 42 --force`,
		Args:    exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSectionDelete(cmd, args[0], opts)
		},
	}
	cmd.Flags().BoolVar(&opts.force, "force", false, "delete immediately without a confirmation prompt")
	cmd.Flags().StringVar(&opts.dbPath, "db", config.Default().DBPath, "SQLite database file")
	return cmd
}

func runSectionDelete(cmd *cobra.Command, rawID string, opts sectionDeleteOptions) error {
	id, err := parseSectionID(rawID)
	if err != nil {
		return err
	}

	dbPath, err := resolveDatabasePath(cmd, opts.dbPath)
	if err != nil {
		return err
	}
	db, err := openDatabase(dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	service := core.NewSectionService(db)
	section, err := lookupSection(cmd.Context(), service, id)
	if err != nil {
		return err
	}

	action := fmt.Sprintf("delete section %d (%s) and its child sections?", section.ID, section.Title)
	if err := confirmDeletion(cmd, opts.force, action); err != nil {
		return err
	}
	if err := service.Delete(cmd.Context(), id); err != nil {
		return fmt.Errorf("delete section %d: %w", id, err)
	}
	fmt.Fprintf(cmd.OutOrStdout(), "deleted section %d (%s)\n", id, section.Title)
	return nil
}
