package check_test

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kwanpham2195/agent-stuff/internal/check"
	"github.com/kwanpham2195/agent-stuff/internal/gitx"
)

func TestCheckSkillsGlobalExternalManifestOpenAIYAMLAndUpstreamPins(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	skillsDir := filepath.Join(tmp, "skills")

	// External skill with matching digest vs mismatched digest asset.
	extContent := []byte("# External\n")
	extSum := sha256.Sum256(extContent)
	extHex := hex.EncodeToString(extSum[:])
	writeRepoFile(t, tmp, "skills/ext-ok/SKILL.md", string(extContent))
	writeRepoFile(t, tmp, "skills/ext-bad/SKILL.md", "tampered\n")
	writeRepoFile(t, tmp, "skills/ext-noassets/SKILL.md", "# No declared assets digest\n")
	extJSON := `{"skills":[` +
		`{"name":"ext-ok","assets":{"SKILL.md":"` + extHex + `"}},` +
		`{"name":"ext-bad","assets":{"SKILL.md":"` + strings.Repeat("0", 64) + `"}},` +
		`{"name":"ext-noassets"}` +
		`],"bundles":[{"path":".agents/skills/synced-bundle"}]}`
	writeRepoFile(t, tmp, "external-skills.json", extJSON)
	writeRepoFile(t, tmp, "skills/synced-bundle/SKILL.md", "unvalidated external bundle\n")

	// Valid pinned upstream wrapper + openai.yaml matching disable-model-invocation: true.
	sha1 := strings.Repeat("a", 40)
	writeRepoFile(t, tmp, "skills/references/upstream-pins.json", `{"org/pinned":"`+sha1+`"}`)
	writeRepoFile(t, tmp, "skills/good-skill/SKILL.md",
		"---\nname: good-skill\ndescription: Clean skill.\ndisable-model-invocation: true\n---\n\n"+
			"# Good\n\nUpstream: `org/pinned` · `skills/good/`\n\n"+
			"See [guide](references/guide.md) and [ext](../ext-ok/SKILL.md) and `skills/ext-ok/SKILL.md`.\n",
	)
	writeRepoFile(t, tmp, "skills/good-skill/agents/openai.yaml", "policy:\n  allow_implicit_invocation: false\n")
	writeRepoFile(t, tmp, "skills/good-skill/references/guide.md", "# Guide\nBack to [skill](../SKILL.md).\n")

	// Skill with openai.yaml omitted allow_implicit_invocation (*bool defaults to true) -> OK when disable-model-invocation omitted!
	writeRepoFile(t, tmp, "skills/default-implicit/SKILL.md", "---\nname: default-implicit\ndescription: Clean default implicit.\n---\n")
	writeRepoFile(t, tmp, "skills/default-implicit/agents/openai.yaml", "interface:\n  display_name: \"Default\"\n")

	// Bad skill: openai.yaml mismatch, unpinned upstream, bad external digest link + backtick skills/ ref, long description warning, bad ref.
	longDesc := strings.Repeat("d", 360)
	writeRepoFile(t, tmp, "skills/bad-skill/SKILL.md",
		"---\nname: bad-skill\ndescription: "+longDesc+"\ndisable-model-invocation: true\n---\n\n"+
			"Upstream: `org/unpinned` · `sub/`\n\n"+
			"See [tampered](../ext-bad/SKILL.md) and `skills/ext-bad/SKILL.md` and [missing](references/nope.md) and github-pr-workflow.\n",
	)
	writeRepoFile(t, tmp, "skills/bad-skill/agents/openai.yaml", "interface:\n  display_name: \"Implicit Default True\"\n")
	writeRepoFile(t, tmp, "skills/noassets-ref/SKILL.md",
		"---\nname: noassets-ref\ndescription: References unverified external skill.\n---\nSee [ext](../ext-noassets/SKILL.md) and `skills/ext-noassets/SKILL.md`.\n",
	)

	findings, err := check.CheckSkills(t.Context(), check.NewDirSkillTree(skillsDir), check.SkillsOptions{})
	if err != nil {
		t.Fatalf("CheckSkills: %v", err)
	}

	for _, want := range []string{"invocation-policy-mismatch", "missing-upstream-pin", "missing-reference", "stale-skill-reference", "long-description"} {
		if !hasRule(findings, "skills", want) {
			t.Errorf("missing skills rule %q in %+v", want, findings)
		}
	}
	noAssetsCount := 0
	var sawBadSkillBacktickExt bool
	for _, f := range findings {
		if strings.HasPrefix(f.Path, "skills/good-skill/") || strings.HasPrefix(f.Path, "skills/default-implicit/") || strings.HasPrefix(f.Path, "skills/synced-bundle/") {
			t.Errorf("unexpected finding on valid/excluded skill: %+v", f)
		}
		if f.Path == "skills/noassets-ref/SKILL.md" && f.Rule == "missing-reference" {
			noAssetsCount++
		}
		if f.Path == "skills/bad-skill/SKILL.md" && f.Rule == "missing-reference" && strings.Contains(f.Message, "skills/ext-bad/SKILL.md") {
			sawBadSkillBacktickExt = true
		}
	}
	if noAssetsCount != 2 {
		t.Errorf("noassets-ref missing-reference count = %d, want 2 in %+v", noAssetsCount, findings)
	}
	if !sawBadSkillBacktickExt {
		t.Errorf("expected missing-reference for backtick skills/ext-bad/SKILL.md in %+v", findings)
	}
}

