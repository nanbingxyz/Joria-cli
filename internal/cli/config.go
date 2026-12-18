package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"joria-cli/internal/notes"
)

type settings struct {
	DBPath string `json:"db_path"`
}

func defaultConfigFile() (string, error) {
	directory, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(directory, "Joria CLI", "config.json"), nil
}

func (a *application) loadSettings() (settings, error) {
	path, err := a.configFile()
	if err != nil {
		return settings{}, failure("config_error", err)
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return settings{}, nil
	}
	if err != nil {
		return settings{}, failure("config_error", err)
	}
	var config settings
	if err := json.Unmarshal(data, &config); err != nil {
		return settings{}, failure("config_error", fmt.Errorf("%s: %w", path, err))
	}
	return config, nil
}

func saveSettings(path string, config settings) error {
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(directory, ".config-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if err := json.NewEncoder(file).Encode(config); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func normalizePath(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("provide a database file path")
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(absolute); err == nil {
		absolute = resolved
	}
	return absolute, nil
}

func (a *application) resolvePath(saved *settings) (path, source string, err error) {
	switch {
	case a.dbPath != "":
		path, source = a.dbPath, "flag"
	case os.Getenv("JORIA_DB") != "":
		path, source = os.Getenv("JORIA_DB"), "environment"
	default:
		if saved == nil {
			config, readErr := a.loadSettings()
			if readErr != nil {
				return "", "", readErr
			}
			saved = &config
		}
		if saved.DBPath == "" {
			return "", "", failure("db_not_configured", errors.New("run 'joria config detect-db' or check Joria's Storage Location, then run 'joria config set db-path <path>'"))
		}
		path, source = saved.DBPath, "config"
	}
	path, err = normalizePath(path)
	return path, source, err
}

func (a *application) configCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "config", Short: "Find and select the Joria database"}
	cmd.AddCommand(
		&cobra.Command{Use: "detect-db", Short: "Find database files opened by Joria", Args: cobra.NoArgs, RunE: a.detectDB},
		&cobra.Command{Use: "show", Short: "Show the saved and active database paths", Args: cobra.NoArgs, RunE: a.showConfig},
		&cobra.Command{Use: "set db-path <path>", Short: "Validate and save a database path", Args: configArgs(2), RunE: a.setConfig},
		&cobra.Command{Use: "unset db-path", Short: "Clear the saved database path", Args: configArgs(1), RunE: a.unsetConfig},
	)
	return cmd
}

func configArgs(count int) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if err := cobra.ExactArgs(count)(cmd, args); err != nil {
			return err
		}
		if args[0] != "db-path" {
			return errors.New("supported setting: db-path")
		}
		return nil
	}
}

type accessStatus struct {
	Status  string `json:"status"`
	Message string `json:"message,omitempty"`
}

func databaseStatus(cmd *cobra.Command, path string) accessStatus {
	db, err := notes.Open(cmd.Context(), path)
	if err != nil {
		return accessStatus{notes.ErrorCode(err), err.Error()}
	}
	_ = db.Close()
	return accessStatus{Status: "ok"}
}

func (a *application) setConfig(cmd *cobra.Command, args []string) error {
	path, err := normalizePath(args[1])
	if err != nil {
		return err
	}
	if access := databaseStatus(cmd, path); access.Status != "ok" {
		return &commandError{Code: access.Status, Message: access.Message}
	}
	configFile, err := a.configFile()
	if err != nil {
		return failure("config_error", err)
	}
	if err := saveSettings(configFile, settings{DBPath: path}); err != nil {
		return failure("config_error", err)
	}
	return a.printSavedPath(cmd, path)
}

func (a *application) unsetConfig(cmd *cobra.Command, args []string) error {
	path, err := a.configFile()
	if err != nil {
		return failure("config_error", err)
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return failure("config_error", err)
	}
	return a.printSavedPath(cmd, "")
}

func (a *application) printSavedPath(cmd *cobra.Command, path string) error {
	return a.output(cmd, struct {
		SavedPath string `json:"saved_path"`
	}{path}, func(w io.Writer) error {
		if path == "" {
			path = "No saved database path"
		}
		_, err := fmt.Fprintln(w, path)
		return err
	})
}

func (a *application) showConfig(cmd *cobra.Command, args []string) error {
	config, err := a.loadSettings()
	if err != nil {
		return err
	}
	path, source, err := a.resolvePath(&config)
	var access accessStatus
	if err != nil {
		var response *commandError
		if !errors.As(err, &response) || response.Code != "db_not_configured" {
			return err
		}
		access = accessStatus{response.Code, response.Message}
	} else {
		access = databaseStatus(cmd, path)
	}
	return a.output(cmd, struct {
		SavedPath  string `json:"saved_path"`
		ActivePath string `json:"active_path"`
		Source     string `json:"source"`
		accessStatus
	}{config.DBPath, path, source, access}, func(w io.Writer) error {
		_, err := fmt.Fprintf(w, "Saved path\t%s\nActive path\t%s\nSource\t%s\nStatus\t%s\n", config.DBPath, path, source, access.Status)
		return err
	})
}

func (a *application) detectDB(cmd *cobra.Command, args []string) error {
	paths, err := a.discover(cmd.Context())
	if err != nil {
		if cmd.Context().Err() != nil {
			return failure("interrupted", err)
		}
		return failure("probe_failed", err)
	}

	type candidate struct {
		Path string `json:"path"`
		accessStatus
	}
	candidates := make([]candidate, 0, len(paths))
	seen := make(map[string]struct{}, len(paths))
	for _, path := range paths {
		normalized, err := normalizePath(path)
		if err != nil {
			return failure("probe_failed", err)
		}
		if _, found := seen[normalized]; found {
			continue
		}
		seen[normalized] = struct{}{}
		candidates = append(candidates, candidate{normalized, databaseStatus(cmd, normalized)})
	}
	slices.SortFunc(candidates, func(a, b candidate) int { return strings.Compare(a.Path, b.Path) })

	defaultPath := ""
	if home, err := os.UserHomeDir(); err == nil {
		defaultPath = filepath.Join(home, "Documents", "Joria", "joria.db")
	}
	return a.output(cmd, struct {
		Candidates  []candidate `json:"candidates"`
		DefaultPath string      `json:"default_candidate,omitempty"`
	}{candidates, defaultPath}, func(w io.Writer) error {
		for _, item := range candidates {
			if _, err := fmt.Fprintf(w, "%s\t%s\n", item.Path, item.Status); err != nil {
				return err
			}
		}
		if len(candidates) == 0 {
			_, err := fmt.Fprintf(w, "No open Joria database found. Check Storage Location in Joria Settings.\nDefault candidate: %s\n", defaultPath)
			return err
		}
		return nil
	})
}
