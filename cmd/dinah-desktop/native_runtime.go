package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"studio/internal/foundation"
	"studio/internal/statefile"
)

const nativeRuntimeLimit = 2048

type nativeRuntimeRecord struct {
	Version       int                 `json:"version"`
	Identity      string              `json:"identity"`
	Native        nativeSessionRecord `json:"native,omitempty"`
	AttemptToken  string              `json:"attemptToken,omitempty"`
	Attempt       string              `json:"attempt,omitempty"`
	RecoveryKey   string              `json:"recoveryKey,omitempty"`
	RecoveryOwner string              `json:"recoveryOwner,omitempty"`
}

func nativeRuntimePath(kind, id string) string {
	sum := sha256.Sum256([]byte(id))
	return filepath.Join(configDir(), "native-runtime", kind+"-"+hex.EncodeToString(sum[:])+".json")
}

func readNativeRuntime(file *statefile.File, id string) (nativeRuntimeRecord, bool, error) {
	path := file.Path()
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
	data, err := file.Read()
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

func writeNativeRuntime(file *statefile.File, id string, record nativeRuntimeRecord) error {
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
	path := file.Path()
	if err = statefile.Directory(filepath.Dir(path)); err != nil {
		return err
	}
	return file.Write(data)
}

func (a *App) nativeRemoved(id string) bool {
	if a.foundation != nil {
		return a.removedChat(id)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	_, removed := a.settings.RemovedChats[id]
	return removed
}

func (a *App) nativeRecord(id string) (nativeSessionRecord, error) {
	lease, err := a.nativeRuntime.acquire(context.Background(), nativeRuntimeKey{"session", id})
	if err != nil {
		return nativeSessionRecord{}, err
	}
	defer lease.release()
	record, exists, err := readNativeRuntime(lease.file("session", id), id)
	if err != nil {
		return nativeSessionRecord{}, err
	}
	if exists {
		return record.Native, nil
	}
	a.mu.Lock()
	legacy := nativeSessionRecord{}
	if a.foundation == nil {
		legacy = a.settings.NativeSessions[id]
	}
	a.mu.Unlock()
	return legacy, nil
}

func (a *App) changeNativeRecord(id string, completion bool, change func(*nativeSessionRecord)) error {
	lease, err := a.nativeRuntime.acquire(context.Background(), nativeRuntimeKey{"session", id})
	if err != nil {
		return err
	}
	defer lease.release()
	if a.nativeRemoved(id) {
		if completion {
			return nil
		}
		return errors.New("the chat has been removed")
	}
	record, exists, err := readNativeRuntime(lease.file("session", id), id)
	if err != nil {
		return err
	}
	if !exists && a.foundation == nil {
		a.mu.Lock()
		record.Native = a.settings.NativeSessions[id]
		a.mu.Unlock()
	}
	change(&record.Native)
	return writeNativeRuntime(lease.file("session", id), id, record)
}

// reserveNativeAttempt assigns a fresh owner even when the same physical
// source retries later. A stale completion cannot release that newer claim.
func (a *App) reserveNativeAttempt(key, id string, refusal error) (string, error) {
	lease, err := a.nativeRuntime.acquire(context.Background(), nativeRuntimeKey{"recipient", key})
	if err != nil {
		return "", err
	}
	defer lease.release()
	if a.nativeRemoved(id) {
		return "", errors.New("the chat has been removed")
	}
	record, err := a.loadNativeAttempt(lease.file("recipient", key), key)
	if err != nil {
		return "", err
	}
	if record.Attempt != "" {
		return "", refusal
	}
	record.Attempt, record.AttemptToken = id, rand.Text()
	if err = writeNativeRuntime(lease.file("recipient", key), key, record); err != nil {
		return "", err
	}
	return record.AttemptToken, nil
}
func (a *App) releaseNativeAttempt(key, id, token string) error {
	lease, err := a.nativeRuntime.acquire(context.Background(), nativeRuntimeKey{"recipient", key})
	if err != nil {
		return err
	}
	defer lease.release()
	if a.nativeRemoved(id) {
		return nil
	}
	record, err := a.loadNativeAttempt(lease.file("recipient", key), key)
	if err != nil {
		return err
	}
	if token == "" || record.Attempt != id || record.AttemptToken != token {
		return nil
	}
	record.Attempt, record.AttemptToken = "", ""
	return writeNativeRuntime(lease.file("recipient", key), key, record)
}
func (a *App) loadNativeAttempt(file *statefile.File, key string) (nativeRuntimeRecord, error) {
	record, exists, err := readNativeRuntime(file, key)
	if err != nil {
		return record, err
	}
	if !exists && a.foundation == nil {
		a.mu.Lock()
		record.Attempt = a.settings.NativeRecoveryAttempts[key]
		a.mu.Unlock()
	}
	return record, nil
}
func nativeAttemptOwner(record nativeRuntimeRecord) string {
	if record.AttemptToken != "" {
		return record.AttemptToken
	}
	return record.Attempt
}

func (a *App) eraseNativeRuntime(ids []string, keys []string) error {
	for _, id := range ids {
		lease, err := a.nativeRuntime.acquire(context.Background(), nativeRuntimeKey{"session", id})
		if err != nil {
			return err
		}
		record, found, readErr := readNativeRuntime(lease.file("session", id), id)
		if readErr == nil && found && record.RecoveryKey != "" {
			keys = append(keys, record.RecoveryKey)
		}
		err = eraseNativeRuntimeFile(lease.file("session", id))
		lease.release()
		if err != nil {
			return err
		}
	}
	for _, key := range keys {
		lease, err := a.nativeRuntime.acquire(context.Background(), nativeRuntimeKey{"recipient", key})
		if err != nil {
			return err
		}
		err = eraseNativeRuntimeFile(lease.file("recipient", key))
		lease.release()
		if err != nil {
			return err
		}
	}
	return nil
}
func eraseNativeRuntimeFile(file *statefile.File) error {
	for _, name := range []string{file.Path() + ".pending", file.Path()} {
		if err := os.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove native recovery state: %w", err)
		}
	}
	return nil
}

func (a *App) beginNativePrompt(ctx context.Context, s *Session) error {
	if a.foundation != nil {
		if err := a.foundationDeletionAllowed(s.ID()); err != nil {
			return err
		}
		session, generation := s.ProviderRunAttachment()
		chat, err := a.foundation.Chat(ctx, s.ID())
		if err != nil {
			return err
		}
		if a.session(s.ID()) != s || !s.Open() || chat.ActiveSessionID != session || chat.Generation != generation {
			return foundation.ErrSwitchChanged
		}
		p, err := a.foundation.Session(ctx, session)
		if err != nil {
			return err
		}
		if p.ChatID != s.ID() || p.NativeID != s.NativeID() || p.Provider != s.Provider() {
			return foundation.ErrSwitchChanged
		}
		return ctx.Err()
	}
	key := a.nativeRecoveryKey(s.ID())
	lease, err := a.nativeRuntime.acquire(ctx, nativeRuntimeKey{"session", s.ID()}, nativeRuntimeKey{"recipient", key})
	if err != nil {
		return err
	}
	defer lease.release()
	if a.nativeRemoved(s.ID()) {
		return errors.New("the chat has been removed")
	}
	record, exists, err := readNativeRuntime(lease.file("session", s.ID()), s.ID())
	if err != nil {
		return err
	}
	fence, found, err := readNativeRuntime(lease.file("recipient", key), key)
	if err != nil {
		return err
	}
	a.mu.Lock()
	if !exists && a.foundation == nil {
		record.Native = a.settings.NativeSessions[s.ID()]
	}
	if !found && a.foundation == nil {
		fence.Attempt = a.settings.NativeRecoveryAttempts[key]
	}
	a.mu.Unlock()
	record.Native.Provider, record.Native.Prompted, record.Native.LastFailed = s.Provider(), true, true
	record.RecoveryKey, record.RecoveryOwner = key, nativeAttemptOwner(fence)
	if err := writeNativeRuntime(lease.file("session", s.ID()), s.ID(), record); err != nil {
		return err
	}
	return ctx.Err()
}

func (a *App) finishNativePrompt(s *Session, promptErr error) error {
	if a.foundation != nil {
		return nil
	}
	lease, err := a.nativeRuntime.acquire(context.Background(), nativeRuntimeKey{"session", s.ID()})
	if err != nil {
		return err
	}
	defer func() {
		if lease != nil {
			lease.release()
		}
	}()
	if a.nativeRemoved(s.ID()) {
		return nil
	}
	record, exists, err := readNativeRuntime(lease.file("session", s.ID()), s.ID())
	if err != nil {
		return err
	}
	if !exists {
		return errors.New("native prompt completion has no durable start marker")
	}
	key := record.RecoveryKey
	lease.release()
	lease = nil
	pair, err := a.nativeRuntime.acquire(context.Background(), nativeRuntimeKey{"session", s.ID()}, nativeRuntimeKey{"recipient", key})
	if err != nil {
		return err
	}
	defer pair.release()
	if a.nativeRemoved(s.ID()) {
		return nil
	}
	current, found, err := readNativeRuntime(pair.file("session", s.ID()), s.ID())
	if err != nil {
		return err
	}
	if !found || current.RecoveryKey != key {
		return errors.New("native prompt recovery ownership changed before completion")
	}
	record = current
	record.Native.LastFailed = promptErr != nil
	if promptErr == nil {
		record.Native.Succeeded = true
	}
	if err = writeNativeRuntime(pair.file("session", s.ID()), s.ID(), record); err != nil {
		return err
	}
	if promptErr != nil || record.RecoveryOwner == "" {
		return nil
	}
	fence, found, err := readNativeRuntime(pair.file("recipient", record.RecoveryKey), record.RecoveryKey)
	if err != nil {
		return err
	}
	if !found && a.foundation == nil {
		a.mu.Lock()
		fence.Attempt = a.settings.NativeRecoveryAttempts[record.RecoveryKey]
		a.mu.Unlock()
	}
	if nativeAttemptOwner(fence) != record.RecoveryOwner {
		return nil
	}
	fence.Attempt, fence.AttemptToken = "", ""
	return writeNativeRuntime(pair.file("recipient", record.RecoveryKey), record.RecoveryKey, fence)
}