func TestCheckSkillsWorkspaceConfinementPrefixShadowAndSnapshotTree(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	repo := filepath.Join(tmp, "ws")
	initGitRepo(t, repo)

	writeRepoFile(t, repo, "AGENTS.md", "---\ntype: workspace\nid: demo\nstatus: active\nshared: false\n---\n# Demo\n")
	writeRepoFile(t, repo, "decisions.md", "# Decisions\n")
	writeRepoFile(t, repo, "skills/demo-ok/SKILL.md",
		"---\nname: demo-ok\ndescription: Clean workspace skill.\n---\n"+
			"See [guide](references/guide.md) and [decisions](.agents/workspace/decisions.md).\n",
	)
	writeRepoFile(t, repo, "skills/demo-ok/references/guide.md", "# Guide\nBack [up](../SKILL.md).\n")
	writeRepoFile(t, repo, "skills/demo-escape/SKILL.md",
		"---\nname: demo-escape\ndescription: Escaping skill.\n---\n"+
			"Bad [sibling](../demo-ok/SKILL.md) and [root](../../decisions.md).\n",
	)
	writeRepoFile(t, repo, "skills/unprefixed/SKILL.md", "---\nname: unprefixed\ndescription: Bad prefix.\n---\n")
	writeRepoFile(t, repo, "skills/demo-shadow/SKILL.md", "---\nname: demo-shadow\ndescription: Shadow skill.\n---\n")
	if err := os.Symlink("../outside", filepath.Join(repo, "skills/demo-sym")); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	runGit(t, repo, "add", ".")

	snap, err := gitx.LoadStagedSnapshot(t.Context(), repo, 0)
	if err != nil {
		t.Fatalf("LoadStagedSnapshot: %v", err)
	}
	findings, err := check.CheckSkills(t.Context(), check.NewSnapshotSkillTree(snap, "skills"), check.SkillsOptions{
		WorkspaceID:  "demo",
		GlobalSkills: map[string]struct{}{"demo-shadow": {}},
	})
	if err != nil {
		t.Fatalf("CheckSkills snapshot: %v", err)
	}

	for _, want := range []string{"workspace-skill-link-escape", "skill-prefix", "skill-shadow", "skill-symlink"} {
		if !hasRule(findings, "skills", want) {
			t.Errorf("missing workspace skill rule %q in %+v", want, findings)
		}
	}
	for _, f := range findings {
		if strings.HasPrefix(f.Path, "skills/demo-ok/") {
			t.Errorf("unexpected finding on valid workspace skill demo-ok: %+v", f)
		}
	}
}

