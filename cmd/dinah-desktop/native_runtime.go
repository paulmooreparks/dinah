package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"studio/internal/statefile"
)

const nativeRuntimeLimit = 2048

type nativeRuntimeRecord struct {
	Version       int                 `json:"version"`
	Identity      string              `json:"identity"`
	Native        nativeSessionRecord `json:"native,omitempty"`
	Attempt       string              `json:"attempt,omitempty"`
	RecoveryKey   string              `json:"recoveryKey,omitempty"`
	RecoveryOwner string              `json:"recoveryOwner,omitempty"`
}

func nativeRuntimePath(kind, id string) string {
	sum := sha256.Sum256([]byte(id))
	return filepath.Join(configDir(), "native-runtime", kind+"-"+hex.EncodeToString(sum[:])+".json")
}

// The runtime mutex joins record writes and permanent deletion. It is never
// acquired while holding App.mu, and no record I/O runs under App.mu.
func readNativeRuntime(kind, id string) (nativeRuntimeRecord, bool, error) {
	path := nativeRuntimePath(kind, id)
	for _, name := range []string{path, path + ".pending"} {
		info, err := os.Lstat(name)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nativeRuntimeRecord{}, false, err
		}
		limit := int64(nativeRuntimeLimit)
		if name != path {
			limit = 4 * nativeRuntimeLimit
		}
		if !info.Mode().IsRegular() || info.Size() > limit {
			return nativeRuntimeRecord{}, false, errors.New("native recovery record exceeds its bound or is not a regular file")
		}
	}
	data, err := statefile.Read(path)
	if errors.Is(err, os.ErrNotExist) {
		return nativeRuntimeRecord{}, false, nil
	}
	if err != nil {
		return nativeRuntimeRecord{}, false, err
	}
	var record nativeRuntimeRecord
	if len(data) > nativeRuntimeLimit {
		return record, false, errors.New("native recovery record exceeds its bound")
	}
	if err = json.Unmarshal(data, &record); err != nil {
		return record, false, err
	}
	if record.Version != 1 || record.Identity != id {
		return record, false, errors.New("native recovery record identity or version is invalid")
	}
	return record, true, nil
}

func writeNativeRuntime(kind, id string, record nativeRuntimeRecord) error {
	if folderClosed() {
		return errFolderClosed
	}
	if len(id) == 0 || len(id) > 512 || len(record.Attempt) > 512 {
		return errors.New("native recovery identity exceeds its bound")
	}
	record.Version, record.Identity = 1, id
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}
	if len(data) > nativeRuntimeLimit {
		return errors.New("native recovery record exceeds its bound")
	}
	path := nativeRuntimePath(kind, id)
	if err = statefile.Directory(filepath.Dir(path)); err != nil {
		return err
	}
	return statefile.Write(path, data)
}

func (a *App) nativeRemoved(id string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, removed := a.settings.RemovedChats[id]
	return removed
}

func (a *App) nativeRecord(id string) (nativeSessionRecord, error) {
	a.nativeRuntimeMu.Lock()
	defer a.nativeRuntimeMu.Unlock()
	record, exists, err := readNativeRuntime("session", id)
	if err != nil {
		return nativeSessionRecord{}, err
	}
	if exists {
		return record.Native, nil
	}
	a.mu.Lock()
	legacy := a.settings.NativeSessions[id]
	a.mu.Unlock()
	return legacy, nil
}

func (a *App) changeNativeRecord(id string, completion bool, change func(*nativeSessionRecord)) error {
	a.nativeRuntimeMu.Lock()
	defer a.nativeRuntimeMu.Unlock()
	if a.nativeRemoved(id) {
		if completion {
			return nil
		}
		return errors.New("the chat has been removed")
	}
	record, exists, err := readNativeRuntime("session", id)
	if err != nil {
		return err
	}
	if !exists {
		a.mu.Lock()
		record.Native = a.settings.NativeSessions[id]
		a.mu.Unlock()
	}
	change(&record.Native)
	return writeNativeRuntime("session", id, record)
}

