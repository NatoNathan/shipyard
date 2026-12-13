package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPackageValidate_EcosystemSettings(t *testing.T) {
	tests := []struct {
		name    string
		pkg     Package
		wantErr string
	}{
		{
			name: "valid custom",
			pkg: Package{Name: "a", Path: "apps/a", Ecosystem: EcosystemCustom, Custom: &CustomOptions{Files: []VersionFile{
				{Path: "VERSION"},
				{Path: "build.gradle", Pattern: `versionName "(?P<version>[^"]+)"`},
			}}},
		},
		{
			name:    "pattern without version group",
			pkg:     Package{Name: "a", Path: "a", Ecosystem: EcosystemCustom, Custom: &CustomOptions{Files: []VersionFile{{Path: "f", Pattern: `v(\d+)`}}}},
			wantErr: "no named group",
		},
		{
			name:    "invalid regex",
			pkg:     Package{Name: "a", Path: "a", ExtraFiles: []VersionFile{{Path: "f", Pattern: `(?P<version>`}}},
			wantErr: "invalid pattern",
		},
		{
			name:    "path escapes repository",
			pkg:     Package{Name: "a", Path: "a", ExtraFiles: []VersionFile{{Path: "../../etc/passwd"}}},
			wantErr: "inside the repository",
		},
		{
			name:    "absolute path",
			pkg:     Package{Name: "a", Path: "a", ExtraFiles: []VersionFile{{Path: "/etc/passwd"}}},
			wantErr: "inside the repository",
		},
		{
			name: "sibling path inside repo is fine",
			pkg:  Package{Name: "a", Path: "a", ExtraFiles: []VersionFile{{Path: "../docs/install.md"}}},
		},
		{
			name:    "bad replace mode",
			pkg:     Package{Name: "a", Path: "a", ExtraFiles: []VersionFile{{Path: "f", Replace: "some"}}},
			wantErr: "replace must be",
		},
		{
			name:    "docker block on wrong ecosystem",
			pkg:     Package{Name: "a", Path: "a", Ecosystem: EcosystemNPM, Docker: &DockerOptions{}},
			wantErr: "only valid for ecosystem",
		},
		{
			name:    "custom block on wrong ecosystem",
			pkg:     Package{Name: "a", Path: "a", Ecosystem: EcosystemGo, Custom: &CustomOptions{}},
			wantErr: "only valid for ecosystem",
		},
		{
			name:    "bad docker arg name",
			pkg:     Package{Name: "a", Path: "a", Ecosystem: EcosystemDocker, Docker: &DockerOptions{VersionArg: "1BAD"}},
			wantErr: "not a valid ARG name",
		},
		{
			name:    "bad initial version",
			pkg:     Package{Name: "a", Path: "a", Ecosystem: EcosystemTerraform, InitialVersion: "one"},
			wantErr: "invalid initialVersion",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.pkg.Validate()
			if tt.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestIsTerraform(t *testing.T) {
	assert.True(t, IsTerraform("terraform"))
	assert.True(t, IsTerraform("opentofu"))
	assert.False(t, IsTerraform("helm"))
}
