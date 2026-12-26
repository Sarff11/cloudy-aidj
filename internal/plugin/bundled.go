package plugin

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
)

// Bundled is a release of a plugin that the app carries: its zip and
// Cloudy's signature on it. It installs without the network, and updates from
// Repo as one downloaded there does.
type Bundled struct {
	Repo     string
	Zip, Sig []byte
}

// Open is Fetch of the release bundled.
func (b Bundled) Open(dir string) (*Pending, error) {
	return pending(dir, func(tmp string) (*Pending, error) {
		archive := filepath.Join(tmp, "archive.zip")
		if err := os.WriteFile(archive, b.Zip, 0o600); err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(tmp, "cloudy.sig"), b.Sig, 0o600); err != nil {
			return nil, err
		}
		if !validSignature(tmp) {
			return nil, errors.New("the plugin's signature could not be checked")
		}
		unpacked := filepath.Join(tmp, "unpacked")
		if err := unzip(archive, unpacked); err != nil {
			return nil, err
		}
		return checked(unpacked, tmp, b.Repo, &Pending{Release: Release{Repo: b.Repo}, Official: true})
	})
}

// Settle installs the plugin in the plugins' folder dir before they load: in
// place of an earlier version of it from Repo, or, with add, where there is
// none. The same version, a later one and one from elsewhere stay.
func (b Bundled) Settle(dir string, add bool) error {
	m, err := b.manifest()
	if err != nil {
		return err
	}
	target := filepath.Join(dir, m.ID)
	if _, err := os.Stat(target); err == nil {
		var was Origin
		readJSON(filepath.Join(target, originFile), &was)
		// IsNewer takes any version it can't order for an earlier one.
		_, ordered := versionNumbers(was.Version)
		if was.Repo != b.Repo || !ordered || !IsNewer(m.Version, was.Version) {
			return nil
		}
	} else if !os.IsNotExist(err) {
		return err
	} else if !add {
		return nil
	}
	p, err := b.Open(dir)
	if err != nil {
		return err
	}
	return p.Install(dir)
}

func (b Bundled) manifest() (m Manifest, err error) {
	z, err := zip.NewReader(bytes.NewReader(b.Zip), int64(len(b.Zip)))
	if err != nil {
		return m, err
	}
	root, err := pluginRoot(z)
	if err != nil {
		return m, err
	}
	raw, err := fs.ReadFile(z, path.Join(root, "plugin.json"))
	if err != nil {
		return m, err
	}
	return m, json.Unmarshal(raw, &m)
}
