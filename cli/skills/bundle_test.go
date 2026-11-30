package skills

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCanonicalSkillMetadataAndPacks(t *testing.T) {
	for _, role := range []string{"participant"} {
		skill, err := Get(role)
		if err != nil {
			t.Fatal(err)
		}
		disk, err := os.ReadFile(filepath.Join(skill.Name, "SKILL.md"))
		if err != nil {
			t.Fatal(err)
		}
		if string(disk) != skill.Content || Digest(disk) != skill.SHA256 {
			t.Fatal("embedded/disk/hash drift")
		}
		var manifest struct {
			SchemaVersion int `json:"schema_version"`
			Skills        []struct {
				Name    string   `json:"name"`
				Path    string   `json:"path"`
				Targets []string `json:"targets"`
			} `json:"skills"`
		}
		raw, err := Files.ReadFile(role + ".json")
		if err != nil {
			t.Fatal(err)
		}
		if err = json.Unmarshal(raw, &manifest); err != nil {
			t.Fatal(err)
		}
		count := 1
		if role == "pm" {
			count = 2
		}
		if manifest.SchemaVersion != 1 || len(manifest.Skills) != count {
			t.Fatalf("invalid pack: %+v", manifest)
		}
		if manifest.Skills[0].Name != "anx-participant" {
			t.Fatal("participant missing from pack")
		}
		for _, entry := range manifest.Skills {
			if entry.Path != "cli/skills/"+entry.Name {
				t.Fatalf("noncanonical path: %s", entry.Path)
			}
			if strings.Join(entry.Targets, ",") != "claude,codex,cursor,hermes,omp" {
				t.Fatalf("unexpected targets: %v", entry.Targets)
			}
			if _, err := Files.ReadFile(entry.Name + "/SKILL.md"); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := Get("unknown"); err == nil {
		t.Fatal("unknown role accepted")
	}
}

func TestSkillAuthorityBoundaries(t *testing.T) {
	participant, _ := Get("participant")
	if words := len(strings.Fields(participant.Content)); words >= 500 {
		t.Errorf("participant skill has %d words, want < 500", words)
	}
	for _, term := range []string{"anx orient", "anx where", "anx mv", "anx tree", "anx work create", "anx note", "anx ask", "anx await", "anx done", "anx plan", "--subject-ref card:<slug>", "--recommend", "--alt", "--body", "--next <when>", "--evidence <ref>", "--by <when>", "--blocks <ref>", "anx tell", "anx rulings list", "anx work measure", "--requested-by <human>", "anx help <job>", "anx api <operation>", "raw transcripts"} {
		if !strings.Contains(participant.Content, term) {
			t.Errorf("participant lacks %q", term)
		}
	}
	for _, term := range []string{"access.admin", "asks.triage", "asks.answer_under_ruling"} {
		if !strings.Contains(participant.Content, term) {
			t.Errorf("participant lacks %q", term)
		}
	}
}
