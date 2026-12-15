package main

import (
	"context"
	"fmt"
	"strings"

	"dagger/readwillbe/internal/dagger"

	"golang.org/x/sync/errgroup"
)

type Readwillbe struct{}

func (m *Readwillbe) gitVersion(ctx context.Context, git *dagger.Directory) (string, error) {
	if git == nil {
		return "dev", nil
	}
	out, err := dag.Container().
		From("alpine/git:latest").
		WithMountedDirectory("/src/.git", git).
		WithWorkdir("/src").
		WithExec([]string{"git", "describe", "--tags", "--always"}).
		Stdout(ctx)
	if err != nil {
		return "dev", nil
	}
	return strings.TrimSpace(out), nil
}

func (m *Readwillbe) Version(
	ctx context.Context,
	// +optional
	// +defaultPath="/.git"
	git *dagger.Directory,
) (string, error) {
	return m.gitVersion(ctx, git)
}

func (m *Readwillbe) Build(
	ctx context.Context,
	source *dagger.Directory,
	// +optional
	// +defaultPath="/.git"
	git *dagger.Directory,
	// +optional
	version string,
) (*dagger.Container, error) {
	if version == "" {
		v, err := m.gitVersion(ctx, git)
		if err != nil {
			return nil, fmt.Errorf("version detection failed: %w", err)
		}
		version = v
	}

	templSource := m.TemplGenerate(source)
	assetsDir := m.BuildAssets(source)
	buildSource := templSource.WithDirectory("static", assetsDir)

	return m.BuildBinary(buildSource, version), nil
}

func (m *Readwillbe) Lint(ctx context.Context, source *dagger.Directory) (string, error) {
	templSource := m.TemplGenerate(source)
	return m.lintSource(ctx, templSource)
}

func (m *Readwillbe) lintSource(ctx context.Context, source *dagger.Directory) (string, error) {
	return dag.Container().
		From("golangci/golangci-lint:v2.13.1-alpine@sha256:f5e7bd15e2dce6f78f976acc07075f3208ce1a39b78f245f1ea984b2a39d105c").
		WithEnvVariable("GOCACHE", "/go-build-cache").
		WithEnvVariable("GOMODCACHE", "/go-mod-cache").
		WithEnvVariable("GOLANGCI_LINT_CACHE", "/golangci-lint-cache").
		WithMountedCache("/go-build-cache", dag.CacheVolume("go-build-cache")).
		WithMountedCache("/go-mod-cache", dag.CacheVolume("go-mod-cache")).
		WithMountedCache("/golangci-lint-cache", dag.CacheVolume("golangci-lint-cache")).
		WithDirectory("/app", source).
		WithWorkdir("/app").
		WithExec([]string{"golangci-lint", "run", "./..."}).
		Stdout(ctx)
}

func (m *Readwillbe) Typecheck(ctx context.Context, source *dagger.Directory) (string, error) {
	return dag.Container().
		From("ghcr.io/jwhumphries/frontend:latest").
		WithMountedCache("/root/.bun/install/cache", dag.CacheVolume("bun-cache")).
		WithDirectory("/app", source).
		WithWorkdir("/app/frontend").
		WithExec([]string{"bun", "install"}).
		WithExec([]string{"bun", "run", "typecheck"}).
		Stdout(ctx)
}

func (m *Readwillbe) PrettierCheck(ctx context.Context, source *dagger.Directory) (string, error) {
	return dag.Container().
		From("ghcr.io/jwhumphries/frontend:latest").
		WithMountedCache("/root/.bun/install/cache", dag.CacheVolume("bun-cache")).
		WithDirectory("/app", source).
		WithWorkdir("/app/frontend").
		WithExec([]string{"bun", "install"}).
		WithExec([]string{"bun", "run", "format:check"}).
		Stdout(ctx)
}

// PrettierFix runs `prettier --write .` in the frontend container and exports the rewritten tree.
func (m *Readwillbe) PrettierFix(source *dagger.Directory) *dagger.Directory {
	return dag.Container().
		From("ghcr.io/jwhumphries/frontend:latest").
		WithMountedCache("/root/.bun/install/cache", dag.CacheVolume("bun-cache")).
		WithDirectory("/app", source).
		WithWorkdir("/app/frontend").
		WithExec([]string{"bun", "install"}).
		WithExec([]string{"bun", "run", "format"}).
		Directory("/app")
}

