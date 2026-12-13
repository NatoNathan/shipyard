package main

// Platform represents a target OS and architecture for building
type Platform struct {
	OS   string
	Arch string
}

// SupportedPlatforms lists all platforms to build for
var SupportedPlatforms = []Platform{
	{OS: "linux", Arch: "amd64"},
	{OS: "linux", Arch: "arm64"},
	{OS: "darwin", Arch: "amd64"},
	{OS: "darwin", Arch: "arm64"},
	{OS: "windows", Arch: "amd64"},
}

// BuildInfo contains version metadata to embed in binaries
type BuildInfo struct {
	Version string
	Commit  string
	Date    string
}

// Container images are pinned by multi-arch index digest so a re-tagged or
// compromised upstream image can't change what runs in the release pipeline,
// which holds write tokens. The tag is kept for readability; the digest wins.
// Update both together, e.g. with `docker buildx imagetools inspect <tag>`.
const (
	GoImage     = "golang:1.26.12-alpine@sha256:d8fb4fff81351d1107e8cf6e1e542e556dcb78bb55e70631c65813e4a4e685dd"
	GoImageCGO  = "golang:1.26.12@sha256:5f240956f965ebed294243ca174e775f8357e25d3a7bce8923d69c0909b08f7f"
	AlpineImage = "alpine:3.25@sha256:69447917796609cfd4bc55d0e4989e311549510ca3c5ee4eb768e25dce5f78bc"
	GitImage    = "alpine/git:2.56.1@sha256:e4b3f90659bd0bb4f68a3ebbefe976ec5d7b65e9299ec7f11448ecb876b719ec"
	NodeImage   = "node:24-alpine@sha256:0b019592717d952c939500c73f855a8441f7b6d0b9ad4b4cdcaf086c7de477c4"
)

const (
	GolangCILintVersion = "v2.12.2"
	GosecVersion        = "v2.27.1"
	GovulncheckVersion  = "v1.3.0"
)
