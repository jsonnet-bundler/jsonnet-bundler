// Copyright 2018 jsonnet-bundler authors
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

package deps

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// URIs given to `jb install <uri>` must not produce a git dependency whose
// install path leaves vendor/.
func TestParseRejectsPathTraversal(t *testing.T) {
	uris := []string{
		"lab.example/../.ssh",
		"lab.example/user/repo/../../../../.ssh",
		"https://lab.example/../../../.ssh.git",
		"https://lab.example/user/repo.git/../../../../.ssh",
		"ssh://git@lab.example/../../../.ssh.git",
		"git@lab.example:../../../.ssh.git",
	}

	for _, uri := range uris {
		t.Run(uri, func(t *testing.T) {
			// empty dir, so the local fallback cannot match either
			d := Parse(t.TempDir(), uri)
			if d != nil && d.Source.GitSource != nil {
				t.Errorf("parsed into git dependency with install name %q", d.Name())
			}
		})
	}
}

func TestParseAcceptsDottedNames(t *testing.T) {
	tests := map[string]string{
		"github.com/ksonnet/ksonnet-lib/ksonnet.beta.4": "github.com/ksonnet/ksonnet-lib/ksonnet.beta.4",
		"lab.example/my.user/my.repo":                   "lab.example/my.user/my.repo",
		"https://gitlab.com/group/sub.group/repo.git":   "gitlab.com/group/sub.group/repo",
		"git@lab.example:user/repo.git/a/b.c":           "lab.example/user/repo/a/b.c",
	}

	for uri, want := range tests {
		t.Run(uri, func(t *testing.T) {
			d := Parse(t.TempDir(), uri)
			if assert.NotNil(t, d) && assert.NotNil(t, d.Source.GitSource) {
				assert.Equal(t, want, d.Name())
			}
		})
	}
}