// EslintCheck runs the frontend lint script in the frontend container.
func (m *Readwillbe) EslintCheck(ctx context.Context, source *dagger.Directory) (string, error) {
	return dag.Container().
		From("ghcr.io/jwhumphries/frontend:latest").
		WithMountedCache("/root/.bun/install/cache", dag.CacheVolume("bun-cache")).
		WithDirectory("/app", source).
		WithWorkdir("/app/frontend").
		WithExec([]string{"bun", "install"}).
		WithExec([]string{"bun", "run", "lint"}).
		Stdout(ctx)
}

// FrontendTest runs the frontend vitest suite in the frontend container.
func (m *Readwillbe) FrontendTest(ctx context.Context, source *dagger.Directory) (string, error) {
	return dag.Container().
		From("ghcr.io/jwhumphries/frontend:latest").
		WithMountedCache("/root/.bun/install/cache", dag.CacheVolume("bun-cache")).
		WithDirectory("/app", source).
		WithWorkdir("/app/frontend").
		WithExec([]string{"bun", "install"}).
		WithExec([]string{"bun", "run", "test"}).
		Stdout(ctx)
}

func (m *Readwillbe) Test(ctx context.Context, source *dagger.Directory) (string, error) {
	templSource := m.TemplGenerate(source)
	return m.testSource(ctx, templSource)
}

func (m *Readwillbe) testSource(ctx context.Context, source *dagger.Directory) (string, error) {
	return dag.Container().
		From("golang:1.27-alpine@sha256:4c9fe60190a2a3350ddc51de80d0224b8a6698d12bdfc999fee45ea9d6c46dbc").
		WithEnvVariable("GOCACHE", "/go-build-cache").
		WithEnvVariable("GOMODCACHE", "/go-mod-cache").
		WithMountedCache("/go-build-cache", dag.CacheVolume("go-build-cache")).
		WithMountedCache("/go-mod-cache", dag.CacheVolume("go-mod-cache")).
		WithDirectory("/app", source).
		WithWorkdir("/app").
		WithExec([]string{"go", "test", "-v", "./..."}).
		Stdout(ctx)
}

// Check runs lint, typecheck, test, prettier-check, eslint-check and frontend-test in
// parallel within a single Dagger session.
//
// This deviates from the style-guides ci/ pattern (which uses separate
// GitHub Actions jobs per task). The parallel approach is faster locally
// and in CI because it shares one Dagger engine init and module cache.
// The trade-off is coarser-grained status reporting in the GitHub UI.
func (m *Readwillbe) Check(ctx context.Context, source *dagger.Directory) (string, error) {
	g, ctx := errgroup.WithContext(ctx)

	g.Go(func() error {
		_, err := m.Lint(ctx, source)
		return err
	})
	g.Go(func() error {
		_, err := m.Typecheck(ctx, source)
		return err
	})
	g.Go(func() error {
		_, err := m.Test(ctx, source)
		return err
	})
	g.Go(func() error {
		_, err := m.PrettierCheck(ctx, source)
		return err
	})
	g.Go(func() error {
		_, err := m.EslintCheck(ctx, source)
		return err
	})
	g.Go(func() error {
		_, err := m.FrontendTest(ctx, source)
		return err
	})

	if err := g.Wait(); err != nil {
		return "", fmt.Errorf("check failed: %w", err)
	}
	return "All checks passed", nil
}

// BuildAssets compiles both CSS (Tailwind) and React/TypeScript in one step
func (m *Readwillbe) BuildAssets(source *dagger.Directory) *dagger.Directory {
	return dag.Container().
		From("ghcr.io/jwhumphries/frontend:latest").
		WithMountedCache("/root/.bun/install/cache", dag.CacheVolume("bun-cache")).
		WithDirectory("/app", source).
		WithWorkdir("/app/frontend").
		WithExec([]string{"bun", "install"}).
		WithExec([]string{"bun", "run", "build"}).    // CSS
		WithExec([]string{"bun", "run", "build:js"}). // React
		Directory("/app/static")
}

