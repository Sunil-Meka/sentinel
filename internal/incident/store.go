package incident

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"sentinel/internal/lab"
)

// The only persisted injection data is in the controller's private envelope.
// API responses and inference requests only see the public Run or its evidence.
type checkpoint struct {
	Schema int
	Config lab.Config
	Run    *Run
}

var validID = regexp.MustCompile(`^INC-[0-9A-F]{10}$`)

type store struct{ dir string }

func (s store) save(path string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(s.dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(s.dir, ".write-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Rename(f.Name(), filepath.Join(s.dir, path)); err != nil {
		return err
	}
	if dir, e := os.Open(s.dir); e == nil {
		_ = dir.Sync()
		_ = dir.Close()
	}
	return nil
}

func (s store) load() (checkpoint, error) {
	var c checkpoint
	b, err := os.ReadFile(filepath.Join(s.dir, "active.json"))
	if errors.Is(err, os.ErrNotExist) {
		return checkpoint{Schema: 1}, nil
	}
	if err != nil {
		return c, err
	}
	if err = json.Unmarshal(b, &c); err != nil {
		return c, err
	}
	if c.Schema != 1 || (c.Run != nil && (!validID.MatchString(c.Run.ID) || !c.Run.Stage.valid())) {
		return c, errors.New("unsupported or invalid checkpoint")
	}
	return c, nil
}

func (s store) report(id string) (*Run, error) {
	a, err := s.archive(id)
	if err != nil {
		return nil, err
	}
	return a.Run, nil
}

func (s store) archive(id string) (*archivedRun, error) {
	if !validID.MatchString(id) {
		return nil, os.ErrNotExist
	}
	b, err := os.ReadFile(filepath.Join(s.dir, id+".json"))
	if err != nil {
		return nil, err
	}
	var r archivedRun
	if err = json.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("read report: %w", err)
	}
	if r.Run == nil || r.ID != id || !r.Terminal() {
		return nil, errors.New("invalid archived incident")
	}
	return &r, nil
}

func (s store) recent(current *Run) ([]Record, error) {
	all := []Record{}
	if current != nil && current.Terminal() {
		all = append(all, current.Record())
	}
	files, err := os.ReadDir(s.dir)
	if errors.Is(err, os.ErrNotExist) {
		return all, nil
	}
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		id := strings.TrimSuffix(file.Name(), ".json")
		if !validID.MatchString(id) || file.IsDir() || current != nil && current.ID == id {
			continue
		}
		r, err := s.report(id)
		if err != nil {
			return nil, err
		}
		all = append(all, r.Record())
	}
	slices.SortFunc(all, func(a, b Record) int { return b.Started.Compare(a.Started) })
	return all[:min(100, len(all))], nil
}