func TestCheckSkillsRejectsNonStringFrontmatterScalars(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	skillsDir := filepath.Join(tmp, "skills")

	writeRepoFile(t, tmp, "skills/num-name/SKILL.md", "---\nname: 123\ndescription: Valid text.\n---\n")
	writeRepoFile(t, tmp, "skills/bool-desc/SKILL.md", "---\nname: bool-desc\ndescription: true\n---\n")
	writeRepoFile(t, tmp, "skills/seq-desc/SKILL.md", "---\nname: seq-desc\ndescription:\n  - a\n  - b\n---\n")

	findings, err := check.CheckSkills(t.Context(), check.NewDirSkillTree(skillsDir), check.SkillsOptions{})
	if err != nil {
		t.Fatalf("CheckSkills: %v", err)
	}

	want := map[string]string{
		"skills/num-name/SKILL.md":  "missing-name",
		"skills/bool-desc/SKILL.md": "missing-description",
		"skills/seq-desc/SKILL.md":  "missing-description",
	}
	for path, rule := range want {
		found := false
		for _, f := range findings {
			if f.Path == path && f.Rule == rule {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected rule %q for %s in %+v", rule, path, findings)
		}
	}
}

func TestCheckSkillsScansPromptsAndScriptsForSecrets(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	skillsDir := filepath.Join(tmp, "skills")

	pgpHeader := "-----BEGIN PGP " + "PRIVATE KEY BLOCK-----"
	signingKeyLine := "signing_" + `key = "` + "Kx9mP2qR" + "7vL4nW8z" + `"`
	dotnetSecretTag := "<" + `add key="Db` + `Password" value="Zx8qM3vL9pN2wR5t" />`
	writeRepoFile(t, tmp, "skills/leaky-skill/SKILL.md",
		"---\nname: leaky-skill\ndescription: Skill with secret in prompt and script.\n---\n\n"+
			signingKeyLine+"\n",
	)
	writeRepoFile(t, tmp, "skills/leaky-skill/scripts/helper.py",
		"# "+pgpHeader+"\n"+
			"CONFIG = '"+dotnetSecretTag+"'\n"+
			`SAFE = '<add key="AppName" value="MyService123456" />'`+"\n"+
			`token = token_from_access(source.get("access"))`+"\n",
	)

	findings, err := check.CheckSkills(t.Context(), check.NewDirSkillTree(skillsDir), check.SkillsOptions{})
	if err != nil {
		t.Fatalf("CheckSkills: %v", err)
	}

	want := []struct {
		path string
		rule string
	}{
		{path: "skills/leaky-skill/SKILL.md", rule: "kv-secret"},
		{path: "skills/leaky-skill/scripts/helper.py", rule: "private-key"},
		{path: "skills/leaky-skill/scripts/helper.py", rule: "dotnet-xml-secret"},
	}
	for _, w := range want {
		found := false
		for _, f := range findings {
			if f.Checker == "secrets" && f.Path == w.path && f.Rule == w.rule {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("missing secret finding (%s, %s) in %+v", w.path, w.rule, findings)
		}
	}
	if len(findings) != len(want) {
		t.Errorf("got %d findings, want %d (no false positives on non-secret XML or function call): %+v", len(findings), len(want), findings)
	}

	// SkipSecrets suppresses skill secret scanning (used when secretsChecker already ran on the snapshot).
	skipped, err := check.CheckSkills(t.Context(), check.NewDirSkillTree(skillsDir), check.SkillsOptions{SkipSecrets: true})
	if err != nil {
		t.Fatalf("CheckSkills SkipSecrets: %v", err)
	}
	for _, f := range skipped {
		if f.Checker == "secrets" {
			t.Errorf("unexpected secret finding with SkipSecrets=true: %+v", f)
		}
	}
}
