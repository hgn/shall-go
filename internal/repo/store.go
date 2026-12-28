package repo

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/hgn/shall-go/internal/gitx"
)

// DirEntry describes a file or directory in a FileStore.
type DirEntry struct {
	Name  string
	IsDir bool
	Size  int64
}

// FileStore abstracts reading Shall files from either the working tree or a Git commit.
type FileStore interface {
	ReadFile(relPath string) ([]byte, error)
	ListDir(relPath string) ([]DirEntry, error)
	StatSize(relPath string) (int64, error)
	Exists(relPath string) bool
}

// FSStore reads from a working-tree directory.
type FSStore struct {
	Root string
}

func (s *FSStore) ReadFile(relPath string) ([]byte, error) {
	return os.ReadFile(filepath.Join(s.Root, filepath.FromSlash(relPath)))
}

func (s *FSStore) ListDir(relPath string) ([]DirEntry, error) {
	p := s.Root
	if relPath != "" && relPath != "." {
		p = filepath.Join(s.Root, filepath.FromSlash(relPath))
	}
	entries, err := os.ReadDir(p)
	if err != nil {
		return nil, err
	}
	out := make([]DirEntry, 0, len(entries))
	for _, e := range entries {
		var sz int64
		if !e.IsDir() {
			if info, err := e.Info(); err == nil {
				sz = info.Size()
			}
		}
		out = append(out, DirEntry{
			Name:  e.Name(),
			IsDir: e.IsDir(),
			Size:  sz,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (s *FSStore) StatSize(relPath string) (int64, error) {
	info, err := os.Stat(filepath.Join(s.Root, filepath.FromSlash(relPath)))
	if err != nil {
		return 0, err
	}
	if info.IsDir() {
		return 0, errors.New("is a directory")
	}
	return info.Size(), nil
}

func (s *FSStore) Exists(relPath string) bool {
	_, err := os.Stat(filepath.Join(s.Root, filepath.FromSlash(relPath)))
	return err == nil
}

// GitTreeStore reads files directly from a Git commit without checking it out.
// Uses --no-replace-objects so history checks ignore Git replacement objects (wrgjvpmpjmmjthtw:b7ad2c99d7a9ebc4cb59e625dce1dc92d727ce88e4411264eddc5073c9c56903).
type GitTreeStore struct {
	GitDir      string
	Commit      string
	files       map[string]gitBlobInfo
	dirs        map[string][]DirEntry
	blobs       map[string][]byte
	blobsLoaded bool
	loaded      bool
}

type gitBlobInfo struct {
	oid  string
	size int64
}

func NewGitTreeStore(gitDir, commit string) (*GitTreeStore, error) {
	s := &GitTreeStore{
		GitDir: gitDir,
		Commit: commit,
		files:  make(map[string]gitBlobInfo),
		dirs:   make(map[string][]DirEntry),
	}
	if err := s.loadTree(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *GitTreeStore) loadTree() error {
	if s.loaded {
		return nil
	}
	out, err := gitx.RunBytes(s.GitDir, nil, "--no-replace-objects", "ls-tree", "-r", "-l", "-z", s.Commit)
	if err != nil {
		return err
	}
	dirMap := make(map[string]map[string]DirEntry)
	addDirEntry := func(parent string, de DirEntry) {
		if dirMap[parent] == nil {
			dirMap[parent] = make(map[string]DirEntry)
		}
		dirMap[parent][de.Name] = de
	}
	records := bytes.Split(out, []byte{0})
	for _, rec := range records {
		if len(rec) == 0 {
			continue
		}
		tab := bytes.IndexByte(rec, '\t')
		if tab < 0 {
			continue
		}
		meta := strings.Fields(string(rec[:tab]))
		if len(meta) < 4 {
			continue
		}
		if meta[1] != "blob" {
			continue
		}
		oid := meta[2]
		sz, err := strconv.ParseInt(meta[3], 10, 64)
		if err != nil {
			continue
		}
		relPath := string(rec[tab+1:])
		s.files[relPath] = gitBlobInfo{oid: oid, size: sz}

		// Populate directory hierarchy
		parts := strings.Split(relPath, "/")
		for i := 0; i < len(parts); i++ {
			parent := strings.Join(parts[:i], "/")
			name := parts[i]
			if i == len(parts)-1 {
				addDirEntry(parent, DirEntry{Name: name, IsDir: false, Size: sz})
			} else {
				addDirEntry(parent, DirEntry{Name: name, IsDir: true})
			}
		}
	}
	for dir, m := range dirMap {
		list := make([]DirEntry, 0, len(m))
		for _, de := range m {
			list = append(list, de)
		}
		sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
		s.dirs[dir] = list
	}
	s.loaded = true
	return nil
}

func (s *GitTreeStore) preloadBlobs() {
	if s.blobsLoaded {
		return
	}
	s.blobsLoaded = true
	if len(s.files) == 0 || len(s.files) > 200 {
		return
	}
	const maxPreloadSize = 256 * 1024
	oids := make([]string, 0, len(s.files))
	seen := make(map[string]bool, len(s.files))
	for _, info := range s.files {
		if info.size <= maxPreloadSize && !seen[info.oid] {
			seen[info.oid] = true
			oids = append(oids, info.oid)
		}
	}
	if len(oids) == 0 {
		return
	}
	br, err := gitx.NewBatchReader(s.GitDir, s.Commit)
	if err != nil {
		return
	}
	defer br.Close()
	s.blobs = make(map[string][]byte, len(oids))
	for _, oid := range oids {
		if _, _, data, rerr := br.ReadObject(oid); rerr == nil {
			s.blobs[oid] = data
		}
	}
}

func (s *GitTreeStore) ReadFile(relPath string) ([]byte, error) {
	relPath = strings.TrimPrefix(path.Clean("/"+relPath), "/")
	info, ok := s.files[relPath]
	if !ok {
		return nil, os.ErrNotExist
	}
	if !s.blobsLoaded {
		s.preloadBlobs()
	}
	if data, ok := s.blobs[info.oid]; ok {
		return data, nil
	}
	return gitx.RunBytes(s.GitDir, nil, "--no-replace-objects", "cat-file", "blob", info.oid)
}

func (s *GitTreeStore) ListDir(relPath string) ([]DirEntry, error) {
	relPath = strings.Trim(relPath, "/")
	if relPath == "." {
		relPath = ""
	}
	entries, ok := s.dirs[relPath]
	if !ok {
		return nil, os.ErrNotExist
	}
	return entries, nil
}

func (s *GitTreeStore) StatSize(relPath string) (int64, error) {
	relPath = strings.TrimPrefix(path.Clean("/"+relPath), "/")
	info, ok := s.files[relPath]
	if !ok {
		return 0, os.ErrNotExist
	}
	return info.size, nil
}

func (s *GitTreeStore) Exists(relPath string) bool {
	relPath = strings.TrimPrefix(path.Clean("/"+relPath), "/")
	if _, ok := s.files[relPath]; ok {
		return true
	}
	if _, ok := s.dirs[relPath]; ok {
		return true
	}
	return false
}

// HasFileInCommit is a fast check for whether a file exists in a commit.
func HasFileInCommit(gitDir, commit, relPath string) bool {
	_, err := gitx.Run(gitDir, nil, "--no-replace-objects", "cat-file", "-e", fmt.Sprintf("%s:%s", commit, relPath))
	return err == nil
}
