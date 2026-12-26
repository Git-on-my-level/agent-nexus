package profile

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	ProfileVersion = 1
)

type Profile struct {
	Version              int    `json:"version"`
	Agent                string `json:"agent"`
	BaseURL              string `json:"base_url"`
	JSON                 *bool  `json:"json,omitempty"`
	Username             string `json:"username,omitempty"`
	AgentID              string `json:"agent_id,omitempty"`
	ActorID              string `json:"actor_id,omitempty"`
	KeyID                string `json:"key_id,omitempty"`
	PrivateKeyPath       string `json:"private_key_path,omitempty"`
	WorkspaceID          string `json:"workspace_id,omitempty"`
	AccessToken          string `json:"access_token,omitempty"`
	RefreshToken         string `json:"refresh_token,omitempty"`
	TokenType            string `json:"token_type,omitempty"`
	AccessTokenExpiresAt string `json:"access_token_expires_at,omitempty"`
	Revoked              bool   `json:"revoked,omitempty"`
	CoreInstanceID       string `json:"core_instance_id,omitempty"`
	UpdatedAt            string `json:"updated_at"`
	CreatedAt            string `json:"created_at"`
}

func RootDir(homeDir string) string {
	return filepath.Join(homeDir, ".config", "anx")
}

func ProfilesDir(homeDir string) string {
	return ProfilesDirAt(RootDir(homeDir))
}
func ProfilesDirAt(configDir string) string { return filepath.Join(configDir, "profiles") }

func KeysDir(homeDir string) string {
	return KeysDirAt(RootDir(homeDir))
}
func KeysDirAt(configDir string) string { return filepath.Join(configDir, "keys") }

func DraftsDir(homeDir string) string {
	return filepath.Join(RootDir(homeDir), "drafts")
}

func ProfilePath(homeDir string, agent string) string {
	return ProfilePathAt(RootDir(homeDir), agent)
}
func ProfilePathAt(configDir string, agent string) string {
	agent = strings.TrimSpace(agent)
	if agent == "" {
		agent = "default"
	}
	return filepath.Join(ProfilesDirAt(configDir), agent+".json")
}

func KeyPath(homeDir string, agent string) string {
	return KeyPathAt(RootDir(homeDir), agent)
}
func KeyPathAt(configDir string, agent string) string {
	agent = strings.TrimSpace(agent)
	if agent == "" {
		agent = "default"
	}
	return filepath.Join(KeysDirAt(configDir), agent+".ed25519")
}

func EnsureDirs(homeDir string) error {
	for _, dir := range []string{ProfilesDir(homeDir), KeysDir(homeDir)} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("mkdir %s: %w", dir, err)
		}
		if err := os.Chmod(dir, 0o700); err != nil {
			return fmt.Errorf("chmod %s: %w", dir, err)
		}
	}
	return nil
}

func Save(path string, profile Profile) error {
	profile.Agent = strings.TrimSpace(profile.Agent)
	if profile.Agent == "" {
		return fmt.Errorf("profile.agent is required")
	}
	profile.BaseURL = strings.TrimSpace(profile.BaseURL)
	if profile.BaseURL == "" {
		return fmt.Errorf("profile.base_url is required")
	}
	if profile.Version == 0 {
		profile.Version = ProfileVersion
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if strings.TrimSpace(profile.CreatedAt) == "" {
		profile.CreatedAt = now
	}
	profile.UpdatedAt = now

	encoded, err := json.MarshalIndent(profile, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal profile: %w", err)
	}
	return writePrivateFileAtomic(path, append(encoded, '\n'), "profile")
}

func Load(path string) (Profile, bool, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Profile{}, false, nil
		}
		return Profile{}, false, fmt.Errorf("read profile: %w", err)
	}
	var out Profile
	if err := json.Unmarshal(content, &out); err != nil {
		return Profile{}, false, fmt.Errorf("decode profile: %w", err)
	}
	if out.Version == 0 {
		out.Version = ProfileVersion
	}
	return out, true, nil
}

func ListAgents(homeDir string) ([]string, error) {
	return ListAgentsAt(RootDir(homeDir))
}
func ListAgentsAt(configDir string) ([]string, error) {
	dir := ProfilesDirAt(configDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read profiles dir: %w", err)
	}
	agents := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".json") {
			continue
		}
		agent := strings.TrimSuffix(name, ".json")
		agent = strings.TrimSpace(agent)
		if agent == "" {
			continue
		}
		agents = append(agents, agent)
	}
	sort.Strings(agents)
	return agents, nil
}

func GenerateEd25519KeyPair() (publicKeyBase64 string, privateKey ed25519.PrivateKey, err error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", nil, fmt.Errorf("generate ed25519 key pair: %w", err)
	}
	return base64.StdEncoding.EncodeToString(pub), priv, nil
}

func writePrivateFileAtomic(path string, data []byte, label string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("mkdir %s dir: %w", label, err)
	}
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create %s temp file: %w", label, err)
	}
	tmp := f.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmp)
		}
	}()
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		return fmt.Errorf("chmod %s temp file: %w", label, err)
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return fmt.Errorf("write %s temp file: %w", label, err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return fmt.Errorf("sync %s temp file: %w", label, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %s temp file: %w", label, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("rename %s file: %w", label, err)
	}
	cleanup = false
	return nil
}

func SavePrivateKey(path string, privateKey ed25519.PrivateKey) error {
	if len(privateKey) != ed25519.PrivateKeySize {
		return fmt.Errorf("invalid private key length: %d", len(privateKey))
	}
	payload := base64.StdEncoding.EncodeToString(privateKey)
	return writePrivateFileAtomic(path, []byte(payload+"\n"), "key")
}

func LoadPrivateKey(path string) (ed25519.PrivateKey, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read private key: %w", err)
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(content)))
	if err != nil {
		return nil, fmt.Errorf("decode private key: %w", err)
	}
	if len(decoded) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("invalid private key length: %d", len(decoded))
	}
	return ed25519.PrivateKey(decoded), nil
}
