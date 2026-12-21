// Copyright 2018 jsonnet-bundler authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
package deps

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	GitSchemeSSH              = "ssh://git@"
	GitSchemeHTTPS            = "https://"
	GitSchemeHTTPSAzureDevops = "https://dev.azure.com"
)

// Git holds all required information for cloning a package from git
type Git struct {
	// Scheme (Protocol) used (https, git+ssh)
	Scheme string

	// Hostname the repo is located at
	Host string
	// User (example.com/<user>)
	User string
	// Repo (example.com/<user>/<repo>)
	Repo string
	// Subdir (example.com/<user>/<repo>/<subdir>)
	Subdir string
}

// json representation of Git (for compatiblity with old format)
type jsonGit struct {
	Remote string `json:"remote"`
	Subdir string `json:"subdir"`
}

// MarshalJSON takes care of translating between Git and jsonGit
func (gs *Git) MarshalJSON() ([]byte, error) {
	j := jsonGit{
		Remote: gs.Remote(),
		Subdir: strings.TrimPrefix(gs.Subdir, "/"),
	}
	return json.Marshal(j)
}

// UnmarshalJSON takes care of translating between Git and jsonGit
func (gs *Git) UnmarshalJSON(data []byte) error {
	var j jsonGit
	if err := json.Unmarshal(data, &j); err != nil {
		return err
	}

	tmp := parseGitURI(j.Remote)
	if tmp == nil {
		return fmt.Errorf("unable to parse git url `%s` ", j.Remote)
	}
	gs.Host = tmp.Source.GitSource.Host
	gs.User = tmp.Source.GitSource.User
	gs.Repo = tmp.Source.GitSource.Repo
	gs.Scheme = tmp.Source.GitSource.Scheme
	gs.Subdir = ""
	if j.Subdir != "" {
		gs.Subdir = "/" + strings.TrimPrefix(j.Subdir, "/")
	}

	return gs.Validate()
}

// Validate returns an error if the package would not be installed strictly
// below the vendor directory: Name() must not contain "." or ".." elements,
// empty elements or backslashes. A trailing slash in Subdir is allowed.
func (gs *Git) Validate() error {
	for field, v := range map[string]string{"host": gs.Host, "user": gs.User, "repo": gs.Repo} {
		if err := validatePath(v, false); err != nil {
			return fmt.Errorf("invalid git %s %q: %w", field, v, err)
		}
	}
	if repo := strings.TrimSuffix(gs.Repo, ".git"); repo != gs.Repo {
		if err := validatePath(repo, false); err != nil {
			return fmt.Errorf("invalid git repo %q: %w", gs.Repo, err)
		}
	}
	// "/" is the whole repository, like ""
	if sd := strings.TrimPrefix(gs.Subdir, "/"); sd != "" {
		if err := validatePath(sd, true); err != nil {
			return fmt.Errorf("invalid git subdir %q: %w", gs.Subdir, err)
		}
	}
	return nil
}

