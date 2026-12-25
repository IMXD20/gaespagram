package telegram

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
)

const maxUpdateStateBytes = 8 << 20

// SaveUpdateState atomically replaces path with an update checkpoint. Call it
// after the application has processed the corresponding UpdateEvent.
func SaveUpdateState(path string, state UpdateState) error {
	if err := validateUpdateState(state); err != nil {
		return err
	}
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	if len(data) > maxUpdateStateBytes {
		return errors.New("telegram: update checkpoint too large")
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".gaespagram-updates-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if _, err = io.Copy(f, bytes.NewReader(data)); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// LoadUpdateState reads a checkpoint saved by SaveUpdateState.
func LoadUpdateState(path string) (UpdateState, error) {
	var state UpdateState
	f, err := os.Open(path)
	if err != nil {
		return state, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxUpdateStateBytes+1))
	if err != nil {
		return state, err
	}
	if len(data) > maxUpdateStateBytes {
		return state, errors.New("telegram: update checkpoint too large")
	}
	if err = json.Unmarshal(data, &state); err != nil {
		return UpdateState{}, err
	}
	if err = validateUpdateState(state); err != nil {
		return UpdateState{}, err
	}
	if state.Channels == nil {
		state.Channels = make(map[int64]ChannelState)
	}
	return state, nil
}
func validateUpdateState(state UpdateState) error {
	if state.Pts < 0 || state.Qts < 0 || state.Date <= 0 || state.Seq < 0 {
		return errors.New("telegram: invalid update checkpoint")
	}
	for id, ch := range state.Channels {
		if id <= 0 || (ch.HasPts && ch.Pts < 0) {
			return errors.New("telegram: invalid channel checkpoint")
		}
	}
	return nil
}
