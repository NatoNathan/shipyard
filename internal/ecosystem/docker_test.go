package ecosystem

import (
	"testing"

	"github.com/NatoNathan/shipyard/internal/config"
	"github.com/NatoNathan/shipyard/pkg/semver"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func boolPtr(b bool) *bool { return &b }

const multiStage = `ARG VERSION=1.2.3
FROM golang:1.25 AS build
ARG VERSION=1.2.3
RUN go build -ldflags "-X main.version=${VERSION}" ./...

FROM gcr.io/distroless/static
LABEL org.opencontainers.image.title="api" \
      org.opencontainers.image.version="1.2.3"
`

func TestDockerReadAndUpdate(t *testing.T) {
	dir := t.TempDir()
	p := writeFile(t, dir, "Dockerfile", multiStage)
	d := NewDockerEcosystem(dir, config.DockerOptions{VersionArg: "VERSION"})

	v, err := d.ReadVersion()
	require.NoError(t, err)
	assert.Equal(t, "1.2.3", v.String())
	assert.Equal(t, []string{"Dockerfile"}, d.GetVersionFiles())

	require.NoError(t, d.UpdateVersion(semver.MustParse("1.3.0")))
	got := readFile(t, p)
	assert.NotContains(t, got, "1.2.3")
	assert.Contains(t, got, "ARG VERSION=1.3.0\nFROM")
	assert.Contains(t, got, `org.opencontainers.image.version="1.3.0"`)
	assert.Contains(t, got, "${VERSION}", "references to the ARG are untouched")
}

func TestDockerVersionSources(t *testing.T) {
	tags := &HandlerContext{TagVersion: func() (semver.Version, bool, error) {
		return semver.MustParse("4.0.0"), true, nil
	}}

	tests := []struct {
		name       string
		dockerfile string
		opts       config.DockerOptions
		want       string
		wantErr    string
	}{
		{
			name:       "no version in file falls back to tags",
			dockerfile: "FROM alpine\n",
			want:       "4.0.0",
		},
		{
			name:       "label from ARG reference is not a version",
			dockerfile: "FROM alpine\nARG VERSION\nLABEL org.opencontainers.image.version=$VERSION\n",
			want:       "4.0.0",
		},
		{
			name:       "quoted label key",
			dockerfile: "FROM alpine\nLABEL \"org.opencontainers.image.version\"=\"2.0.0\"\n",
			want:       "2.0.0",
		},
		{
			name:       "ociLabel false ignores label",
			dockerfile: "FROM alpine\nLABEL org.opencontainers.image.version=2.0.0\n",
			opts:       config.DockerOptions{OCILabel: boolPtr(false)},
			want:       "4.0.0",
		},
		{
			name:       "required label missing",
			dockerfile: "FROM alpine\n",
			opts:       config.DockerOptions{OCILabel: boolPtr(true)},
			wantErr:    "no org.opencontainers.image.version label",
		},
		{
			name:       "configured arg missing",
			dockerfile: "FROM alpine\n",
			opts:       config.DockerOptions{VersionArg: "APP_VERSION"},
			wantErr:    "no ARG APP_VERSION",
		},
		{
			name:       "arg and label disagree",
			dockerfile: "ARG VERSION=1.0.0\nFROM alpine\nLABEL org.opencontainers.image.version=1.1.0\n",
			opts:       config.DockerOptions{VersionArg: "VERSION"},
			wantErr:    "different versions",
		},
		{
			name:       "arg name is case sensitive",
			dockerfile: "arg version=9.9.9\nARG VERSION=1.0.0\nFROM alpine\n",
			opts:       config.DockerOptions{VersionArg: "VERSION"},
			want:       "1.0.0",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, dir, "Dockerfile", tt.dockerfile)
			d := NewDockerEcosystem(dir, tt.opts)
			d.SetContext(tags)
			v, err := d.ReadVersion()
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, v.String())
		})
	}
}

func TestDockerTagOnlyUpdateIsNoop(t *testing.T) {
	dir := t.TempDir()
	p := writeFile(t, dir, "Containerfile", "FROM alpine\n")
	d := NewDockerEcosystem(dir, config.DockerOptions{})
	require.NoError(t, d.UpdateVersion(semver.MustParse("1.0.0")))
	assert.Equal(t, "FROM alpine\n", readFile(t, p))
	assert.Empty(t, d.GetVersionFiles())
	assert.True(t, DetectDockerImage(dir))
}

func TestImageTags(t *testing.T) {
	tests := []struct {
		name      string
		version   string
		templates []string
		image     string
		want      []string
		wantErr   bool
	}{
		{name: "defaults", version: "1.4.2", want: []string{"1.4.2", "1.4", "1", "latest"}},
		{name: "prerelease only gets full version", version: "2.0.0-rc.1", want: []string{"2.0.0-rc.1"}},
		{name: "build metadata plus becomes dash", version: "1.4.2+build.5", templates: []string{"{{ .Version }}"}, want: []string{"1.4.2-build.5"}},
		{name: "image prefix", version: "1.4.2", templates: []string{"{{ .Version }}", "latest"}, image: "ghcr.io/acme/api", want: []string{"ghcr.io/acme/api:1.4.2", "ghcr.io/acme/api:latest"}},
		{name: "dedupes", version: "1.0.0", templates: []string{"{{ .Major }}", "1"}, want: []string{"1"}},
		{name: "invalid tag", version: "1.0.0", templates: []string{"v/{{ .Version }}"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ImageTags(semver.MustParse(tt.version), tt.templates, tt.image)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestTerraform(t *testing.T) {
	module := t.TempDir()
	writeFile(t, module, "main.tf", "resource \"null_resource\" \"x\" {}\n")
	writeFile(t, module, "variables.tf", "variable \"name\" {}\n")
	isModule, tofu := DetectTerraformModule(module)
	assert.True(t, isModule)
	assert.False(t, tofu)

	tofuModule := t.TempDir()
	writeFile(t, tofuModule, "main.tofu", "")
	writeFile(t, tofuModule, "outputs.tf", "")
	isModule, tofu = DetectTerraformModule(tofuModule)
	assert.True(t, isModule)
	assert.True(t, tofu)

	root := t.TempDir()
	writeFile(t, root, "main.tf", "terraform {\n  backend \"s3\" {\n  }\n}\n")
	writeFile(t, root, "variables.tf", "")
	isModule, _ = DetectTerraformModule(root)
	assert.False(t, isModule, "root configurations with a backend are deployed, not versioned")

	h := NewTerraformEcosystem(module)
	h.SetContext(&HandlerContext{TagVersion: func() (semver.Version, bool, error) {
		return semver.MustParse("0.3.1"), true, nil
	}})
	v, err := h.ReadVersion()
	require.NoError(t, err)
	assert.Equal(t, "0.3.1", v.String())
	require.NoError(t, h.UpdateVersion(semver.MustParse("0.4.0")))
	assert.Empty(t, h.GetVersionFiles())
}
