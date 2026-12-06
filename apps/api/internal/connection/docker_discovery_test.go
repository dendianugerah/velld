package connection

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestDockerConnection(t *testing.T) {
	tests := []struct {
		name, image, dbType, username, password, database, authSource string
		port                                                          int
		env                                                           []string
	}{
		{
			name: "Postgres custom settings", image: "registry.example:5000/library/postgres:16@sha256:abc",
			dbType: "postgresql", username: "app", password: "p=a s's", database: "orders", port: 5432,
			env: []string{"POSTGRES_USER=app", "POSTGRES_PASSWORD=p=a s's", "POSTGRES_DB=orders"},
		},
		{
			name: "Postgres defaults", image: "postgres",
			dbType: "postgresql", username: "postgres", database: "postgres", port: 5432,
		},
		{
			name: "Postgres database defaults to user", image: "postgis/postgis:16",
			dbType: "postgresql", username: "app", database: "app", port: 5432, env: []string{"POSTGRES_USER=app"},
		},
		{
			name: "MySQL application user", image: "mysql:8",
			dbType: "mysql", username: "app", password: "app-secret", database: "store", port: 3306,
			env: []string{"MYSQL_USER=app", "MYSQL_PASSWORD=app-secret", "MYSQL_DATABASE=store", "MYSQL_ROOT_PASSWORD=root-secret"},
		},
		{
			name: "MariaDB aliases take precedence", image: "mariadb:11",
			dbType: "mysql", username: "root", password: "root-secret", database: "store", port: 3306,
			env: []string{"MARIADB_DATABASE=store", "MYSQL_DATABASE=old", "MARIADB_ROOT_PASSWORD=root-secret"},
		},
		{
			name: "MariaDB accepts legacy MySQL variables", image: "mariadb:10",
			dbType: "mysql", username: "app", password: "app-secret", database: "store", port: 3306,
			env: []string{"MYSQL_USER=app", "MYSQL_PASSWORD=app-secret", "MYSQL_DATABASE=store"},
		},
		{
			name: "MongoDB root authenticates against admin", image: "mongo:7",
			dbType: "mongodb", username: "root", password: "mongo-secret", database: "catalog", authSource: "admin", port: 27017,
			env: []string{"MONGO_INITDB_ROOT_USERNAME=root", "MONGO_INITDB_ROOT_PASSWORD=mongo-secret", "MONGO_INITDB_DATABASE=catalog"},
		},
		{name: "Redis is not supported by this build", image: "redis:7"},
		{name: "Image name is not a substring match", image: "example/postgres-exporter:latest"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var container dockerInspect
			container.Config.Image, container.Config.Env = tc.image, tc.env
			container.State.Running, container.Name = true, "/database"
			container.HostConfig.NetworkMode = "host"
			got, found := dockerConnection("aabb", container, nil, false)
			if found != (tc.dbType != "") {
				t.Fatalf("discovered = %v, database type = %q", found, tc.dbType)
			}
			if !found {
				return
			}
			if got.ID != "aabb" || got.Name != "database" || got.Type != tc.dbType || got.Host != "127.0.0.1" || got.Port != tc.port || got.DBName != tc.database {
				t.Fatalf("unexpected public candidate: %q, %q, %q, %q, %d, %q", got.ID, got.Name, got.Type, got.Host, got.Port, got.DBName)
			}
			if got.config.Username != tc.username || got.config.Password != tc.password || got.config.MongoAuthSource != tc.authSource {
				t.Fatal("unexpected connection credentials or auth source")
			}
			encoded, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(encoded), "password") || strings.Contains(string(encoded), "username") ||
				(tc.password != "" && strings.Contains(string(encoded), tc.password)) {
				t.Fatal("discovery response exposed credentials")
			}
		})
	}
}

func TestDockerConnectionNetworkAndDuplicate(t *testing.T) {
	var container dockerInspect
	container.Config.Image, container.Name = "postgres:16", "/compose-db-1"
	container.State.Running = true
	container.NetworkSettings.Networks = map[string]dockerNetwork{
		"project_default": {NetworkID: "shared", IPAddress: "172.16.0.4", Aliases: []string{"db"}},
	}
	container.NetworkSettings.Ports = map[string][]dockerBinding{
		"5432/tcp": {{HostIP: "0.0.0.0", HostPort: "55432"}},
	}
	candidate, ok := dockerConnection("abc", container, container.NetworkSettings.Networks, true)
	if !ok || candidate.Host != "compose-db-1" || candidate.Port != 5432 {
		t.Fatal("did not prefer the shared Docker network")
	}
	if !candidate.alreadyAdded(map[string]map[dockerEndpoint]bool{"postgresql": {normalizeDockerEndpoint("DB.", 5432): true}}) {
		t.Fatal("connection at shared network alias should be excluded")
	}
	if candidate.alreadyAdded(map[string]map[dockerEndpoint]bool{"postgresql": {normalizeDockerEndpoint("db", 5433): true}}) {
		t.Fatal("different port should not be excluded")
	}
	for _, containerized := range []bool{false, true} {
		candidate, ok := dockerConnection("abc", container, nil, containerized)
		wantHost := "127.0.0.1"
		if containerized {
			wantHost = "host.docker.internal"
		}
		if !ok || candidate.Host != wantHost || candidate.Port != 55432 {
			t.Fatalf("incorrect host/port fallback for inContainer=%v", containerized)
		}
	}
	container.NetworkSettings.Ports["5432/tcp"][0].HostIP = "127.0.0.1"
	if _, ok := dockerConnection("abc", container, nil, true); ok {
		t.Fatal("host loopback port is not reachable from the API container")
	}
	container.State.Running = false
	if _, ok := dockerConnection("abc", container, nil, false); ok {
		t.Fatal("stopped container must not be discovered")
	}
}

