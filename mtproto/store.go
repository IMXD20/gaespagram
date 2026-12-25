package mtproto

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

const authStateSize = 288

var authMagic = [8]byte{'G', 'A', 'E', 'M', 'T', 'P', '0', '1'}

// SaveAuthState atomically replaces path with the authorization state. The file
// contains the authorization key in plaintext and must be kept private.
func SaveAuthState(path string, state AuthState) error {
	if state.DC < 1 || state.DC > 1000 || state.Key == ([256]byte{}) {
		return errors.New("mtproto: invalid authorization state")
	}
	var data [authStateSize]byte
	copy(data[:8], authMagic[:])
	binary.LittleEndian.PutUint32(data[8:12], uint32(state.DC))
	if state.Test {
		data[12] = 1
	}
	binary.LittleEndian.PutUint64(data[16:24], uint64(state.Salt))
	binary.LittleEndian.PutUint64(data[24:32], uint64(state.TimeOffset))
	copy(data[32:], state.Key[:])
	dir := filepath.Dir(path)
	file, err := os.CreateTemp(dir, ".gaespagram-auth-*")
	if err != nil {
		return err
	}
	temp := file.Name()
	defer os.Remove(temp)
	if err = writeAll(file, data[:]); err != nil {
		file.Close()
		return err
	}
	if err = file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err = file.Close(); err != nil {
		return err
	}
	if err = os.Rename(temp, path); err != nil {
		return fmt.Errorf("mtproto: save auth state: %w", err)
	}
	return nil
}

// LoadAuthState reads a state saved by SaveAuthState.
func LoadAuthState(path string) (AuthState, error) {
	var state AuthState
	file, err := os.Open(path)
	if err != nil {
		return state, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, authStateSize+1))
	if err != nil {
		return state, err
	}
	if len(data) != authStateSize || string(data[:8]) != string(authMagic[:]) || data[12] > 1 || data[13] != 0 || data[14] != 0 || data[15] != 0 {
		return state, errors.New("mtproto: invalid authorization state file")
	}
	state.DC = int(binary.LittleEndian.Uint32(data[8:12]))
	state.Test = data[12] == 1
	state.Salt = int64(binary.LittleEndian.Uint64(data[16:24]))
	state.TimeOffset = time.Duration(int64(binary.LittleEndian.Uint64(data[24:32])))
	copy(state.Key[:], data[32:])
	if state.DC < 1 || state.DC > 1000 || state.Key == ([256]byte{}) {
		return AuthState{}, errors.New("mtproto: invalid authorization state file")
	}
	return state, nil
}
