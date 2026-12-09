package cli

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/risubrevis/docs-library-mcp/internal/config"
	"github.com/risubrevis/docs-library-mcp/internal/core"
)

// libraryJSON is the machine-readable shape of one library for CLI output.
type libraryJSON struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Version     string   `json:"version"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
	Active      bool     `json:"active"`
	SortOrder   int      `json:"sort_order"`
}

// librarySummaryJSON adds the active-section count that listings carry so a
// single row answers "how much documentation lives here" (design D7).
type librarySummaryJSON struct {
	libraryJSON
	SectionCount int `json:"section_count"`
}

// libraryDetailJSON optionally embeds the section tree for lib show --tree --json.
type libraryDetailJSON struct {
	libraryJSON
	Sections []sectionNodeJSON `json:"sections,omitempty"`
}

func newLibraryJSON(library core.Library) libraryJSON {
	return libraryJSON{
		ID:          library.ID,
		Name:        library.Name,
		Version:     library.Version,
		Description: library.Description,
		Tags:        nonNilStrings(library.Tags),
		Active:      library.IsActive,
		SortOrder:   library.SortOrder,
	}
}

func newLibrarySummaries(libraries []core.Library) []librarySummaryJSON {
	summaries := make([]librarySummaryJSON, len(libraries))
	for i, library := range libraries {
		summaries[i] = librarySummaryJSON{
			libraryJSON:  newLibraryJSON(library),
			SectionCount: library.SectionCount,
		}
	}
	return summaries
}

func newLibraryDetail(library core.Library, tree []*core.SectionNode) libraryDetailJSON {
	detail := libraryDetailJSON{libraryJSON: newLibraryJSON(library)}
	if len(tree) > 0 {
		detail.Sections = sectionNodesJSON(tree)
	}
	return detail
}

func newLibCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "lib",
		Short: "Inspect and manage stored documentation libraries",
		Long: `Lists, inspects, and edits stored documentation libraries.



lib list prints every library (active ones only by default), lib show renders one library's metadata and optionally its section tree, and update, enable, disable, and delete adjust metadata, state, and ordering. Deleting removes the library together with all of its sections and asks for confirmation unless --force is passed.`,
		Example: `docs-library-mcp lib list --all
  docs-library-mcp lib show vue --tree`,
		Args: noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(
		newLibListCmd(),
		newLibShowCmd(),
		newLibUpdateCmd(),
		newLibEnableCmd(),
		newLibDisableCmd(),
		newLibDeleteCmd(),
	)
	return cmd
}

type libListOptions struct {
	dbPath string
	all    bool
	json   bool
}

func newLibListCmd() *cobra.Command {
	opts := libListOptions{}
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List stored libraries, active ones only by default",
		Long: `Lists libraries in display order with their active section counts.

		By default only active libraries appear, so a missing library may simply be disabled. --all adds inactive libraries and labels every row with its state. --json emits the same data as a JSON array.`,
		Example: `docs-library-mcp lib list --all
  docs-library-mcp lib list --json`,
		Args: noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runLibList(cmd, opts)
		},
	}
	cmd.Flags().BoolVar(&opts.all, "all", false, "include inactive libraries and label every row with its state")
	cmd.Flags().BoolVar(&opts.json, "json", false, "emit the listing as machine-readable JSON")
	cmd.Flags().StringVar(&opts.dbPath, "db", config.Default().DBPath, "SQLite database file")
	return cmd
}