// changeNativeAttempt serializes the stable recipient fence across replacement
// sessions. A release is conditional on the attempt it owns.
func (a *App) changeNativeAttempt(key, id string, reserve bool, refusal error) error {
	a.nativeRuntimeMu.Lock()
	defer a.nativeRuntimeMu.Unlock()
	if a.nativeRemoved(id) {
		if !reserve {
			return nil
		}
		return errors.New("the chat has been removed")
	}
	record, exists, err := readNativeRuntime("recipient", key)
	if err != nil {
		return err
	}
	if !exists {
		a.mu.Lock()
		record.Attempt = a.settings.NativeRecoveryAttempts[key]
		a.mu.Unlock()
	}
	if reserve {
		if record.Attempt != "" {
			return refusal
		}
		record.Attempt = id
	} else {
		if record.Attempt != id {
			return nil
		}
		record.Attempt = ""
	}
	return writeNativeRuntime("recipient", key, record)
}

func (a *App) eraseNativeRuntime(ids []string, keys []string) error {
	a.nativeRuntimeMu.Lock()
	defer a.nativeRuntimeMu.Unlock()
	for kind, identities := range map[string][]string{"session": ids, "recipient": keys} {
		for _, id := range identities {
			path := nativeRuntimePath(kind, id)
			// The persisted removal tombstone prevents a late completion from
			// recreating these records after this mutex is released.
			for _, name := range []string{path + ".pending", path} {
				if err := os.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
					return fmt.Errorf("remove native recovery state: %w", err)
				}
			}
		}
	}
	return nil
}

func (a *App) beginNativePrompt(s *Session) error {
	key := a.nativeRecoveryKey(s.ID())
	a.nativeRuntimeMu.Lock()
	defer a.nativeRuntimeMu.Unlock()
	if a.nativeRemoved(s.ID()) {
		return errors.New("the chat has been removed")
	}
	record, exists, err := readNativeRuntime("session", s.ID())
	if err != nil {
		return err
	}
	fence, found, err := readNativeRuntime("recipient", key)
	if err != nil {
		return err
	}
	a.mu.Lock()
	if !exists {
		record.Native = a.settings.NativeSessions[s.ID()]
	}
	if !found {
		fence.Attempt = a.settings.NativeRecoveryAttempts[key]
	}
	a.mu.Unlock()
	record.Native.Provider, record.Native.Prompted, record.Native.LastFailed = s.Provider(), true, true
	record.RecoveryKey, record.RecoveryOwner = key, fence.Attempt
	return writeNativeRuntime("session", s.ID(), record)
}

func (a *App) finishNativePrompt(s *Session, promptErr error) error {
	a.nativeRuntimeMu.Lock()
	defer a.nativeRuntimeMu.Unlock()
	if a.nativeRemoved(s.ID()) {
		return nil
	}
	record, exists, err := readNativeRuntime("session", s.ID())
	if err != nil {
		return err
	}
	if !exists {
		return errors.New("native prompt completion has no durable start marker")
	}
	record.Native.LastFailed = promptErr != nil
	if promptErr == nil {
		record.Native.Succeeded = true
	}
	if err = writeNativeRuntime("session", s.ID(), record); err != nil {
		return err
	}
	if promptErr != nil || record.RecoveryOwner == "" {
		return nil
	}
	fence, found, err := readNativeRuntime("recipient", record.RecoveryKey)
	if err != nil {
		return err
	}
	if !found {
		a.mu.Lock()
		fence.Attempt = a.settings.NativeRecoveryAttempts[record.RecoveryKey]
		a.mu.Unlock()
	}
	if fence.Attempt != record.RecoveryOwner {
		return nil
	}
	fence.Attempt = ""
	return writeNativeRuntime("recipient", record.RecoveryKey, fence)
}
