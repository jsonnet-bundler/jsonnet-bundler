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

package pkg

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v1 "github.com/jsonnet-bundler/jsonnet-bundler/spec/v1"
	"github.com/jsonnet-bundler/jsonnet-bundler/spec/v1/deps"
)

// These tests install dependencies from local git repositories. Remotes are
// mapped to them with git's url.<base>.insteadOf, so no network is used.
//
// Layout below the test's temp dir:
//
//	root/
//	├── gitconfig
//	├── repos/<name>         served git repositories
//	└── home/                the "victim's" home
//	    ├── .ssh/            sentinel that must survive
//	    └── proj/
//	        ├── jsonnetfile.json
//	        └── vendor/
//
// Every escape a test provokes stays inside root, also on unfixed code.

type traversalEnv struct {
	t      *testing.T
	root   string
	home   string
	proj   string
	vendor string
	ssh    string
}

func newTraversalEnv(t *testing.T) *traversalEnv {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not found")
	}

	root := t.TempDir()
	e := &traversalEnv{
		t:      t,
		root:   root,
		home:   filepath.Join(root, "home"),
		proj:   filepath.Join(root, "home", "proj"),
		vendor: filepath.Join(root, "home", "proj", "vendor"),
		ssh:    filepath.Join(root, "home", ".ssh"),
	}

	require.NoError(t, os.MkdirAll(filepath.Join(e.vendor, ".tmp"), 0o755))
	require.NoError(t, os.MkdirAll(e.ssh, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(e.ssh, "id_lab"), []byte("SECRET\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(e.ssh, "authorized_keys"), []byte("legit\n"), 0o600))

	cfg := filepath.Join(root, "gitconfig")
	require.NoError(t, os.WriteFile(cfg, []byte(
		"[user]\n\tname = jb-test\n\temail = jb-test@example.invalid\n"+
			"[init]\n\tdefaultBranch = master\n"+
			"[commit]\n\tgpgsign = false\n"), 0o644))
	t.Setenv("GIT_CONFIG_GLOBAL", cfg)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("HOME", e.home)

	quiet := GitQuiet
	GitQuiet = true
	t.Cleanup(func() { GitQuiet = quiet })

	return e
}

func (e *traversalEnv) git(dir string, args ...string) {
	e.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(e.t, err, "git %v: %s", args, out)
}

// repo creates a git repository with the given files and symlinks
// (path -> link target) and serves it at remote.
func (e *traversalEnv) repo(name, remote string, files, symlinks map[string]string) {
	e.t.Helper()
	dir := filepath.Join(e.root, "repos", name)
	require.NoError(e.t, os.MkdirAll(dir, 0o755))
	e.git(dir, "init", "-q")
	for p, content := range files {
		require.NoError(e.t, os.MkdirAll(filepath.Dir(filepath.Join(dir, p)), 0o755))
		require.NoError(e.t, os.WriteFile(filepath.Join(dir, p), []byte(content), 0o644))
	}
	for p, target := range symlinks {
		require.NoError(e.t, os.MkdirAll(filepath.Dir(filepath.Join(dir, p)), 0o755))
		require.NoError(e.t, os.Symlink(target, filepath.Join(dir, p)))
	}
	e.git(dir, "add", "-A")
	e.git(dir, "commit", "-q", "-m", "init")
	e.git(e.root, "config", "--global", "--add", fmt.Sprintf("url.file://%s.insteadOf", dir), remote)
}

// attackerRepo is served at a URL the attacker controls and contains a
// single authorized_keys file.
func (e *traversalEnv) attackerRepo(remote string) {
	e.t.Helper()
	e.repo("evil", remote, map[string]string{"authorized_keys": "ssh-ed25519 ATTACKER\n"}, nil)
}

// pkgA is the library the victim depends on directly. Its jsonnetfile.json
// lists dep as its only dependency.
func (e *traversalEnv) pkgA(dep string, symlinks map[string]string) {
	e.t.Helper()
	e.repo("pkg-a", "https://lab.example/attacker/pkg-a.git", map[string]string{
		"jsonnetfile.json": fmt.Sprintf(`{"version":1,"dependencies":[%s]}`, dep),
		"main.libsonnet":   "{}\n",
	}, symlinks)
}

// ensure installs pkg-a into the project, the way `jb install` does.
func (e *traversalEnv) ensure(legacyImports bool) (*deps.Ordered, error) {
	e.t.Helper()
	jf := directDeps(e.t, legacyImports, `{"source":{"git":{"remote":"https://lab.example/attacker/pkg-a.git"}},"version":"master"}`)
	return Ensure(jf, e.vendor, deps.NewOrdered())
}

func directDeps(t *testing.T, legacyImports bool, dep string) v1.JsonnetFile {
	t.Helper()
	var jf v1.JsonnetFile
	require.NoError(t, json.Unmarshal([]byte(fmt.Sprintf(`{"version":1,"legacyImports":%t,"dependencies":[%s]}`, legacyImports, dep)), &jf))
	return jf
}

// assertSSHIntact checks that nothing outside vendor/ was touched.
func (e *traversalEnv) assertSSHIntact() {
	e.t.Helper()
	key, err := os.ReadFile(filepath.Join(e.ssh, "id_lab"))
	if assert.NoError(e.t, err, "~/.ssh/id_lab was removed") {
		assert.Equal(e.t, "SECRET\n", string(key))
	}
	ak, err := os.ReadFile(filepath.Join(e.ssh, "authorized_keys"))
	if assert.NoError(e.t, err, "~/.ssh/authorized_keys was removed") {
		assert.Equal(e.t, "legit\n", string(ak), "~/.ssh/authorized_keys was replaced")
	}
}

// Control: a nested dependency with a normal remote installs below vendor/.
func TestEnsureNestedDependency(t *testing.T) {
	e := newTraversalEnv(t)
	e.repo("pkg-b", "https://lab.example/attacker/pkg-b.git", map[string]string{"main.libsonnet": "{}\n"}, nil)
	e.pkgA(`{"source":{"git":{"remote":"https://lab.example/attacker/pkg-b.git"}},"version":"master"}`, nil)

	locks, err := e.ensure(false)
	require.NoError(t, err)

	assert.FileExists(t, filepath.Join(e.vendor, "lab.example/attacker/pkg-a/main.libsonnet"))
	assert.FileExists(t, filepath.Join(e.vendor, "lab.example/attacker/pkg-b/main.libsonnet"))
	assert.ElementsMatch(t, []string{"lab.example/attacker/pkg-a", "lab.example/attacker/pkg-b"}, locks.Keys())
	e.assertSSHIntact()
}

// The reported issue: "../" in the user part of a nested remote.
func TestEnsureRejectsDotDotRemote(t *testing.T) {
	e := newTraversalEnv(t)
	// vendor/lab.example/../../../.ssh == home/.ssh
	remote := "https://lab.example/../../../.ssh.git"
	e.attackerRepo(remote)
	e.pkgA(fmt.Sprintf(`{"source":{"git":{"remote":%q}},"version":"master"}`, remote), nil)

	_, err := e.ensure(false)
	assert.Error(t, err)
	t.Logf("refused: %v", err)
	e.assertSSHIntact()
}

// "../" in the subdir of a nested dependency.
func TestEnsureRejectsDotDotSubdir(t *testing.T) {
	e := newTraversalEnv(t)
	remote := "https://lab.example/attacker/evil.git"
	e.attackerRepo(remote)
	// vendor/lab.example/attacker/evil/../../../../../.ssh == home/.ssh
	e.pkgA(fmt.Sprintf(`{"source":{"git":{"remote":%q,"subdir":"../../../../../.ssh"}},"version":"master"}`, remote), nil)

	_, err := e.ensure(false)
	assert.Error(t, err)
	t.Logf("refused: %v", err)
	e.assertSSHIntact()
}

// No "../" anywhere: pkg-a ships a symlink, and a nested remote installs
// through it. A lexical "is it below vendor/" check does not catch this.
func TestEnsureRejectsSymlinkInDestination(t *testing.T) {
	e := newTraversalEnv(t)
	remote := "https://lab.example/attacker/pkg-a/home/.ssh.git"
	e.attackerRepo(remote)
	// vendor/lab.example/attacker/pkg-a/home -> home
	e.pkgA(fmt.Sprintf(`{"source":{"git":{"remote":%q}},"version":"master"}`, remote),
		map[string]string{"home": "../../../../.."})

	_, err := e.ensure(false)
	assert.Error(t, err)
	t.Logf("refused: %v", err)
	e.assertSSHIntact()
}

// No "../" anywhere: the dependency's own checkout contains a symlink, and its
// subdir points through it, so the victim's directory becomes the source of
// the final rename into vendor/. Today the sparse checkout for the subdir
// leaves "link" out, so this guards against that changing.
func TestEnsureRejectsSymlinkInSubdirSource(t *testing.T) {
	e := newTraversalEnv(t)
	remote := "https://lab.example/attacker/evil.git"
	e.repo("evil", remote, map[string]string{"README": "x\n"}, map[string]string{"link": e.home})
	e.pkgA(fmt.Sprintf(`{"source":{"git":{"remote":%q,"subdir":"link/.ssh"}},"version":"master"}`, remote), nil)

	_, err := e.ensure(false)
	assert.Error(t, err)
	t.Logf("refused: %v", err)
	e.assertSSHIntact()
}

// The legacy "name" field is used to build the legacy import symlink.
func TestEnsureRejectsLegacyNameEscape(t *testing.T) {
	e := newTraversalEnv(t)
	e.repo("pkg-b", "https://lab.example/attacker/pkg-b.git", map[string]string{"main.libsonnet": "{}\n"}, nil)
	// vendor/../../escaped == home/escaped
	e.pkgA(`{"source":{"git":{"remote":"https://lab.example/attacker/pkg-b.git"}},"version":"master","name":"../../escaped"}`, nil)

	_, err := e.ensure(true)
	assert.Error(t, err)
	t.Logf("refused: %v", err)

	_, err = os.Lstat(filepath.Join(e.home, "escaped"))
	assert.True(t, os.IsNotExist(err), "legacy symlink was created outside vendor/")
	e.assertSSHIntact()
}
