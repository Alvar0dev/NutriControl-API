package main

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

type cloudBuildSpec struct {
	Steps []struct {
		ID         string   `yaml:"id"`
		Name       string   `yaml:"name"`
		Entrypoint string   `yaml:"entrypoint"`
		Args       []string `yaml:"args"`
	} `yaml:"steps"`
	Images        []string          `yaml:"images"`
	Substitutions map[string]string `yaml:"substitutions"`
	Options       struct {
		Logging string `yaml:"logging"`
	} `yaml:"options"`
}

var cloudBuildSubNamePattern = regexp.MustCompile(`^_[A-Z0-9_]+$`)

func TestCloudBuildConfigValida(t *testing.T) {
	raw, err := os.ReadFile("cloudbuild.yaml")
	require.NoError(t, err)

	// Rechazar mapas con claves no-string y exigir que todas las sustituciones crudas sean string YAML explícito
	var rawTree any
	require.NoError(t, yaml.Unmarshal(raw, &rawTree))
	rootMap, isStringMap := rawTree.(map[string]any)
	require.True(t, isStringMap, "cloudbuild.yaml debe tener un objeto YAML raíz con claves string")

	rawSubs, okRawSubs := rootMap["substitutions"].(map[string]any)
	require.True(t, okRawSubs, "cloudbuild.yaml debe declarar substitutions como mapa string")
	for k, v := range rawSubs {
		strVal, isStr := v.(string)
		assert.True(t, isStr, "sustitución %q debe ser string YAML explícito (entrecomillado si es numérico), obtuvo %T", k, v)
		assert.NotEmpty(t, strings.TrimSpace(strVal), "sustitución %q no debe estar vacía", k)
	}

	var cfg cloudBuildSpec
	dec := yaml.NewDecoder(strings.NewReader(string(raw)))
	dec.KnownFields(true)
	require.NoError(t, dec.Decode(&cfg))

	assert.Equal(t, "CLOUD_LOGGING_ONLY", cfg.Options.Logging)
	require.Len(t, cfg.Images, 1)
	expectedImage := "${_REGION}-docker.pkg.dev/${PROJECT_ID}/${_ARTIFACT_REPO}/${_SERVICE_NAME}:${BUILD_ID}"
	assert.Equal(t, expectedImage, cfg.Images[0])
	require.GreaterOrEqual(t, len(cfg.Steps), 4)

	for k, v := range cfg.Substitutions {
		assert.Regexp(t, cloudBuildSubNamePattern, k, "sustitución %q debe cumplir ^_[A-Z0-9_]+$", k)
		assert.NotEmpty(t, strings.TrimSpace(v), "sustitución %q no debe estar vacía", k)
	}
	for _, requiredKey := range []string{
		"_REGION",
		"_ARTIFACT_REPO",
		"_SERVICE_NAME",
		"_SERVICE_ACCOUNT_NAME",
		"_MIN_INSTANCES",
		"_MAX_INSTANCES",
		"_BODY_LIMIT",
		"_RATE_LIMIT_RPS",
		"_RATE_LIMIT_BURST",
		"_JWKS_CACHE_TTL",
		"_API_KEY_SECRET",
		"_JWT_SECRET_NAME",
	} {
		assert.Contains(t, cfg.Substitutions, requiredKey)
	}

	vetIdx, buildIdx, pushIdx, deployIdx := -1, -1, -1, -1
	var buildTag, pushTag string
	var deployArgs []string
	for i, s := range cfg.Steps {
		joined := strings.Join(s.Args, " ")
		if vetIdx == -1 && strings.Contains(s.Name, "golang:") && strings.Contains(joined, "go vet ./...") && strings.Contains(joined, "go test") {
			vetIdx = i
		}
		if s.Name == "gcr.io/cloud-builders/docker" && len(s.Args) >= 2 {
			switch s.Args[0] {
			case "build":
				buildIdx = i
				if len(s.Args) >= 3 && s.Args[1] == "-t" {
					buildTag = s.Args[2]
				}
			case "push":
				pushIdx = i
				pushTag = s.Args[1]
			}
		}
		if s.Entrypoint == "gcloud" && len(s.Args) >= 2 && s.Args[0] == "run" && s.Args[1] == "deploy" {
			deployIdx = i
			deployArgs = s.Args
		}
	}

	require.GreaterOrEqual(t, vetIdx, 0, "cloudbuild.yaml debe ejecutar go vet y go test antes del despliegue")
	require.Greater(t, buildIdx, vetIdx, "docker build debe correr después de go vet y go test")
	require.Greater(t, pushIdx, buildIdx, "docker push debe correr después de docker build")
	require.Greater(t, deployIdx, pushIdx, "gcloud run deploy debe correr después de docker push")
	assert.Equal(t, expectedImage, buildTag)
	assert.Equal(t, expectedImage, pushTag)

	deployJoined := strings.Join(deployArgs, "\n")
	assert.Contains(t, deployJoined, "--image="+expectedImage)
	assert.Contains(t, deployJoined, "--port=8080")
	assert.Contains(t, deployJoined, "--service-account=")
	assert.Contains(t, deployJoined, "GCP_PROJECT_ID=${PROJECT_ID}")
	assert.Contains(t, deployJoined, "TRUST_PROXY=true")
	assert.Contains(t, deployJoined, "--set-secrets=API_KEY=${_API_KEY_SECRET}:latest,JWT_SECRET=${_JWT_SECRET_NAME}:latest")
	assert.Contains(t, deployJoined, "--startup-probe=httpGet.path=/ready,httpGet.port=8080")
	assert.Contains(t, deployJoined, "--liveness-probe=httpGet.path=/health,httpGet.port=8080")

	// Verificar que no haya secretos inyectados por --set-env-vars
	for _, arg := range deployArgs {
		if strings.HasPrefix(arg, "--set-env-vars=") {
			assert.NotContains(t, arg, "API_KEY=")
			assert.NotContains(t, arg, "JWT_SECRET=")
		}
	}
}
