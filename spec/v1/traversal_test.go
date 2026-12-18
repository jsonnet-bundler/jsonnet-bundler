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

package spec

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

// A jsonnetfile.json may come from any (transitive) dependency, so every
// field that ends up in a path below vendor/ must be rejected while loading
// when it could point somewhere else.
func TestUnmarshalRejectsPathTraversal(t *testing.T) {
	tests := []struct {
		name string
		dep  string
	}{
		{"https user dotdot", `{"source":{"git":{"remote":"https://lab.example/../../../.ssh.git"}},"version":"master"}`},
		{"https user inner dotdot", `{"source":{"git":{"remote":"https://lab.example/a/../../../b/.ssh.git"}},"version":"master"}`},
		{"https user dot", `{"source":{"git":{"remote":"https://lab.example/./repo.git"}},"version":"master"}`},
		{"https repo dotdot", `{"source":{"git":{"remote":"https://lab.example/user/...git"}},"version":"master"}`},
		{"https without .git dotdot", `{"source":{"git":{"remote":"https://lab.example/../.ssh"}},"version":"master"}`},
		{"ssh user dotdot", `{"source":{"git":{"remote":"ssh://git@lab.example/../../../.ssh.git"}},"version":"master"}`},
		{"ssh host dotdot", `{"source":{"git":{"remote":"ssh://git@../../../.ssh.git"}},"version":"master"}`},
		{"scp user dotdot", `{"source":{"git":{"remote":"git@lab.example:../../../.ssh.git"}},"version":"master"}`},
		{"subdir dotdot", `{"source":{"git":{"remote":"https://lab.example/user/repo.git","subdir":"../../../../.ssh"}},"version":"master"}`},
		{"subdir inner dotdot", `{"source":{"git":{"remote":"https://lab.example/user/repo.git","subdir":"a/../../../../../.ssh"}},"version":"master"}`},
		{"subdir dot", `{"source":{"git":{"remote":"https://lab.example/user/repo.git","subdir":"a/./b"}},"version":"master"}`},
		{"legacy name dotdot", `{"source":{"git":{"remote":"https://lab.example/user/repo.git"}},"version":"master","name":"../../escaped"}`},
		{"legacy name inner dotdot", `{"source":{"git":{"remote":"https://lab.example/user/repo.git"}},"version":"master","name":"a/../../escaped"}`},
		{"legacy name absolute", `{"source":{"git":{"remote":"https://lab.example/user/repo.git"}},"version":"master","name":"/tmp/escaped"}`},
		{"legacy name only dotdot", `{"source":{"git":{"remote":"https://lab.example/user/repo.git"}},"version":"master","name":".."}`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var jf JsonnetFile
			err := json.Unmarshal([]byte(fmt.Sprintf(`{"version":1,"dependencies":[%s]}`, tc.dep)), &jf)
			if !assert.Error(t, err, "dependency must be rejected") {
				for _, k := range jf.Dependencies.Keys() {
					t.Logf("accepted with install name %q", k)
				}
			}
		})
	}
}

// Dots inside path elements are legitimate and must keep working.
func TestUnmarshalAcceptsDottedNames(t *testing.T) {
	tests := []struct {
		name     string
		dep      string
		wantName string
	}{
		{"github subdir", `{"source":{"git":{"remote":"https://github.com/ksonnet/ksonnet-lib.git","subdir":"ksonnet.beta.4"}},"version":"master"}`, "github.com/ksonnet/ksonnet-lib/ksonnet.beta.4"},
		{"dotted user and repo", `{"source":{"git":{"remote":"https://lab.example/my.user/my.repo.git"}},"version":"master"}`, "lab.example/my.user/my.repo"},
		{"nested group", `{"source":{"git":{"remote":"https://gitlab.com/group/sub.group/repo.git"}},"version":"master"}`, "gitlab.com/group/sub.group/repo"},
		{"nested subdir", `{"source":{"git":{"remote":"https://lab.example/user/repo.git","subdir":"a/b.c/d"}},"version":"master"}`, "lab.example/user/repo/a/b.c/d"},
		{"ssh", `{"source":{"git":{"remote":"ssh://git@lab.example/user/repo.git"}},"version":"master"}`, "lab.example/user/repo"},
		{"scp", `{"source":{"git":{"remote":"git@lab.example:user/repo.git"}},"version":"master"}`, "lab.example/user/repo"},
		{"legacy name", `{"source":{"git":{"remote":"https://lab.example/user/repo.git"}},"version":"master","name":"ksonnet"}`, "lab.example/user/repo"},
		{"trailing slash subdir", `{"source":{"git":{"remote":"https://github.com/grafana/jsonnet-libs.git","subdir":"kube-state-metrics/"}},"version":"master"}`, "github.com/grafana/jsonnet-libs/kube-state-metrics/"},
		{"root subdir", `{"source":{"git":{"remote":"https://lab.example/user/repo.git","subdir":"/"}},"version":"master"}`, "lab.example/user/repo/"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var jf JsonnetFile
			err := json.Unmarshal([]byte(fmt.Sprintf(`{"version":1,"dependencies":[%s]}`, tc.dep)), &jf)
			if assert.NoError(t, err) {
				_, ok := jf.Dependencies.Get(tc.wantName)
				assert.True(t, ok, "expected dependency %q, got %v", tc.wantName, jf.Dependencies.Keys())
			}
		})
	}
}
