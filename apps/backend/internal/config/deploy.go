package config

import (
	"strings"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"
	"github.com/samber/lo"
)

type DeployConfig struct {
	BaseURL    string
	Token      string
	Actor      string
	Branch     string
	CIProvider string
	CIRunID    string
	CIRunURL   string
	CIJob      string
}

type deployEnvConfig struct {
	BaseURL           string `env:"ORQFLOW_URL"`
	APIURL            string `env:"ORQFLOW_API"`
	Token             string `env:"ORQFLOW_TOKEN"`
	ControlToken      string `env:"ORQFLOW_CONTROL_TOKEN"`
	DeployToken       string `env:"ORQFLOW_DEPLOY_TOKEN"`
	GitHubHeadRef     string `env:"GITHUB_HEAD_REF"`
	GitHubRefName     string `env:"GITHUB_REF_NAME"`
	GitLabRefName     string `env:"CI_COMMIT_REF_NAME"`
	ForgejoRefName    string `env:"FORGEJO_REF_NAME"`
	GiteaRefName      string `env:"GITEA_REF_NAME"`
	GitHubActions     string `env:"GITHUB_ACTIONS"`
	GitHubRunID       string `env:"GITHUB_RUN_ID"`
	GitHubJob         string `env:"GITHUB_JOB"`
	GitHubServerURL   string `env:"GITHUB_SERVER_URL"`
	GitHubRepository  string `env:"GITHUB_REPOSITORY"`
	GitLabCI          string `env:"GITLAB_CI"`
	GitLabPipelineID  string `env:"CI_PIPELINE_ID"`
	GitLabPipelineURL string `env:"CI_PIPELINE_URL"`
	GitLabJobName     string `env:"CI_JOB_NAME"`
	ForgejoActions    string `env:"FORGEJO_ACTIONS"`
	GiteaActions      string `env:"GITEA_ACTIONS"`
	GitHubActor       string `env:"GITHUB_ACTOR"`
	GitLabUserLogin   string `env:"GITLAB_USER_LOGIN"`
	ForgejoActor      string `env:"FORGEJO_ACTOR"`
	GiteaActor        string `env:"GITEA_ACTOR"`
	User              string `env:"USER"`
}

func LoadDeploy() (DeployConfig, error) {
	_ = godotenv.Load()

	raw, err := env.ParseAs[deployEnvConfig]()
	if err != nil {
		return DeployConfig{}, err
	}

	return DeployConfig{
		BaseURL:    strings.TrimRight(lo.CoalesceOrEmpty(raw.BaseURL, raw.APIURL, "http://127.0.0.1:17400"), "/"),
		Token:      lo.CoalesceOrEmpty(raw.Token, raw.ControlToken, raw.DeployToken),
		Actor:      lo.CoalesceOrEmpty(raw.GitHubActor, raw.GitLabUserLogin, raw.ForgejoActor, raw.GiteaActor, raw.User),
		Branch:     lo.CoalesceOrEmpty(raw.GitHubHeadRef, raw.GitHubRefName, raw.GitLabRefName, raw.ForgejoRefName, raw.GiteaRefName),
		CIProvider: deployCIProvider(raw),
		CIRunID:    deployCIRunID(raw),
		CIRunURL:   deployCIRunURL(raw),
		CIJob:      deployCIJob(raw),
	}, nil
}

func deployCIProvider(raw deployEnvConfig) string {
	switch {
	case raw.GitHubActions == "true":
		return "github-actions"
	case raw.GitLabCI == "true":
		return "gitlab-ci"
	case raw.ForgejoActions == "true" || raw.GiteaActions == "true":
		return "forgejo-actions"
	default:
		return ""
	}
}

func deployCIRunID(raw deployEnvConfig) string {
	switch {
	case raw.GitHubActions == "true":
		return raw.GitHubRunID
	case raw.GitLabCI == "true":
		return raw.GitLabPipelineID
	case raw.ForgejoActions == "true" || raw.GiteaActions == "true":
		return raw.GitHubRunID
	default:
		return ""
	}
}

func deployCIRunURL(raw deployEnvConfig) string {
	switch {
	case raw.GitHubActions == "true":
		return githubRunURL(raw)
	case raw.GitLabCI == "true":
		return raw.GitLabPipelineURL
	case raw.ForgejoActions == "true" || raw.GiteaActions == "true":
		return githubRunURL(raw)
	default:
		return ""
	}
}

func deployCIJob(raw deployEnvConfig) string {
	switch {
	case raw.GitHubActions == "true":
		return raw.GitHubJob
	case raw.GitLabCI == "true":
		return raw.GitLabJobName
	case raw.ForgejoActions == "true" || raw.GiteaActions == "true":
		return raw.GitHubJob
	default:
		return ""
	}
}

func githubRunURL(raw deployEnvConfig) string {
	if raw.GitHubServerURL == "" || raw.GitHubRepository == "" || raw.GitHubRunID == "" {
		return ""
	}
	return raw.GitHubServerURL + "/" + raw.GitHubRepository + "/actions/runs/" + raw.GitHubRunID
}