func TestDockerScanMissingSocket(t *testing.T) {
	discovery := newDockerDiscovery([]string{filepath.Join(t.TempDir(), "docker.sock")}, "")
	candidates, hint := discovery.scan(context.Background())
	if len(candidates) != 0 || !strings.Contains(hint, "/var/run/docker.sock") {
		t.Fatalf("expected empty results and a socket hint, got %d and %q", len(candidates), hint)
	}
}

func TestDockerSocketPaths(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("DOCKER_CONFIG", "")
	t.Setenv("DOCKER_CONTEXT", "")
	runtimeDir := filepath.Join(home, "runtime")
	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)
	override := filepath.Join(home, "override.sock")
	defaults := []string{
		"/var/run/docker.sock",
		filepath.Join(home, ".docker/run/docker.sock"),
		filepath.Join(home, ".docker/desktop/docker.sock"),
		filepath.Join(home, ".orbstack/run/docker.sock"),
		filepath.Join(home, ".colima/default/docker.sock"),
		filepath.Join(home, ".colima/docker.sock"),
		filepath.Join(home, ".rd/docker.sock"),
		filepath.Join(runtimeDir, "podman/podman.sock"),
		"/run/podman/podman.sock",
		filepath.Join(home, ".local/share/containers/podman/machine/podman.sock"),
		filepath.Join(home, ".local/share/containers/podman/machine/podman-machine-default/podman.sock"),
		filepath.Join(home, ".lima/default/sock/docker.sock"),
		filepath.Join("/run/user", strconv.Itoa(os.Getuid()), "docker.sock"),
	}
	for _, host := range []string{"unix://" + override, "tcp://localhost:2375", "unix://", ""} {
		t.Setenv("DOCKER_HOST", host)
		want := defaults
		if host == "unix://"+override {
			want = append([]string{override}, defaults...)
		}
		if got := dockerSocketPaths(); !slices.Equal(got, want) {
			t.Errorf("DOCKER_HOST=%q: paths = %v, want %v", host, got, want)
		}
	}
}

func TestDockerSocketContext(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("DOCKER_CONTEXT", "")
	t.Setenv("DOCKER_CONFIG", "")
	t.Setenv("DOCKER_HOST", "unix:///custom/docker.sock")
	dir := filepath.Join(home, ".docker")
	write := func(path, data string) {
		path = filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("config.json", `{"currentContext":"custom"}`)
	write("contexts/meta/a/meta.json", `{"Name":"remote","Endpoints":{"docker":{"Host":"ssh://remote"}}}`)
	write("contexts/meta/b/meta.json", `{"Name":"custom","Endpoints":{"docker":{"Host":"unix:///context/docker.sock"}}}`)
	if got := dockerSocketPaths(); !slices.Equal(got[:3], []string{"/custom/docker.sock", "/context/docker.sock", "/var/run/docker.sock"}) {
		t.Fatalf("incorrect socket precedence: %v", got)
	}
	t.Setenv("DOCKER_CONTEXT", "remote")
	if got := dockerSocketPaths(); !slices.Equal(got[:2], []string{"/custom/docker.sock", "/var/run/docker.sock"}) {
		t.Fatalf("non-Unix context should be ignored: %v", got)
	}
}

func TestDockerSocketFallback(t *testing.T) {
	dir := t.TempDir()
	start := func(name string, handler http.HandlerFunc) string {
		socket := filepath.Join(dir, name)
		listener, err := net.Listen("unix", socket)
		if err != nil {
			t.Fatal(err)
		}
		server := &http.Server{Handler: handler}
		t.Cleanup(func() {
			_ = server.Close()
			_ = listener.Close()
		})
		go server.Serve(listener)
		return socket
	}
	notDocker := start("other.sock", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("not Docker"))
	})
	first := start("first.sock", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/_ping":
			_, _ = w.Write([]byte("OK"))
		case "/containers/json":
			_, _ = w.Write([]byte(`[{"Id":"abc","Image":"postgres:16"}]`))
		case "/containers/abc/json":
			_, _ = w.Write([]byte(`{"Name":"/first","Config":{"Image":"postgres:16"},"State":{"Running":true},"HostConfig":{"NetworkMode":"host"}}`))
		default:
			http.NotFound(w, r)
		}
	})
	last := start("last.sock", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/_ping" {
			_, _ = w.Write([]byte("OK"))
		} else {
			_, _ = w.Write([]byte("[]"))
		}
	})
	discovery := newDockerDiscovery([]string{filepath.Join(dir, "missing.sock"), notDocker, first, last}, "")
	candidates, hint := discovery.scan(context.Background())
	if hint != "" || len(candidates) != 1 || candidates[0].Name != "first" {
		t.Fatalf("expected one database on the first Docker socket, got %d candidates and hint %q", len(candidates), hint)
	}
}

func TestDockerDiscoverySkipsVelldManagedContainers(t *testing.T) {
	for _, label := range []string{"velld.managed", "velld.backup-branch", "velld.restore-check", "velld.pg18-rehearsal"} {
		t.Run(label, func(t *testing.T) {
			var container dockerInspect
			container.Config.Image = "postgres:18"
			container.Config.Labels = map[string]string{label: "true"}
			container.State.Running = true
			container.Name = "/velld-test-shop-a1b2c3"
			container.HostConfig.NetworkMode = "host"
			if _, ok := dockerConnection("cid", container, nil, false); ok {
				t.Fatalf("expected container with %s=true to be excluded from discovery", label)
			}
		})
	}
}