func runLibList(cmd *cobra.Command, opts libListOptions) error {
	dbPath, err := resolveDatabasePath(cmd, opts.dbPath)
	if err != nil {
		return err
	}
	db, err := openDatabase(dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	libraries, err := core.NewLibraryService(db).List(cmd.Context(), opts.all)
	if err != nil {
		return fmt.Errorf("list libraries: %w", err)
	}

	if opts.json {
		return writeJSON(cmd, newLibrarySummaries(libraries))
	}
	printLibraries(cmd.OutOrStdout(), libraries)
	return nil
}

func printLibraries(out io.Writer, libraries []core.Library) {
	if len(libraries) == 0 {
		fmt.Fprintln(out, "no libraries stored")
		return
	}
	idWidth := idColumnWidth(libraries)
	fmt.Fprintf(out, "%-*s  %-9s  %8s  %s\n", idWidth, "ID", "STATE", "SECTIONS", "NAME (VERSION)")
	for _, library := range libraries {
		fmt.Fprintf(out, "%-*s  %-9s  %8d  %s (%s)\n",
			idWidth, library.ID, activeStateLabel(library.IsActive), library.SectionCount, library.Name, library.Version)
	}
}

// idColumnWidth keeps the ID column flush across every row of a listing.
func idColumnWidth(libraries []core.Library) int {
	width := len("ID")
	for _, library := range libraries {
		if len(library.ID) > width {
			width = len(library.ID)
		}
	}
	return width
}

type libShowOptions struct {
	dbPath string
	tree   bool
	json   bool
}

func newLibShowCmd() *cobra.Command {
	opts := libShowOptions{}
	cmd := &cobra.Command{
		Use:   "show <library-id>",
		Short: "Display one library's metadata, optionally with its section tree",
		Long: `Prints the library's id, name, version, description, tags, active state, and display position.

--tree appends the full section hierarchy as an indented tree, including section ids so they can be fed straight into section commands. --json emits the same data as machine-readable JSON.`,
		Example: `docs-library-mcp lib show vue --tree
  docs-library-mcp lib show vue --json`,
		Args: exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runLibShow(cmd, args[0], opts)
		},
	}
	cmd.Flags().BoolVar(&opts.tree, "tree", false, "append the library's full section hierarchy as an indented tree")
	cmd.Flags().BoolVar(&opts.json, "json", false, "emit the library as machine-readable JSON")
	cmd.Flags().StringVar(&opts.dbPath, "db", config.Default().DBPath, "SQLite database file")
	return cmd
}

func runLibShow(cmd *cobra.Command, id string, opts libShowOptions) error {
	dbPath, err := resolveDatabasePath(cmd, opts.dbPath)
	if err != nil {
		return err
	}
	db, err := openDatabase(dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	service := core.NewLibraryService(db)
	library, err := lookupLibrary(cmd.Context(), service, id)
	if err != nil {
		return err
	}

	var tree []*core.SectionNode
	if opts.tree {
		tree, err = core.NewSectionService(db).Tree(cmd.Context(), id)
		if err != nil {
			return fmt.Errorf("load section tree of library %q: %w", id, err)
		}
	}

	if opts.json {
		return writeJSON(cmd, newLibraryDetail(*library, tree))
	}
	printLibraryDetails(cmd.OutOrStdout(), *library)
	if opts.tree {
		fmt.Fprintln(cmd.OutOrStdout())
		fmt.Fprintln(cmd.OutOrStdout(), "section tree:")
		printSectionTree(cmd.OutOrStdout(), tree)
	}
	return nil
}

// lookupLibrary fails before any write with an error naming the missing id.
func lookupLibrary(ctx context.Context, service *core.LibraryService, id string) (*core.Library, error) {
	library, err := service.Get(ctx, id)
	if err != nil {
		if core.IsNotFound(err) {
			return nil, fmt.Errorf("library %q not found; see lib list --all", id)
		}
		return nil, fmt.Errorf("load library %q: %w", id, err)
	}
	return library, nil
}

func printLibraryDetails(out io.Writer, library core.Library) {
	fmt.Fprintf(out, "id: %s\n", library.ID)
	fmt.Fprintf(out, "name: %s\n", library.Name)
	if library.Version != "" {
		fmt.Fprintf(out, "version: %s\n", library.Version)
	}
	if library.Description != "" {
		fmt.Fprintf(out, "description: %s\n", library.Description)
	}
	fmt.Fprintf(out, "tags: %s\n", joinedTags(library.Tags))
	fmt.Fprintf(out, "state: %s\n", activeStateLabel(library.IsActive))
	fmt.Fprintf(out, "sort_order: %d\n", library.SortOrder)
}

func joinedTags(tags []string) string {
	if len(tags) == 0 {
		return "none"
	}
	return strings.Join(tags, ", ")
}

// printSectionTree indents every level two spaces and prefixes ids so agents
// can chain straight into section commands.
func printSectionTree(out io.Writer, nodes []*core.SectionNode) {
	for _, node := range nodes {
		printSectionTreeNode(out, node, 0)
	}
}

func printSectionTreeNode(out io.Writer, node *core.SectionNode, depth int) {
	indent := strings.Repeat("  ", depth)
	fmt.Fprintf(out, "%s#%d %s [%s]\n", indent, node.Section.ID, node.Section.Title, activeStateLabel(node.Section.IsActive))
	for _, child := range node.Children {
		printSectionTreeNode(out, child, depth+1)
	}
}

type libUpdateOptions struct {
	dbPath      string
	json        bool
	name        string
	version     string
	description string
	order       int
}

func newLibUpdateCmd() *cobra.Command {
	opts := libUpdateOptions{}
	cmd := &cobra.Command{
		Use:   "update <library-id>",
		Short: "Change a library's metadata or display position",
		Long: `Applies the given flags to the stored library; untouched fields keep their current value.

--name, --version, and --description change metadata, and --order repositions the library in listings (positions outside the current range clamp to the ends, and every other library renumbers into a consistent 0..n-1 sequence). The library id itself never changes, so existing references stay stable.`,
		Example: `docs-library-mcp lib update vue --name "Vue 3" --order 0
  docs-library-mcp lib update vue --description "Component framework docs" --json`,
		Args: exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runLibUpdate(cmd, args[0], opts)
		},
	}
	cmd.Flags().StringVar(&opts.name, "name", "", "new library name")
	cmd.Flags().StringVar(&opts.version, "version", "", "new library version")
	cmd.Flags().StringVar(&opts.description, "description", "", "new library description")
	cmd.Flags().IntVar(&opts.order, "order", 0, "new display position in lib list (0 = first)")
	cmd.Flags().BoolVar(&opts.json, "json", false, "emit the updated library as machine-readable JSON")
	cmd.Flags().StringVar(&opts.dbPath, "db", config.Default().DBPath, "SQLite database file")
	return cmd
}

