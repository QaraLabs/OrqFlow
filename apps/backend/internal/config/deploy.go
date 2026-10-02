package config

import (
	"os"
	"strings"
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
	BaseURL           string
	APIURL            string
	Token             string
	ControlToken      string
	DeployToken       string
	GitHubHeadRef     string
	GitHubRefName     string
	GitLabRefName     string
	ForgejoRefName    string
	GiteaRefName      string
	GitHubActions     string
	GitHubRunID       string
	GitHubJob         string
	GitHubServerURL   string
	GitHubRepository  string
	GitLabCI          string
	GitLabPipelineID  string
	GitLabPipelineURL string
	GitLabJobName     string
	ForgejoActions    string
	GiteaActions      string
	GitHubActor       string
	GitLabUserLogin   string
	ForgejoActor      string
	GiteaActor        string
	User              string
}

func LoadDeploy() (DeployConfig, error) {
	if err := loadDotenv(); err != nil {
		return DeployConfig{}, err
	}

	raw := deployEnvConfig{
		BaseURL:           os.Getenv("ORQFLOW_URL"),
		APIURL:            os.Getenv("ORQFLOW_API"),
		Token:             os.Getenv("ORQFLOW_TOKEN"),
		ControlToken:      os.Getenv("ORQFLOW_CONTROL_TOKEN"),
		DeployToken:       os.Getenv("ORQFLOW_DEPLOY_TOKEN"),
		GitHubHeadRef:     os.Getenv("GITHUB_HEAD_REF"),
		GitHubRefName:     os.Getenv("GITHUB_REF_NAME"),
		GitLabRefName:     os.Getenv("CI_COMMIT_REF_NAME"),
		ForgejoRefName:    os.Getenv("FORGEJO_REF_NAME"),
		GiteaRefName:      os.Getenv("GITEA_REF_NAME"),
		GitHubActions:     os.Getenv("GITHUB_ACTIONS"),
		GitHubRunID:       os.Getenv("GITHUB_RUN_ID"),
		GitHubJob:         os.Getenv("GITHUB_JOB"),
		GitHubServerURL:   os.Getenv("GITHUB_SERVER_URL"),
		GitHubRepository:  os.Getenv("GITHUB_REPOSITORY"),
		GitLabCI:          os.Getenv("GITLAB_CI"),
		GitLabPipelineID:  os.Getenv("CI_PIPELINE_ID"),
		GitLabPipelineURL: os.Getenv("CI_PIPELINE_URL"),
		GitLabJobName:     os.Getenv("CI_JOB_NAME"),
		ForgejoActions:    os.Getenv("FORGEJO_ACTIONS"),
		GiteaActions:      os.Getenv("GITEA_ACTIONS"),
		GitHubActor:       os.Getenv("GITHUB_ACTOR"),
		GitLabUserLogin:   os.Getenv("GITLAB_USER_LOGIN"),
		ForgejoActor:      os.Getenv("FORGEJO_ACTOR"),
		GiteaActor:        os.Getenv("GITEA_ACTOR"),
		User:              os.Getenv("USER"),
	}

	return DeployConfig{
		BaseURL:    strings.TrimRight(firstNonEmpty(raw.BaseURL, raw.APIURL, "http://127.0.0.1:17400"), "/"),
		Token:      firstNonEmpty(raw.Token, raw.ControlToken, raw.DeployToken),
		Actor:      firstNonEmpty(raw.GitHubActor, raw.GitLabUserLogin, raw.ForgejoActor, raw.GiteaActor, raw.User),
		Branch:     firstNonEmpty(raw.GitHubHeadRef, raw.GitHubRefName, raw.GitLabRefName, raw.ForgejoRefName, raw.GiteaRefName),
		CIProvider: deployCIProvider(raw),
		CIRunID:    deployCIRunID(raw),
		CIRunURL:   deployCIRunURL(raw),
		CIJob:      deployCIJob(raw),
	}, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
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
