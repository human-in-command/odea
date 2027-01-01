package internal_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

type composeFile struct {
	Services map[string]composeService `yaml:"services"`
}

type composeService struct {
	Image       string              `yaml:"image"`
	Build       *composeBuild       `yaml:"build"`
	User        string              `yaml:"user"`
	Entrypoint  stringOrSlice       `yaml:"entrypoint"`
	Command     stringOrSlice       `yaml:"command"`
	Healthcheck *composeHealthcheck `yaml:"healthcheck"`
}

type composeBuild struct {
	Context    string `yaml:"context"`
	Dockerfile string `yaml:"dockerfile"`
}

type composeHealthcheck struct {
	Disable bool `yaml:"disable"`
}

type stringOrSlice []string

func (s *stringOrSlice) UnmarshalYAML(value *yaml.Node) error {
	switch value.Kind {
	case yaml.ScalarNode:
		var single string
		if err := value.Decode(&single); err != nil {
			return err
		}
		*s = stringOrSlice{single}
		return nil
	case yaml.SequenceNode:
		var items []string
		if err := value.Decode(&items); err != nil {
			return err
		}
		*s = stringOrSlice(items)
		return nil
	default:
		return nil
	}
}

func loadComposeFile(t *testing.T, relPath string) composeFile {
	t.Helper()
	root, err := repositoryRoot()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relPath)))
	if err != nil {
		t.Fatalf("read %s: %v", relPath, err)
	}
	var parsed composeFile
	if err := yaml.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("parse %s: %v", relPath, err)
	}
	return parsed
}

func hasUnoverridableDockerHubImage(image string) bool {
	trimmed := strings.TrimSpace(image)
	if trimmed == "" {
		return true
	}
	if strings.HasPrefix(trimmed, "${ODEA_") && strings.Contains(trimmed, ":-") && strings.HasSuffix(trimmed, "}") {
		return false
	}
	firstSlash := strings.IndexByte(trimmed, '/')
	if firstSlash < 0 {
		return true
	}
	registry := strings.ToLower(trimmed[:firstSlash])
	switch registry {
	case "docker.io", "index.docker.io", "registry-1.docker.io":
		return true
	}
	return !strings.ContainsAny(registry, ".:")
}

func TestHasUnoverridableDockerHubImage(t *testing.T) {
	t.Parallel()
	cases := []struct {
		image string
		want  bool
	}{
		{image: "", want: true},
		{image: "alpine:3.21", want: true},
		{image: "postgres:17-alpine", want: true},
		{image: "library/postgres:17-alpine", want: true},
		{image: "docker.io/library/postgres:17-alpine", want: true},
		{image: "index.docker.io/library/alpine:3.21", want: true},
		{image: "registry-1.docker.io/library/alpine:3.21", want: true},
		{image: "${ODEA_POSTGRES_IMAGE:-postgres:17-alpine}", want: false},
		{image: "${ODEA_IMAGE:-ghcr.io/human-in-command/odea:latest}", want: false},
		{image: "ghcr.io/human-in-command/odea:latest", want: false},
		{image: "cgr.dev/chainguard/minio@sha256:abc", want: false},
		{image: "public.ecr.aws/docker/library/postgres:17-alpine", want: false},
	}
	for _, tc := range cases {
		if got := hasUnoverridableDockerHubImage(tc.image); got != tc.want {
			t.Errorf("hasUnoverridableDockerHubImage(%q) = %v, want %v", tc.image, got, tc.want)
		}
	}
}

