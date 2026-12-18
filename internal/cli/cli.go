package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"joria-cli/internal/notes"
	"joria-cli/internal/platform"
)

type application struct {
	configFile func() (string, error)
	discover   func(context.Context) ([]string, error)
	json       bool
	dbPath     string
}

type commandError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *commandError) Error() string { return e.Message }

func failure(code string, err error) error {
	return &commandError{Code: code, Message: err.Error()}
}

func Run(ctx context.Context, args []string, stdout, stderr io.Writer, version string) int {
	app := application{configFile: defaultConfigFile, discover: platform.Discover}
	return app.run(ctx, args, stdout, stderr, version)
}

func (a *application) run(ctx context.Context, args []string, stdout, stderr io.Writer, version string) int {
	root := &cobra.Command{
		Use:           "joria",
		Short:         "Read notes from a local Joria database",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.CompletionOptions.DisableDefaultCmd = true
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.SetArgs(args)
	root.PersistentFlags().BoolVar(&a.json, "json", false, "Output machine-readable JSON")
	root.PersistentFlags().StringVar(&a.dbPath, "db", "", "Use a Joria database file for this command")
	root.AddCommand(a.configCommand(), a.listCommand(false), a.listCommand(true), a.showCommand(), a.statsCommand())

	err := root.ExecuteContext(ctx)
	if err == nil {
		return 0
	}

	var response *commandError
	if !errors.As(err, &response) {
		response = &commandError{Code: "invalid_argument", Message: err.Error()}
	}
	if a.json || requestedJSON(args) {
		_ = json.NewEncoder(stderr).Encode(struct {
			Error *commandError `json:"error"`
		}{response})
	} else {
		_, _ = fmt.Fprintf(stderr, "%s: %s\n", response.Code, response.Message)
	}
	if response.Code == "invalid_argument" || response.Code == "invalid_cursor" {
		return 2
	}
	return 1
}

func requestedJSON(args []string) bool {
	enabled := false
	for _, arg := range args {
		switch arg {
		case "--":
			return enabled
		case "--json", "--json=true":
			enabled = true
		case "--json=false":
			enabled = false
		}
	}
	return enabled
}

func (a *application) output(cmd *cobra.Command, value any, human func(io.Writer) error) error {
	out := cmd.OutOrStdout()
	var err error
	if a.json {
		err = json.NewEncoder(out).Encode(value)
	} else {
		err = human(out)
	}
	if err != nil {
		return failure("output_error", err)
	}
	return nil
}

func (a *application) read(cmd *cobra.Command, query func(*notes.Store) error) error {
	path, _, err := a.resolvePath(nil)
	if err != nil {
		return err
	}
	db, err := notes.Open(cmd.Context(), path)
	if err != nil {
		return failure(notes.ErrorCode(err), err)
	}
	defer db.Close()
	return query(db)
}

type dateFlags struct {
	on, from, to, zone string
}

func (d *dateFlags) register(cmd *cobra.Command) {
	flags := cmd.Flags()
	flags.StringVar(&d.on, "on", "", "Creation date (YYYY-MM-DD)")
	flags.StringVar(&d.from, "from", "", "First creation date (inclusive)")
	flags.StringVar(&d.to, "to", "", "Last creation date (inclusive)")
	flags.StringVar(&d.zone, "tz", "", "IANA time zone (default: system time zone)")
}

func (d dateFlags) dates() (notes.DateRange, error) {
	return notes.ParseDates(d.on, d.from, d.to, d.zone)
}

func (a *application) listCommand(search bool) *cobra.Command {
	cmd := &cobra.Command{Use: "list", Short: "List note previews", Args: cobra.NoArgs}
	var dates dateFlags
	if search {
		cmd.Use = "search [keyword]"
		cmd.Short = "Search note content, creation dates, or both"
		cmd.Args = cobra.MaximumNArgs(1)
		dates.register(cmd)
	}

	limit := cmd.Flags().Int("limit", 20, "Maximum results (1–100)")
	after := cmd.Flags().String("cursor", "", "Cursor from a previous page")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if *limit < 1 || *limit > 100 {
			return errors.New("--limit must be between 1 and 100")
		}
		var term string
		if len(args) == 1 {
			if strings.TrimSpace(args[0]) == "" {
				return errors.New("keyword must not be blank")
			}
			term = args[0]
		}
		dateRange, err := dates.dates()
		if err != nil {
			return err
		}
		if search && term == "" && dateRange.Start == "" && dateRange.End == "" {
			return errors.New("provide a keyword or a date filter")
		}

		return a.read(cmd, func(db *notes.Store) error {
			page, err := db.List(cmd.Context(), term, dateRange, *limit, *after)
			if err != nil {
				return failure(notes.ErrorCode(err), err)
			}
			return a.output(cmd, page, func(w io.Writer) error {
				for _, note := range page.Items {
					if _, err := fmt.Fprintf(w, "%s\t%s\t%s\n", note.ID, note.CreatedAt.Format(time.RFC3339Nano), note.Preview); err != nil {
						return err
					}
				}
				if page.NextCursor != nil {
					_, err := fmt.Fprintln(w, "Next cursor", *page.NextCursor)
					return err
				}
				return nil
			})
		})
	}
	return cmd
}

func (a *application) showCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use: "show <id>", Short: "Read a note's complete Markdown", Args: cobra.ExactArgs(1),
	}
	format := cmd.Flags().String("format", "markdown", "Output format (markdown or json)")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if *format != "markdown" && *format != "json" {
			return errors.New("--format must be markdown or json")
		}
		if a.json && cmd.Flags().Changed("format") && *format == "markdown" {
			return errors.New("--json and --format markdown are mutually exclusive")
		}
		if !notes.ValidNoteID(args[0]) {
			return errors.New("expected a 32-character Joria note ID")
		}
		a.json = a.json || *format == "json"
		return a.read(cmd, func(db *notes.Store) error {
			note, err := db.Show(cmd.Context(), args[0])
			if err != nil {
				return failure(notes.ErrorCode(err), err)
			}
			return a.output(cmd, note, func(w io.Writer) error {
				_, err := io.WriteString(w, note.Content)
				return err
			})
		})
	}
	return cmd
}

func (a *application) statsCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "stats", Short: "Count notes and words", Args: cobra.NoArgs}
	var dates dateFlags
	dates.register(cmd)
	group := cmd.Flags().String("group-by", "", "Group counts by day")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if *group != "" && *group != "day" {
			return errors.New("--group-by must be day")
		}
		dateRange, err := dates.dates()
		if err != nil {
			return err
		}
		return a.read(cmd, func(db *notes.Store) error {
			result, err := db.Stats(cmd.Context(), dateRange, *group == "day")
			if err != nil {
				return failure(notes.ErrorCode(err), err)
			}
			return a.output(cmd, result, func(w io.Writer) error {
				if _, err := fmt.Fprintf(w, "Notes\t%d\nWords\t%d\n", result.NoteCount, result.WordCount); err != nil {
					return err
				}
				if result.Days != nil {
					for _, day := range *result.Days {
						if _, err := fmt.Fprintf(w, "%s\t%d\t%d\n", day.Date, day.NoteCount, day.WordCount); err != nil {
							return err
						}
					}
				}
				return nil
			})
		})
	}
	return cmd
}
