package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"

	"agent-nexus-cli/internal/integrations"
)

// The namespace already scopes wake IDs to a workspace and actor. Shard
// their digests so replay reads only one small, private set.
func terminalShard(dir, prefix string) (string, map[string]bool, error) {
	path := filepath.Join(dir, "runtime-terminal", prefix)
	set := map[string]bool{}
	raw, err := integrations.PrivateRead(path)
	if os.IsNotExist(err) {
		return path, set, nil
	}
	if err == nil {
		err = json.Unmarshal(raw, &set)
	}
	if set == nil {
		return "", nil, integrations.ErrIdentityChanged
	}
	return path, set, err
}

func runtimeAcknowledged(dir, wake string) (bool, error) {
	key := integrations.Digest(wake)
	_, set, err := terminalShard(dir, key[:2])
	return set[key], err
}

// Publish and sync each shard before unlinking its source receipts.
// A crash between the two leaves harmless duplicates for the next pass.
func compactRuntimeReceipts(dir string, done map[string]string) error {
	if len(done) == 0 {
		return nil
	}
	unlock, err := integrations.Lock(context.Background(), filepath.Join(dir, "terminal.lock"))
	if err != nil {
		return err
	}
	defer unlock()
	groups := map[string][]string{}
	for file, wake := range done {
		key := integrations.Digest(wake)
		groups[key[:2]] = append(groups[key[:2]], file)
	}
	for prefix, files := range groups {
		path, set, err := terminalShard(dir, prefix)
		if err != nil {
			return err
		}
		for _, file := range files {
			set[integrations.Digest(done[file])] = true
		}
		raw, err := json.Marshal(set)
		if err != nil {
			return err
		}
		if err = integrations.PrivateWrite(path, raw); err != nil {
			return err
		}
		for _, file := range files {
			if err = os.Remove(file); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	}
	return nil
}
