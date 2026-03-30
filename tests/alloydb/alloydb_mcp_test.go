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

package alloydb

import (
	"context"
	"fmt"
	"regexp"
	"testing"
	"time"

	"github.com/googleapis/genai-toolbox/internal/testutils"
	"github.com/googleapis/genai-toolbox/tests"
)

func TestAlloyDBListTools(t *testing.T) {
	// Skip if required environment variables are not set
	if AlloyDBProject == "" {
		t.Skip("'ALLOYDB_PROJECT' not set, skipping test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	toolsFile := getAlloyDBToolsConfig()

	// Start the toolbox server using our NEW helper!
	cmd, cleanup, err := tests.StartMCPServer(ctx, toolsFile)
	if err != nil {
		t.Fatalf("command initialization returned an error: %v", err)
	}
	defer cleanup()

	waitCtx, cancelWait := context.WithTimeout(ctx, 20*time.Second)
	defer cancelWait()
	out, err := testutils.WaitForString(waitCtx, regexp.MustCompile(`Server ready to serve`), cmd.Out)
	if err != nil {
		t.Logf("toolbox command logs: \n%s", out)
		t.Fatalf("toolbox didn't start successfully: %v", err)
	}

	// Verify list of tools
	expectedTools := []tests.MCPToolManifest{
		{
			Name:        "alloydb-list-clusters",
			Description: "Lists all AlloyDB clusters in a given project and location.",
		},
		{
			Name:        "alloydb-list-users",
			Description: "Lists all AlloyDB users within a specific cluster.",
		},
	}

	tests.RunMCPToolsListMethod(t, expectedTools)
}

func TestAlloyDBCallTool(t *testing.T) {
	// Skip if required environment variables are not set
	if AlloyDBProject == "" {
		t.Skip("'ALLOYDB_PROJECT' not set, skipping test")
	}
	vars := getAlloyDBVars(t)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	toolsFile := getAlloyDBToolsConfig()

	cmd, cleanup, err := tests.StartMCPServer(ctx, toolsFile)
	if err != nil {
		t.Fatalf("command initialization returned an error: %v", err)
	}
	defer cleanup()

	waitCtx, cancelWait := context.WithTimeout(ctx, 20*time.Second)
	defer cancelWait()
	out, err := testutils.WaitForString(waitCtx, regexp.MustCompile(`Server ready to serve`), cmd.Out)
	if err != nil {
		t.Logf("toolbox command logs: \n%s", out)
		t.Fatalf("toolbox didn't start successfully: %v", err)
	}

	// Test calling "alloydb-list-clusters"
	args := map[string]any{
		"project":  vars["project"],
		"location": vars["location"],
	}

	wantContains := fmt.Sprintf(`"name":"projects/%s/locations/%s/clusters/%s"`, vars["project"], vars["location"], vars["cluster"])

	tests.RunMCPCustomToolCallMethod(t, "alloydb-list-clusters", args, wantContains)
}
