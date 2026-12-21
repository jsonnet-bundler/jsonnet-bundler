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
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Dependency names come from the jsonnetfiles of other packages, so every
// change below the vendor directory goes through an os.Root opened on it: it
// refuses names that leave the directory, also through symlinks shipped by a
// package.

// unsafePathError is returned for names that are not strictly below the
// directory they are used in.
type unsafePathError struct {
	name string
}

func (e *unsafePathError) Error() string {
	return fmt.Sprintf("refusing path %q: it is not located below the target directory", e.name)
}

// checkName returns an error unless name is a relative path strictly below
// the directory it is used in. os.Root accepts "." (the root itself), which
// must never be removed or replaced.
func checkName(name string) error {
	if !filepath.IsLocal(name) || filepath.Clean(name) == "." {
		return &unsafePathError{name: name}
	}
	return nil
}

func withRoot(dir string, f func(*os.Root) error) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	return f(root)
}

// removeBelow removes dir/name and anything it contains.
func removeBelow(dir, name string) error {
	if err := checkName(name); err != nil {
		return err
	}
	return withRoot(dir, func(r *os.Root) error {
		return r.RemoveAll(name)
	})
}

// moveInto moves a package downloaded to tmpDir, which must be below dir, to
// dir/name, replacing what is there. If subdir is set, only that directory of
// the download is moved.
func moveInto(dir, tmpDir, subdir, name string) error {
	if err := checkName(name); err != nil {
		return err
	}

	src, err := filepath.Rel(dir, tmpDir)
	if err != nil {
		return err
	}
	if err := checkName(src); err != nil {
		return err
	}

	if subdir = strings.Trim(subdir, "/"); subdir != "" {
		if err := checkName(subdir); err != nil {
			return err
		}
		// the download must not lead outside of itself
		err := withRoot(tmpDir, func(r *os.Root) error {
			fi, err := r.Lstat(subdir)
			if err != nil {
				return err
			}
			if fi.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("refusing subdir %q: it is a symlink", subdir)
			}
			return nil
		})
		if err != nil {
			return err
		}
		src = filepath.Join(src, subdir)
	}

	return withRoot(dir, func(r *os.Root) error {
		if parent := filepath.Dir(name); parent != "." {
			if err := r.MkdirAll(parent, os.ModePerm); err != nil {
				return fmt.Errorf("failed to create parent path: %w", err)
			}
		}
		if err := r.RemoveAll(name); err != nil {
			return fmt.Errorf("failed to clean previous destination path: %w", err)
		}
		if err := r.Rename(src, name); err != nil {
			return fmt.Errorf("failed to move package: %w", err)
		}
		return nil
	})
}