func TestComposeFilesAvoidUnoverridableDockerHubImages(t *testing.T) {
	t.Parallel()

	specs := []struct {
		path        string
		initService string
	}{
		{path: "docker-compose.yml", initService: "bootstrap"},
		{path: "deploy/docker-compose.prod.yml", initService: "minio-init"},
	}

	for _, spec := range specs {
		t.Run(spec.path, func(t *testing.T) {
			t.Parallel()
			cfg := loadComposeFile(t, spec.path)

			for name, svc := range cfg.Services {
				if hasUnoverridableDockerHubImage(svc.Image) {
					t.Errorf("%s service %q has unoverridable Docker Hub image %q", spec.path, name, svc.Image)
				}
			}

			postgresSvc, ok := cfg.Services["postgres"]
			if !ok {
				t.Fatalf("%s missing postgres service", spec.path)
			}
			const wantPG = "${ODEA_POSTGRES_IMAGE:-postgres:17-alpine}"
			if postgresSvc.Image != wantPG {
				t.Errorf("%s postgres image = %q, want %q", spec.path, postgresSvc.Image, wantPG)
			}

			odeaSvc, ok := cfg.Services["odea"]
			if !ok {
				t.Fatalf("%s missing odea service", spec.path)
			}
			initSvc, ok := cfg.Services[spec.initService]
			if !ok {
				t.Fatalf("%s missing %s service", spec.path, spec.initService)
			}

			if initSvc.Image != odeaSvc.Image {
				t.Errorf("%s %s image = %q, want odea image %q", spec.path, spec.initService, initSvc.Image, odeaSvc.Image)
			}
			if initSvc.Build == nil || odeaSvc.Build == nil || *initSvc.Build != *odeaSvc.Build {
				t.Errorf("%s %s build = %+v, want odea build %+v", spec.path, spec.initService, initSvc.Build, odeaSvc.Build)
			}
			if initSvc.User != "0:0" {
				t.Errorf("%s %s user = %q, want \"0:0\"", spec.path, spec.initService, initSvc.User)
			}
			if len(initSvc.Entrypoint) != 1 || initSvc.Entrypoint[0] != "/bin/sh" {
				t.Errorf("%s %s entrypoint = %v, want [/bin/sh]", spec.path, spec.initService, initSvc.Entrypoint)
			}
			if len(initSvc.Command) < 3 || initSvc.Command[0] != "-eu" || initSvc.Command[1] != "-c" || strings.TrimSpace(initSvc.Command[2]) == "" {
				t.Errorf("%s %s command = %v, want [-eu -c <script>]", spec.path, spec.initService, initSvc.Command)
			}
			if initSvc.Healthcheck == nil || !initSvc.Healthcheck.Disable {
				t.Errorf("%s %s healthcheck.disable = false, want true", spec.path, spec.initService)
			}
		})
	}
}

func TestComposeFilesReachTheirOwnServices(t *testing.T) {
	t.Parallel()
	root, err := repositoryRoot()
	if err != nil {
		t.Fatal(err)
	}
	wanted := map[string][]string{
		"docker-compose.yml": {
			"aliases: [odea-postgres]", "aliases: [odea-minio]",
			"ODEA_POSTGRES_HOST: odea-postgres\n", "ODEA_S3_ENDPOINT: odea-minio:9000\n",
		},
		"deploy/docker-compose.prod.yml": {
			"aliases: [odea-postgres]", "aliases: [odea-minio]",
			"@odea-postgres:5432/", "&require_auth=scram-sha-256\n", "ODEA_S3_ENDPOINT: odea-minio:9000\n",
		},
		"server/deploy/docker-compose.solo.yml": {
			"aliases: [odea-postgres]", "aliases: [odea-minio]",
			"@odea-postgres:5432/", "&require_auth=scram-sha-256\n", "ODEA_S3_ENDPOINT: odea-minio:9000\n",
		},
		"server/deploy/docker-compose.cluster.yml": {
			"aliases: [odea-valkey]", "ODEA_VALKEY_ADDR: odea-valkey:6379\n",
			"aliases: [odea-postgres]", "aliases: [odea-minio]",
			"@odea-postgres:5432/", "&require_auth=scram-sha-256\n", "ODEA_S3_ENDPOINT: odea-minio:9000\n",
		},
		"deploy/docker-entrypoint-go.sh": {"?sslmode=disable&require_auth=scram-sha-256\""},
	}
	for path, fragments := range wanted {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			t.Fatal(err)
		}
		for _, fragment := range fragments {
			if !strings.Contains(string(raw), fragment) {
				t.Errorf("%s does not contain %q", path, fragment)
			}
		}
	}
}
