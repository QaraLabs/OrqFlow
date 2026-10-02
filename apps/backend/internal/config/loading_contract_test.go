package config

import (
	"os"
	"strings"
	"testing"
)

func TestLoadRejectsMalformedDotenv(t *testing.T) {
	for _, source := range []string{"missing-equals", "=value", "TOKEN='unterminated", "BAD\x00KEY=value"} {
		t.Run(source, func(t *testing.T) {
			chdir(t, t.TempDir())
			if err := os.WriteFile(".env", []byte(source), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := LoadRuntime(); err == nil {
				t.Fatal("runtime silently accepted malformed configuration")
			}
			if _, err := LoadDeploy(); err == nil {
				t.Fatal("deployment silently accepted malformed configuration")
			}
		})
	}
}

func TestLoadRejectsUnreadableDotenv(t *testing.T) {
	chdir(t, t.TempDir())
	if err := os.Mkdir(".env", 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadRuntime(); err == nil {
		t.Fatal("runtime ignored dotenv read failure")
	}
}

func TestRuntimeReportsAllTypedConfigurationErrors(t *testing.T) {
	chdir(t, t.TempDir())
	for name, value := range map[string]string{"ORQFLOW_ENGINE_CONCURRENCY": "many", "ORQFLOW_ENGINE_IDLE_POLL_INTERVAL": "soon", "ORQFLOW_ENGINE_BUSY_POLL_INTERVAL": "later", "ORQFLOW_ROLE": "invalid", "ORQFLOW_ENGINE_BATCH_SIZE": "0"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, value)
			if _, err := LoadRuntime(); err == nil || !strings.Contains(err.Error(), name) {
				t.Fatalf("missing %s error: %v", name, err)
			}
		})
	}
}

func TestDotenvValueContract(t *testing.T) {
	values, err := parseDotenv("\ufeff# Header\r\nexport EMPTY=\r\nINLINE=value # comment\nHASH=abc#def\nQUOTED=\"text # retained\"\nCOMMENT= # nothing\n")
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"EMPTY": "", "INLINE": "value", "HASH": "abc#def", "QUOTED": "text # retained", "COMMENT": ""} {
		if values[key] != want {
			t.Errorf("%s=%q want%q", key, values[key], want)
		}
	}
}

func TestCIProviderMetadataIsConsistent(t *testing.T) {
	for _, tt := range []struct {
		name                   string
		raw                    deployEnvConfig
		provider, id, url, job string
	}{
		{"gitlab", deployEnvConfig{GitLabCI: "true", GitLabPipelineID: "42", GitLabPipelineURL: "https://example.invalid/pipelines/42", GitLabJobName: "deploy"}, "gitlab-ci", "42", "https://example.invalid/pipelines/42", "deploy"},
		{"forgejo", deployEnvConfig{ForgejoActions: "true", GitHubRunID: "43", GitHubServerURL: "https://example.invalid", GitHubRepository: "org/repo", GitHubJob: "deploy"}, "forgejo-actions", "43", "https://example.invalid/org/repo/actions/runs/43", "deploy"},
		{"gitea", deployEnvConfig{GiteaActions: "true", GitHubRunID: "44", GitHubJob: "deploy"}, "forgejo-actions", "44", "", "deploy"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if deployCIProvider(tt.raw) != tt.provider || deployCIRunID(tt.raw) != tt.id || deployCIRunURL(tt.raw) != tt.url || deployCIJob(tt.raw) != tt.job {
				t.Fatalf("inconsistent CI metadata for %+v", tt.raw)
			}
		})
	}
}
