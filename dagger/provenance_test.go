package main

import "testing"

func TestParseProviderEnv(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    map[string]string
		wantErr bool
	}{
		{
			name:  "keeps allowed keys",
			input: "GITHUB_REPOSITORY=NatoNathan/shipyard\nGITHUB_REF=refs/tags/v1.2.3\n",
			want: map[string]string{
				"GITHUB_REPOSITORY": "NatoNathan/shipyard",
				"GITHUB_REF":        "refs/tags/v1.2.3",
			},
		},
		{
			name:  "drops unknown keys such as tokens",
			input: "GITHUB_TOKEN=secret\nGITHUB_SHA=abc123\n",
			want:  map[string]string{"GITHUB_SHA": "abc123"},
		},
		{
			name:  "keeps everything after the first equals sign",
			input: "GITHUB_WORKFLOW_REF=o/r/.github/workflows/release.yml@refs/tags/v1=2\n",
			want:  map[string]string{"GITHUB_WORKFLOW_REF": "o/r/.github/workflows/release.yml@refs/tags/v1=2"},
		},
		{
			name:  "skips blank lines",
			input: "\n\nRUNNER_ENVIRONMENT=github-hosted\n\n",
			want:  map[string]string{"RUNNER_ENVIRONMENT": "github-hosted"},
		},
		{
			name:    "rejects malformed lines",
			input:   "GITHUB_SHA\n",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseProviderEnv(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
			for k, v := range tt.want {
				if got[k] != v {
					t.Errorf("%s = %q, want %q", k, got[k], v)
				}
			}
		})
	}
}
