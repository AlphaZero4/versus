package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"

	"versus/internal/model"
)

// record is one line of the votes file. The file is only ever added to, so a
// crash cannot damage earlier votes.
type record struct {
	Vote *model.Vote `json:"vote"`
}

// openVotes replays the saved votes, then keeps the file open for new ones.
func (s *Store) openVotes(path string) error {
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	s.replayAll(data, path)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	if len(data) > 0 && data[len(data)-1] != '\n' { // stopped while writing: keep the next vote off that line
		if _, err := f.Write([]byte("\n")); err != nil {
			return err
		}
	}
	s.votesFile, s.save = f, s.appendLine
	return nil
}

// replayAll counts saved votes again, one JSON record a line.
func (s *Store) replayAll(data []byte, from string) {
	for i, line := range bytes.Split(data, []byte("\n")) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var rec record
		if err := json.Unmarshal(line, &rec); err != nil || !s.replay(rec.Vote) {
			log.Printf("votes: skipping line %d of %s: damaged, or its question is gone", i+1, from)
		}
	}
}

func (s *Store) replay(v *model.Vote) bool {
	if v == nil || v.Stake < 1 || v.Stake > maxStake {
		return false
	}
	ms := s.markets[v.MarketID]
	if ms == nil {
		return false
	}
	idx := outcomeIndex(ms.m, v.OutcomeID)
	if idx < 0 {
		return false
	}
	s.count(ms, idx, *v)
	return true
}

// saveVote keeps a vote. The caller holds the write lock.
func (s *Store) saveVote(v model.Vote) error {
	if s.save == nil {
		return nil
	}
	line, err := json.Marshal(record{&v})
	if err != nil {
		return err
	}
	return s.save(append(line, '\n'))
}

// appendLine writes a line to the votes file and waits until it is on disk.
func (s *Store) appendLine(line []byte) error {
	info, err := s.votesFile.Stat()
	if err != nil {
		return err
	}
	if _, err = s.votesFile.Write(line); err == nil {
		err = s.votesFile.Sync()
	}
	if err != nil {
		s.votesFile.Truncate(info.Size()) // half a line would spoil the next vote too
	}
	return err
}