func runLibUpdate(cmd *cobra.Command, id string, opts libUpdateOptions) error {
	input, orderRequested, err := libraryUpdateInput(cmd, opts)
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

	service := core.NewLibraryService(db)
	if _, err := lookupLibrary(cmd.Context(), service, id); err != nil {
		return err
	}

	library, err := service.Update(cmd.Context(), id, input)
	if err != nil {
		return fmt.Errorf("update library %q: %w", id, err)
	}
	if orderRequested {
		library, err = service.Reorder(cmd.Context(), id, opts.order)
		if err != nil {
			return fmt.Errorf("reorder library %q: %w", id, err)
		}
	}

	if opts.json {
		return writeJSON(cmd, newLibraryJSON(*library))
	}
	fmt.Fprintf(cmd.OutOrStdout(), "updated library %q\n", id)
	printLibraryDetails(cmd.OutOrStdout(), *library)
	return nil
}

// libraryUpdateInput layers the explicitly-passed flags over the current
// record: an absent flag must leave its field untouched, so Changed() decides
// membership rather than the empty-string default.
func libraryUpdateInput(cmd *cobra.Command, opts libUpdateOptions) (core.LibraryInput, bool, error) {
	input := core.LibraryInput{}
	if cmd.Flags().Changed("name") {
		input.Name = &opts.name
	}
	if cmd.Flags().Changed("version") {
		input.Version = &opts.version
	}
	if cmd.Flags().Changed("description") {
		input.Description = &opts.description
	}
	orderRequested := cmd.Flags().Changed("order")

	if !orderRequested && !libraryHasInput(input) {
		return input, orderRequested, usageErrorf("nothing to update: pass --name, --version, --description, or --order")
	}
	return input, orderRequested, nil
}

func libraryHasInput(input core.LibraryInput) bool {
	return input.Name != nil || input.Version != nil || input.Description != nil || input.Tags != nil
}

type libStateOptions struct {
	dbPath string
	json   bool
}