// validatePath checks that p is a relative, slash-separated path that stays
// where it is joined to: no "." or ".." elements, no empty elements (except a
// trailing one if allowTrailingSlash) and no backslashes.
func validatePath(p string, allowTrailingSlash bool) error {
	if p == "" {
		return fmt.Errorf("empty path")
	}
	if strings.Contains(p, `\`) {
		return fmt.Errorf("backslashes are not allowed")
	}
	if allowTrailingSlash && len(p) > 1 {
		p = strings.TrimSuffix(p, "/")
	}
	for _, e := range strings.Split(p, "/") {
		switch e {
		case "":
			return fmt.Errorf("empty path elements are not allowed")
		case ".", "..":
			return fmt.Errorf("%q path elements are not allowed", e)
		}
	}
	return nil
}

// Name returns the repository in a go-like format (example.com/user/repo/subdir)
func (gs *Git) Name() string {
	return fmt.Sprintf("%s/%s/%s%s", gs.Host, gs.User, strings.TrimSuffix(gs.Repo, ".git"), gs.Subdir)
}

// LegacyName returns the last element of the packages path
// example: github.com/ksonnet/ksonnet-lib/ksonnet.beta.4 becomes ksonnet.beta.4
func (gs *Git) LegacyName() string {
	return filepath.Base(strings.TrimSuffix(gs.Repo, ".git") + gs.Subdir)
}

var gitProtoFmts = map[string]string{
	GitSchemeSSH:              GitSchemeSSH + "%s/%s/%s.git",
	GitSchemeHTTPS:            GitSchemeHTTPS + "%s/%s/%s.git",
	GitSchemeHTTPSAzureDevops: GitSchemeHTTPS + "%s/%s/%s",
}

// Remote returns a remote string that can be passed to git
func (gs *Git) Remote() string {
	return fmt.Sprintf(gitProtoFmts[gs.Scheme],
		gs.Host, gs.User, gs.Repo,
	)
}

// regular expressions for matching package uris
const (
	gitSSHExp = `ssh://git@(?P<host>.+)/(?P<user>.+)/(?P<repo>.+).git`
	gitSCPExp = `^git@(?P<host>.+):(?P<user>.+)/(?P<repo>.+).git`
	// The long ugly pattern for ${host} here is a generic pattern for "valid URL with zero or more subdomains and a valid TLD"
	gitHTTPSSubgroup       = `(?P<host>[a-zA-Z0-9][a-zA-Z0-9-\.]{1,61}[a-zA-Z0-9]\.[a-zA-Z]{2,})/(?P<user>[-_~a-zA-Z0-9/\.]+)/(?P<repo>[-_a-zA-Z0-9\.]+)\.git`
	gitHTTPSExp            = `(?P<host>[a-zA-Z0-9][a-zA-Z0-9-\.]{1,61}[a-zA-Z0-9]\.[a-zA-Z]{2,})/(?P<user>[-_~a-zA-Z0-9\.]+)/(?P<repo>[-_a-zA-Z0-9\.]+)`
	gitAzureDevopsHTTPSExp = `(?P<host>[a-zA-Z0-9][a-zA-Z0-9-\.]{1,61}[a-zA-Z0-9]\.[a-zA-Z]{2,})/(?P<user>[-_a-zA-Z0-9/\-\.\s]+/_git)/(?P<repo>[-_a-zA-Z0-9\.]+)`
)

var (
	VersionRegex        = `@(?P<version>.*)`
	PathRegex           = `/(?P<subdir>.*)`
	PathAndVersionRegex = `/(?P<subdir>.*)@(?P<version>.*)`
)

// parseGit parses uri into a git dependency. It returns nil if uri is not a
// git uri, or if the dependency would not be installed below vendor/.
func parseGit(uri string) *Dependency {
	d := parseGitURI(uri)
	if d == nil || d.Source.GitSource.Validate() != nil {
		return nil
	}
	return d
}

func parseGitURI(uri string) *Dependency {
	var d = Dependency{
		Version: "master",
		Source:  Source{},
	}
	var gs *Git
	var version string

	switch {
	case reMatch(gitSSHExp, uri):
		gs, version = match(uri, gitSSHExp)
		gs.Scheme = GitSchemeSSH
	case reMatch(gitSCPExp, uri):
		gs, version = match(uri, gitSCPExp)
		gs.Scheme = GitSchemeSSH
	case reMatch(gitAzureDevopsHTTPSExp, uri):
		gs, version = match(uri, gitAzureDevopsHTTPSExp)
		gs.Scheme = GitSchemeHTTPSAzureDevops
	case reMatch(gitHTTPSSubgroup, uri):
		gs, version = match(uri, gitHTTPSSubgroup)
		gs.Scheme = GitSchemeHTTPS
	case reMatch(gitHTTPSExp, uri):
		gs, version = match(uri, gitHTTPSExp)
		gs.Scheme = GitSchemeHTTPS
	default:
		return nil
	}

	if gs.Subdir != "" {
		gs.Subdir = "/" + gs.Subdir
	}

	d.Source.GitSource = gs
	if version != "" {
		d.Version = version
	}
	return &d
}

func match(p string, exp string) (gs *Git, version string) {
	gs = &Git{}
	exps := []*regexp.Regexp{
		regexp.MustCompile(exp + PathAndVersionRegex),
		regexp.MustCompile(exp + PathRegex),
		regexp.MustCompile(exp + VersionRegex),
		regexp.MustCompile(exp),
	}

	for _, e := range exps {
		if !e.MatchString(p) {
			continue
		}

		matches := reSubMatchMap(e, p)
		gs.Host = matches["host"]
		gs.User = matches["user"]
		gs.Repo = matches["repo"]

		if sd, ok := matches["subdir"]; ok {
			gs.Subdir = sd
		}

		return gs, matches["version"]
	}
	return gs, ""
}

func reMatch(exp string, str string) bool {
	return regexp.MustCompile(exp).MatchString(str)
}

func reSubMatchMap(r *regexp.Regexp, str string) map[string]string {
	match := r.FindStringSubmatch(str)
	subMatchMap := make(map[string]string)
	for i, name := range r.SubexpNames() {
		if i != 0 {
			subMatchMap[name] = match[i]
		}
	}

	return subMatchMap
}
