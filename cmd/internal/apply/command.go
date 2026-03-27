// Copyright 2026 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package apply

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/goccy/go-yaml"
	"github.com/googleapis/genai-toolbox/cmd/internal"
	"github.com/googleapis/genai-toolbox/internal/util"
	"github.com/spf13/cobra"
)

type applyCmd struct {
	*cobra.Command
	port    int
	address string
}

func NewCommand(opts *internal.ToolboxOptions) *cobra.Command {
	cmd := &applyCmd{}
	cmd.Command = &cobra.Command{
		Use:   "apply",
		Short: "Apply configuration to the toolbox server",
		Long:  "Apply configuration to the toolbox server",
	}
	flags := cmd.Flags()
	internal.ConfigFileFlags(flags, opts)
	flags.StringVarP(&cmd.address, "address", "a", "127.0.0.1", "Address of the server that is running on.")
	flags.IntVarP(&cmd.port, "port", "p", 5000, "Port of the server that is listening on.")
	cmd.RunE = func(*cobra.Command, []string) error { return runApply(cmd, opts) }
	return cmd.Command
}

func runApply(cmd *applyCmd, opts *internal.ToolboxOptions) error {
	ctx, cancel := context.WithCancel(cmd.Context())
	defer cancel()

	ctx, shutdown, err := opts.Setup(ctx)
	if err != nil {
		return err
	}
	defer func() {
		_ = shutdown(ctx)
	}()
	logger := opts.Logger

	filePaths, _, err := opts.GetCustomConfigFiles(ctx)
	if err != nil {
		errMsg := fmt.Errorf("failed to retrieve config files: %w", err)
		logger.ErrorContext(ctx, errMsg.Error())
		return errMsg
	}

	logger.InfoContext(ctx, "starting apply sequence", "count", len(filePaths))
	for _, filePath := range filePaths {
		f, err := os.Open(filePath)
		if err != nil {
			errMsg := fmt.Errorf("unable to open file at %q: %w", filePath, err)
			logger.ErrorContext(ctx, errMsg.Error())
			return errMsg
		}
		decoder := yaml.NewDecoder(f)
		// for loop to loop through documents with the `---` separator
		for {
			var resource map[string]any
			if err := decoder.DecodeContext(ctx, &resource); err != nil {
				if err == io.EOF {
					break
				}
				f.Close()
				errMsg := fmt.Errorf("unable to decode YAML document: %w", err)
				logger.ErrorContext(ctx, errMsg.Error())
				return errMsg
			}
			if len(resource) == 0 {
				continue
			}
			kind, kOk := resource["kind"].(string)
			name, nOk := resource["name"].(string)
			if !kOk || !nOk {
				f.Close()
				errMsg := fmt.Errorf("invalid resource schema: missing metadata in %s: kind and name are required", filePath)
				logger.ErrorContext(ctx, errMsg.Error())
				return errMsg
			}
			delete(resource, "kind")

			// send update
			if err := applyResource(ctx, cmd.address, cmd.port, kind, name, resource); err != nil {
				f.Close()
				logger.ErrorContext(ctx, err.Error())
				return err
			}
		}
		f.Close()
	}
	logger.InfoContext(ctx, "Done applying")
	return nil
}

// Helper function to keep the main loop readable
func applyResource(ctx context.Context, address string, port int, kind, name string, data any) error {
	logger, err := util.LoggerFromContext(ctx)
	if err != nil {
		return err
	}

	url := fmt.Sprintf("http://%s:%s/admin/%s/%s", address, port, kind, name)

	jsonData, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("marshal failed for %s/%s: %w", kind, name, err)
	}

	// Use NewRequestWithContext to respect timeouts/cancellation
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, url, bytes.NewReader(jsonData))
	if err != nil {
		return fmt.Errorf("request creation failed: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		logger.ErrorContext(ctx, "network error", "kind", kind, "name", name, "error", err)
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		respBody, _ := io.ReadAll(resp.Body)
		err := fmt.Errorf("server returned %d: %s", resp.StatusCode, string(bytes.TrimSpace(respBody)))
		logger.ErrorContext(ctx, "apply failed", "kind", kind, "name", name, "status", resp.StatusCode)
		return err
	}
	return nil
}