func newLibEnableCmd() *cobra.Command {
	opts := libStateOptions{}
	cmd := &cobra.Command{
		Use:   "enable <library-id>",
		Short: "Mark a library as active so the default lib list and search include it",
		Long: `Sets the library's active flag to true.

The change persists: lib list without --all shows the library again, and search over its sections resumes. Content stays untouched.`,
		Example: `docs-library-mcp lib enable vue
  docs-library-mcp lib enable vue --json`,
		Args: exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runLibSetState(cmd, args[0], opts, true)
		},
	}
	cmd.Flags().BoolVar(&opts.json, "json", false, "emit the library as machine-readable JSON")
	cmd.Flags().StringVar(&opts.dbPath, "db", config.Default().DBPath, "SQLite database file")
	return cmd
}

func newLibDisableCmd() *cobra.Command {
	opts := libStateOptions{}
	cmd := &cobra.Command{
		Use:   "disable <library-id>",
		Short: "Mark a library as inactive so the default lib list and search skip it",
		Long: `Sets the library's active flag to false.

The change persists: the library disappears from the default lib list and from search, while lib list --all still shows it with its inactive state. Content stays untouched.`,
		Example: `docs-library-mcp lib disable vue
  docs-library-mcp lib disable vue --json`,
		Args: exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runLibSetState(cmd, args[0], opts, false)
		},
	}
	cmd.Flags().BoolVar(&opts.json, "json", false, "emit the library as machine-readable JSON")
	cmd.Flags().StringVar(&opts.dbPath, "db", config.Default().DBPath, "SQLite database file")
	return cmd
}

func runLibSetState(cmd *cobra.Command, id string, opts libStateOptions, active bool) error {
	dbPath, err := resolveDatabasePath(cmd, opts.dbPath)
	if err != nil {
		return err
	}
	db, err := openDatabase(dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	service := core.NewLibraryService(db)
	if _, err := lookupLibrary(cmd.Context(), service, id); err != nil {
		return err
	}

	var library *core.Library
	if active {
		library, err = service.Enable(cmd.Context(), id)
	} else {
		library, err = service.Disable(cmd.Context(), id)
	}
	if err != nil {
		return fmt.Errorf("set library %q state: %w", id, err)
	}

	if opts.json {
		return writeJSON(cmd, newLibraryJSON(*library))
	}
	fmt.Fprintf(cmd.OutOrStdout(), "library %q is now %s\n", id, activeStateLabel(library.IsActive))
	return nil
}

type libDeleteOptions struct {
	dbPath string
	force  bool
}

func newLibDeleteCmd() *cobra.Command {
	opts := libDeleteOptions{}
	cmd := &cobra.Command{
		Use:   "delete <library-id>",
		Short: "Delete a library together with all of its sections",
		Long: `Removes the library and cascades the deletion to every section under it, including their full-text index entries. This cannot be undone.

		Without --force the command asks for confirmation on an interactive terminal. In a non-interactive context — pipes, scripts, agents — it refuses to run and leaves the library untouched; pass --force to approve the deletion from automation.`,
		Example: `docs-library-mcp lib delete vue --force`,
		Args:    exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runLibDelete(cmd, args[0], opts)
		},
	}
	cmd.Flags().BoolVar(&opts.force, "force", false, "delete immediately without a confirmation prompt")
	cmd.Flags().StringVar(&opts.dbPath, "db", config.Default().DBPath, "SQLite database file")
	return cmd
}

func runLibDelete(cmd *cobra.Command, id string, opts libDeleteOptions) error {
	dbPath, err := resolveDatabasePath(cmd, opts.dbPath)
	if err != nil {
		return err
	}
	db, err := openDatabase(dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	service := core.NewLibraryService(db)
	library, err := lookupLibrary(cmd.Context(), service, id)
	if err != nil {
		return err
	}

	action := fmt.Sprintf("delete library %q and all of its sections?", library.Name)
	if err := confirmDeletion(cmd, opts.force, action); err != nil {
		return err
	}
	if err := service.Delete(cmd.Context(), id); err != nil {
		return fmt.Errorf("delete library %q: %w", id, err)
	}
	fmt.Fprintf(cmd.OutOrStdout(), "deleted library %q (%s)\n", library.ID, library.Name)
	return nil
}
