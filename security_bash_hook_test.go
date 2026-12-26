// Copyright © 2026 Kube logging authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//    http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSecurityBashHook(t *testing.T) {
	tests := map[string]struct {
		commands []string
		denied   bool
	}{
		"destructive commands are denied": {
			denied: true,
			commands: []string{
				`git reset --hard HEAD`,
				`git reset origin/main --hard`,
				`git -C . reset --hard HEAD`,
				`git -c core.pager=cat --no-pager reset -q --hard`,
				`git checkout -- main.go`,
				`git -C . checkout -- main.go`,
				`git clean -fdx`,
				`git clean -d -f`,
				`git clean --force`,
				`git -C . clean -fdx`,
				`rm -rf build`,
				`rm -r -f /`,
				`rm -f -R build`,
				`rm -r build -f`,
				`rm --recursive --force build`,
				`\rm -rf /`,
				`/bin/rm -rf /`,
				`make test && rm -r -f build`,
				`find . -name '*.log' -delete`,
				`find . -regextype egrep -regex '.*[.](log|tmp)' -delete`,
				`sh -c 'rm -rf build'`,
			},
		},
		"other commands are allowed": {
			commands: []string{
				`git reset HEAD~1`,
				`git -C . status`,
				`git checkout -b main-fix`,
				`git clean -n`,
				`git clean -n && grep -f patterns.txt main.go`,
				`git commit -m "document reset --hard"`,
				`rm -r build`,
				`rm -f a.txt`,
				`rm -r build; rm -f a.txt`,
				`rm -r build && grep -f patterns.txt main.go`,
				`rm --force report-r.txt`,
				`docker run --rm -f x -r y`,
				`find . -name '*.log'`,
				`make test`,
			},
		},
	}

	for name, tt := range tests {
		for _, command := range tt.commands {
			t.Run(name+"/"+command, func(t *testing.T) {
				input, err := json.Marshal(map[string]any{
					"tool_name":  "Bash",
					"tool_input": map[string]string{"command": command},
				})
				require.NoError(t, err)

				cmd := exec.Command(".claude/hooks/security-bash.sh")
				cmd.Stdin = strings.NewReader(string(input))
				output, err := cmd.Output()
				require.NoError(t, err)

				if tt.denied {
					require.Contains(t, string(output), `"permissionDecision":"deny"`)
				} else {
					require.Empty(t, string(output))
				}
			})
		}
	}
}
