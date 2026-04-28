package contract_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

type sprint20Task2AnalyticsApprovedEnvFile struct {
	RelativePath string `json:"relativePath"`
	Provenance   string `json:"provenance"`
}

type sprint20Task2AnalyticsEvidenceSlice struct {
	SurfaceKeys []string `json:"surfaceKeys"`
}

type sprint20Task2AnalyticsRecoveryManifest struct {
	Kind             string `json:"kind"`
	ApprovedEnvFiles struct {
		IsolatedTest sprint20Task2AnalyticsApprovedEnvFile `json:"isolatedTest"`
	} `json:"approvedEnvFiles"`
	OperatorRecoveryDrill struct {
		ApprovedRunbookExecuted         bool `json:"approvedRunbookExecuted"`
		EnvironmentScopedBackupRestored bool `json:"environmentScopedBackupRestored"`
		ZitadelStateRecovered           bool `json:"zitadelStateRecovered"`
	} `json:"operatorRecoveryDrill"`
	PostRecoveryAuthReadiness struct {
		AnalyticsServiceReady       bool `json:"analyticsServiceReady"`
		FailClosedWithoutActiveRole bool `json:"failClosedWithoutActiveRole"`
	} `json:"postRecoveryAuthReadiness"`
	Evidence struct {
		AnalyticsService sprint20Task2AnalyticsEvidenceSlice `json:"analyticsService"`
	} `json:"evidence"`
	Blockers []any `json:"blockers"`
}

func TestSprint20Task2AnalyticsRecoveryRed_RequiresExplicitPostRecoveryRestAndManagerLiveReadinessEvidence(t *testing.T) {
	repoRoot := sprint20Task2AnalyticsRepoRoot(t)
	isolatedTestEnv := sprint20Task2AnalyticsReadEnvFile(t, filepath.Join(repoRoot, "envs", ".env.test"))
	slice := sprint20Task2ReadAnalyticsEvidenceSlice(t, filepath.Join(repoRoot, "analytics-service", "tests", "contract", "final-model-recovery-evidence.manifest.json"))

	if got := isolatedTestEnv["CAUPPO_ENV_PROVENANCE"]; got != "isolated-test" {
		t.Fatalf("CAUPPO_ENV_PROVENANCE = %q, want %q", got, "isolated-test")
	}
	assertAnalyticsSurfaceKeys(t, slice.SurfaceKeys, []string{
		"GET /health",
		"GET /v1/owner/analytics/overview",
		"WS /v1/manager/analytics/live",
	})

	manifest := sprint20Task2ReadAnalyticsRecoveryManifest(t, filepath.Join(repoRoot, "tmp-sprint20-task-2-final-model-recovery.json"))

	if manifest.Kind != "cauppo-final-model-recovery-evidence" {
		t.Fatalf("kind = %q, want %q", manifest.Kind, "cauppo-final-model-recovery-evidence")
	}
	if manifest.ApprovedEnvFiles.IsolatedTest.RelativePath != "envs/.env.test" || manifest.ApprovedEnvFiles.IsolatedTest.Provenance != "isolated-test" {
		t.Fatalf("isolated-test env authority = %#v, want envs/.env.test with isolated-test provenance", manifest.ApprovedEnvFiles.IsolatedTest)
	}
	if !manifest.OperatorRecoveryDrill.ApprovedRunbookExecuted || !manifest.OperatorRecoveryDrill.EnvironmentScopedBackupRestored || !manifest.OperatorRecoveryDrill.ZitadelStateRecovered {
		t.Fatalf("operatorRecoveryDrill = %#v, want approved runbook, restored backup, and recovered Zitadel state", manifest.OperatorRecoveryDrill)
	}
	if !manifest.PostRecoveryAuthReadiness.AnalyticsServiceReady || !manifest.PostRecoveryAuthReadiness.FailClosedWithoutActiveRole {
		t.Fatalf("postRecoveryAuthReadiness = %#v, want analytics readiness and fail-closed guarantees true", manifest.PostRecoveryAuthReadiness)
	}
	if len(manifest.Evidence.AnalyticsService.SurfaceKeys) == 0 {
		t.Fatal("expected analyticsService evidence slice in shared recovery manifest")
	}
	if len(manifest.Blockers) != 0 {
		t.Fatalf("blockers = %#v, want none", manifest.Blockers)
	}
}

func sprint20Task2AnalyticsRepoRoot(t *testing.T) string {
	t.Helper()

	repoRoot, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}

	return repoRoot
}

func sprint20Task2AnalyticsReadEnvFile(t *testing.T, filePath string) map[string]string {
	t.Helper()

	content, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatalf("read env file %s: %v", filePath, err)
	}

	values := make(map[string]string)
	for _, rawLine := range splitLines(string(content)) {
		line := trimSpace(rawLine)
		if line == "" || line[0] == '#' {
			continue
		}

		separatorIndex := indexRune(line, '=')
		if separatorIndex <= 0 {
			continue
		}

		key := trimSpace(line[:separatorIndex])
		value := trimSpace(line[separatorIndex+1:])
		values[key] = value
	}

	return values
}

func sprint20Task2ReadAnalyticsEvidenceSlice(t *testing.T, filePath string) sprint20Task2AnalyticsEvidenceSlice {
	t.Helper()

	content, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatalf("read analytics recovery slice %s: %v", filePath, err)
	}

	var slice sprint20Task2AnalyticsEvidenceSlice
	if err := json.Unmarshal(content, &slice); err != nil {
		t.Fatalf("decode analytics recovery slice %s: %v", filePath, err)
	}

	return slice
}

func sprint20Task2ReadAnalyticsRecoveryManifest(t *testing.T, filePath string) sprint20Task2AnalyticsRecoveryManifest {
	t.Helper()

	content, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatalf("missing final-model recovery evidence manifest at %s. Sprint 20 Task 2.4 must publish explicit operator recovery drill evidence before subtask 2.2 can turn green: %v", filePath, err)
	}

	var manifest sprint20Task2AnalyticsRecoveryManifest
	if err := json.Unmarshal(content, &manifest); err != nil {
		t.Fatalf("decode recovery manifest %s: %v", filePath, err)
	}

	return manifest
}

func assertAnalyticsSurfaceKeys(t *testing.T, actual []string, expected []string) {
	t.Helper()

	for _, expectedKey := range expected {
		found := false
		for _, actualKey := range actual {
			if actualKey == expectedKey {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("surfaceKeys = %#v, want entry %q", actual, expectedKey)
		}
	}
}

func splitLines(value string) []string {
	lines := make([]string, 0)
	start := 0
	for index := 0; index < len(value); index++ {
		if value[index] != '\n' {
			continue
		}
		line := value[start:index]
		if len(line) > 0 && line[len(line)-1] == '\r' {
			line = line[:len(line)-1]
		}
		lines = append(lines, line)
		start = index + 1
	}
	if start <= len(value) {
		line := value[start:]
		if len(line) > 0 && line[len(line)-1] == '\r' {
			line = line[:len(line)-1]
		}
		lines = append(lines, line)
	}

	return lines
}

func trimSpace(value string) string {
	start := 0
	for start < len(value) {
		switch value[start] {
		case ' ', '\t', '\n', '\r':
			start++
		default:
			goto trimRight
		}
	}

	return ""

trimRight:
	end := len(value)
	for end > start {
		switch value[end-1] {
		case ' ', '\t', '\n', '\r':
			end--
		default:
			return value[start:end]
		}
	}

	return value[start:end]
}

func indexRune(value string, target byte) int {
	for index := 0; index < len(value); index++ {
		if value[index] == target {
			return index
		}
	}

	return -1
}