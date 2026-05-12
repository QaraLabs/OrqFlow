package cmd

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/modeler"
	"github.com/spf13/cobra"
)

func newModelerCommand() *cobra.Command {
	var workflowPath string
	var addr string
	var noOpen bool
	cmd := &cobra.Command{
		Use:   "modeler [workflow.orq]",
		Short: "Open the local workflow modeler for editing .orq layout",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			selectedWorkflowPath, err := resolveWorkflowPathArg(cmd, args, workflowPath, "")
			if err != nil {
				return err
			}
			resolved := ""
			projectRoot, err := resolveModelerRoot()
			if err != nil {
				return err
			}
			if selectedWorkflowPath != "" {
				resolved, projectRoot, err = resolveModelerWorkflow(selectedWorkflowPath)
				if err != nil {
					return err
				}
			}
			webDir := filepath.Join(projectRoot, "apps", "web", "dist")
			if _, err := os.Stat(filepath.Join(webDir, "index.html")); err != nil {
				webDir = ""
			}
			server := &http.Server{Addr: addr, Handler: modeler.New(resolved, webDir).Handler()}
			url := modelerURL(addr)
			if !noOpen {
				_ = openBrowser(url)
			}
			if resolved != "" {
				fmt.Printf("OrqFlow modeler editing %s\n", resolved)
			} else {
				fmt.Println("OrqFlow modeler ready. Open a workflow from the browser.")
			}
			fmt.Printf("Modeler API listening on %s\n", url)
			if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				return err
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&workflowPath, "workflow", "", "path to workflow .orq file")
	cmd.Flags().StringVar(&addr, "addr", ":17402", "modeler listen address")
	cmd.Flags().BoolVar(&noOpen, "no-open", false, "do not open a browser")
	return cmd
}

func modelerURL(addr string) string {
	if strings.HasPrefix(addr, ":") {
		return "http://localhost" + addr + "/modeler"
	}
	if strings.Contains(addr, ":") {
		return "http://" + addr + "/modeler"
	}
	return "http://localhost:" + addr + "/modeler"
}

func resolveModelerRoot() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	root, err := gitOutputContext(context.Background(), cwd, "rev-parse", "--show-toplevel")
	if err != nil {
		return cwd, nil
	}
	return root, nil
}

func resolveModelerWorkflow(explicit string) (string, string, error) {
	if explicit != "" {
		abs, err := filepath.Abs(explicit)
		if err != nil {
			return "", "", err
		}
		if err := ensureFile(abs); err != nil {
			return "", "", err
		}
		root, err := gitOutputContext(context.Background(), filepath.Dir(abs), "rev-parse", "--show-toplevel")
		if err != nil {
			root = filepath.Dir(abs)
		}
		return abs, root, nil
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", "", err
	}
	root, err := gitOutputContext(context.Background(), cwd, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", "", fmt.Errorf("workflow file is required: pass --workflow or run from a git repository with one tracked .orq file")
	}
	workflowFile, err := discoverSingleOrqFile(context.Background(), root)
	if err != nil {
		return "", "", err
	}
	workflowFile = filepath.Join(root, filepath.FromSlash(workflowFile))
	if err := ensureFile(workflowFile); err != nil {
		return "", "", err
	}
	return workflowFile, root, nil
}

func findUp(start, name string) (string, error) {
	dir := start
	for {
		candidate := filepath.Join(dir, name)
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", os.ErrNotExist
		}
		dir = parent
	}
}

func ensureFile(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("%s is a directory", path)
	}
	return nil
}

func openBrowser(url string) error {
	ctx := context.Background()
	switch runtime.GOOS {
	case "darwin":
		return exec.CommandContext(ctx, "open", url).Start()
	case "windows":
		return exec.CommandContext(ctx, "rundll32", "url.dll,FileProtocolHandler", url).Start()
	default:
		return exec.CommandContext(ctx, "xdg-open", url).Start()
	}
}