func (m *Readwillbe) TemplGenerate(source *dagger.Directory) *dagger.Directory {
	return dag.Container().
		From("golang:1.27-alpine@sha256:4c9fe60190a2a3350ddc51de80d0224b8a6698d12bdfc999fee45ea9d6c46dbc").
		WithEnvVariable("GOCACHE", "/go-build-cache").
		WithEnvVariable("GOMODCACHE", "/go-mod-cache").
		WithMountedCache("/go-build-cache", dag.CacheVolume("go-build-cache")).
		WithMountedCache("/go-mod-cache", dag.CacheVolume("go-mod-cache")).
		WithExec([]string{"apk", "add", "--no-cache", "git"}).
		WithDirectory("/app", source).
		WithWorkdir("/app").
		// Install the templ CLI at the exact version pinned in go.mod so the
		// generated code always matches the templ runtime library.
		WithExec([]string{"sh", "-c", "go install github.com/a-h/templ/cmd/templ@$(go list -m -f '{{.Version}}' github.com/a-h/templ)"}).
		WithExec([]string{"templ", "generate"}).
		Directory("/app")
}

func (m *Readwillbe) BuildBinary(source *dagger.Directory, version string) *dagger.Container {
	return dag.Container().
		From("golang:1.27-alpine@sha256:4c9fe60190a2a3350ddc51de80d0224b8a6698d12bdfc999fee45ea9d6c46dbc").
		WithDirectory("/app", source).
		WithWorkdir("/app").
		WithEnvVariable("GOCACHE", "/go-build-cache").
		WithEnvVariable("GOMODCACHE", "/go-mod-cache").
		WithMountedCache("/go-build-cache", dag.CacheVolume("go-build-cache")).
		WithMountedCache("/go-mod-cache", dag.CacheVolume("go-mod-cache")).
		WithExec([]string{
			"go", "build",
			"-ldflags", "-X github.com/jwhumphries/readwillbe/version.Version=" + version,
			"-o", "/readwillbe",
			"./cmd/readwillbe/",
		})
}

func (m *Readwillbe) Release(
	ctx context.Context,
	source *dagger.Directory,
	// +optional
	// +defaultPath="/.git"
	git *dagger.Directory,
	// +optional
	version string,
) (*dagger.Container, error) {
	if _, err := m.Check(ctx, source); err != nil {
		return nil, fmt.Errorf("release blocked: pre-release checks failed: %w", err)
	}

	binaryContainer, err := m.Build(ctx, source, git, version)
	if err != nil {
		return nil, err
	}
	binary := binaryContainer.File("/readwillbe")

	return dag.Container().
		From("alpine:3.23").
		WithExec([]string{"apk", "add", "--no-cache", "tzdata", "ca-certificates"}).
		WithFile("/usr/local/bin/readwillbe", binary).
		WithExec([]string{"sh", "-c", "echo 'nonroot:x:10001:10001:NonRoot User:/:/sbin/nologin' >> /etc/passwd"}).
		WithEnvVariable("TZ", "America/New_York").
		WithEnvVariable("PORT", ":8080").
		WithExposedPort(8080).
		WithUser("10001").
		WithEntrypoint([]string{"/usr/local/bin/readwillbe"}), nil
}

func (m *Readwillbe) Fmt(source *dagger.Directory) *dagger.Directory {
	return dag.Container().
		From("golang:1.27-alpine@sha256:4c9fe60190a2a3350ddc51de80d0224b8a6698d12bdfc999fee45ea9d6c46dbc").
		WithEnvVariable("GOCACHE", "/go-build-cache").
		WithEnvVariable("GOMODCACHE", "/go-mod-cache").
		WithMountedCache("/go-build-cache", dag.CacheVolume("go-build-cache")).
		WithMountedCache("/go-mod-cache", dag.CacheVolume("go-mod-cache")).
		WithExec([]string{"go", "install", "golang.org/x/tools/cmd/goimports@latest"}).
		WithDirectory("/app", source).
		WithWorkdir("/app").
		WithExec([]string{"sh", "-c", "find . -name '*.go' -not -path './.dagger/internal/*' -not -name '*_templ.go' | xargs goimports -w"}).
		Directory("/app")
}
