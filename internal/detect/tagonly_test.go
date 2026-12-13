package detect

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/NatoNathan/shipyard/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDetectPackages_DockerAndTerraform(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"services/api/go.mod":       "module example.com/api\n",
		"services/api/Dockerfile":   "FROM alpine\n", // claimed by the Go package
		"services/proxy/Dockerfile": "FROM nginx\n",
		"modules/vpc/main.tf":       "",
		"modules/vpc/variables.tf":  "",
		"modules/dns/main.tofu":     "",
		"modules/dns/outputs.tf":    "",
		"infra/prod/main.tf":        "terraform {\n  backend \"s3\" {}\n}\n",
		"infra/prod/variables.tf":   "",
	}
	for name, content := range files {
		p := filepath.Join(root, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
		require.NoError(t, os.WriteFile(p, []byte(content), 0o644))
	}

	pkgs, err := DetectPackages(root)
	require.NoError(t, err)

	byPath := map[string]config.Package{}
	for _, p := range pkgs {
		byPath[p.Path] = p
	}
	assert.Equal(t, config.EcosystemGo, byPath["./services/api"].Ecosystem)
	assert.Equal(t, config.EcosystemDocker, byPath["./services/proxy"].Ecosystem)
	assert.Equal(t, "proxy", byPath["./services/proxy"].Name)
	assert.Equal(t, config.EcosystemTerraform, byPath["./modules/vpc"].Ecosystem)
	assert.Equal(t, config.EcosystemOpenTofu, byPath["./modules/dns"].Ecosystem)
	_, hasRootConfig := byPath["./infra/prod"]
	assert.False(t, hasRootConfig, "root configurations are not modules")
	assert.Len(t, pkgs, 4)
}
