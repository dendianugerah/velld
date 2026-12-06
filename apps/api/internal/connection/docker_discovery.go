package connection

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/dendianugerah/velld/internal/dockerapi"
)

type dockerDiscovery struct {
	clients      []*http.Client
	selfHostname string
}

func dockerSocketPaths() []string {
	var paths []string
	home, _ := os.UserHomeDir()
	paths = appendDockerSocket(paths, os.Getenv("DOCKER_HOST"))
	paths = appendDockerSocket(paths, dockerContextHost(home))
	paths = append(paths, dockerapi.DefaultSocket)
	if home != "" {
		paths = append(paths,
			filepath.Join(home, ".docker", "run", "docker.sock"),
			filepath.Join(home, ".docker", "desktop", "docker.sock"),
			filepath.Join(home, ".orbstack", "run", "docker.sock"),
			filepath.Join(home, ".colima", "default", "docker.sock"),
			filepath.Join(home, ".colima", "docker.sock"),
			filepath.Join(home, ".rd", "docker.sock"),
		)
	}
	if runtimeDir := os.Getenv("XDG_RUNTIME_DIR"); runtimeDir != "" {
		paths = append(paths, filepath.Join(runtimeDir, "podman", "podman.sock"))
	}
	paths = append(paths, "/run/podman/podman.sock")
	if home != "" {
		machine := filepath.Join(home, ".local", "share", "containers", "podman", "machine")
		paths = append(paths,
			filepath.Join(machine, "podman.sock"),
			filepath.Join(machine, "podman-machine-default", "podman.sock"),
			filepath.Join(home, ".lima", "default", "sock", "docker.sock"),
		)
	}
	if uid := os.Getuid(); uid >= 0 {
		paths = append(paths, filepath.Join("/run/user", strconv.Itoa(uid), "docker.sock"))
	}
	seen := make(map[string]bool, len(paths))
	unique := paths[:0]
	for _, path := range paths {
		if !seen[path] {
			unique = append(unique, path)
			seen[path] = true
		}
	}
	return unique
}

func appendDockerSocket(paths []string, host string) []string {
	if socket, ok := strings.CutPrefix(host, "unix://"); ok && socket != "" {
		return append(paths, socket)
	}
	return paths
}

func dockerContextHost(home string) string {
	dir := os.Getenv("DOCKER_CONFIG")
	if dir == "" {
		if home == "" {
			return ""
		}
		dir = filepath.Join(home, ".docker")
	}
	name := os.Getenv("DOCKER_CONTEXT")
	if name == "" {
		var config struct{ CurrentContext string }
		if data, err := os.ReadFile(filepath.Join(dir, "config.json")); err != nil || json.Unmarshal(data, &config) != nil {
			return ""
		}
		name = config.CurrentContext
	}
	if name == "" || name == "default" {
		return ""
	}
	files, _ := filepath.Glob(filepath.Join(dir, "contexts", "meta", "*", "meta.json"))
	for _, file := range files {
		var meta struct {
			Name      string
			Endpoints map[string]struct{ Host string }
		}
		if data, err := os.ReadFile(file); err == nil && json.Unmarshal(data, &meta) == nil && meta.Name == name {
			return meta.Endpoints["docker"].Host
		}
	}
	return ""
}

func newDockerDiscovery(sockets []string, selfHostname string) *dockerDiscovery {
	d := &dockerDiscovery{selfHostname: selfHostname}
	for _, socket := range sockets {
		d.clients = append(d.clients, dockerapi.NewClient(socket, 5*time.Second))
	}
	return d
}

type dockerInspect = dockerapi.Inspect
type dockerEndpoint = dockerapi.Endpoint
type dockerNetwork = dockerapi.Network
type dockerBinding = dockerapi.PortBinding

type dockerCandidate struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Type   string `json:"type"`
	Host   string `json:"host"`
	Port   int    `json:"port"`
	DBName string `json:"database"`

	config    ConnectionConfig
	endpoints []dockerEndpoint
}

func dockerImage(image string) (dbType string, port int) {
	dbType, port = dockerapi.DatabaseImage(dockerapi.ImageName(image))
	if dbType == "mariadb" {
		dbType = "mysql"
	}
	return dbType, port
}

func isVelldManagedContainer(labels map[string]string) bool {
	return labels[dockerapi.ManagedLabel] == "true" ||
		labels["velld.backup-branch"] == "true" ||
		labels[dockerapi.RestoreCheckLabel] == "true" ||
		labels["velld.pg18-rehearsal"] == "true"
}

func dockerConnection(id string, container dockerInspect, ownNetworks map[string]dockerNetwork, inContainer bool) (dockerCandidate, bool) {
	if isVelldManagedContainer(container.Config.Labels) {
		return dockerCandidate{}, false
	}
	dbType, port := dockerImage(container.Config.Image)
	if dbType == "" || !container.State.Running {
		return dockerCandidate{}, false
	}

	name := strings.TrimPrefix(container.Name, "/")
	endpoints := container.Endpoints(port, ownNetworks, inContainer, dockerapi.Discovery)
	if len(endpoints) == 0 {
		return dockerCandidate{}, false
	}

	env := make(map[string]string, len(container.Config.Env))
	for _, entry := range container.Config.Env {
		if key, value, ok := strings.Cut(entry, "="); ok {
			env[key] = value
		}
	}
	config := ConnectionConfig{Name: name, Type: dbType, Host: endpoints[0].Host, Port: endpoints[0].Port}
	switch dbType {
	case "postgresql":
		config.Username, config.Password = env["POSTGRES_USER"], env["POSTGRES_PASSWORD"]
		if config.Username == "" {
			config.Username = "postgres"
		}
		config.Database = env["POSTGRES_DB"]
		if config.Database == "" {
			config.Database = config.Username
		}
	case "mysql":
		if dockerapi.ImageName(container.Config.Image) == "mariadb" {
			for _, key := range []string{"USER", "PASSWORD", "DATABASE", "ROOT_PASSWORD"} {
				if value := env["MARIADB_"+key]; value != "" {
					env["MYSQL_"+key] = value
				}
			}
		}
		config.Username, config.Password = env["MYSQL_USER"], env["MYSQL_PASSWORD"]
		config.Database = env["MYSQL_DATABASE"]
		if config.Username == "" || config.Password == "" {
			config.Username, config.Password = "root", env["MYSQL_ROOT_PASSWORD"]
		}
	case "mongodb":
		config.Username, config.Password = env["MONGO_INITDB_ROOT_USERNAME"], env["MONGO_INITDB_ROOT_PASSWORD"]
		config.Database = env["MONGO_INITDB_DATABASE"]
		if config.Username != "" {
			config.MongoAuthSource = "admin"
		}
	}

	return dockerCandidate{
		ID: id, Name: name, Type: dbType, Host: config.Host, Port: config.Port, DBName: config.Database,
		config: config, endpoints: endpoints,
	}, true
}

func getDocker(ctx context.Context, client *http.Client, path string, dest any) (bool, error) {
	resp, err := dockerapi.Request(ctx, client, http.MethodGet, path, "", nil)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return false, nil
	}
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("Docker API returned %d", resp.StatusCode)
	}
	return true, json.NewDecoder(resp.Body).Decode(dest)
}

func pingDockerSocket(ctx context.Context, client *http.Client) bool {
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	resp, err := dockerapi.Request(ctx, client, http.MethodGet, "/_ping", "", nil)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16))
	return err == nil && resp.StatusCode == http.StatusOK && strings.TrimSpace(string(body)) == "OK"
}

func (d *dockerDiscovery) scan(ctx context.Context) ([]dockerCandidate, string) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	candidates := []dockerCandidate{}
	var client *http.Client
	for _, socketClient := range d.clients {
		if pingDockerSocket(ctx, socketClient) {
			client = socketClient
			break
		}
	}
	if client == nil {
		return candidates, "Docker is unavailable. Set DOCKER_HOST to a Unix socket or check that the API can access /var/run/docker.sock."
	}
	var containers []dockerapi.Container
	if found, err := getDocker(ctx, client, dockerapi.ContainersPath, &containers); err != nil || !found {
		return candidates, "Could not list Docker containers."
	}

	var self dockerInspect
	if d.selfHostname != "" {
		if _, err := getDocker(ctx, client, dockerapi.InspectPath(d.selfHostname), &self); err != nil {
			return candidates, "Could not read the API container's Docker networks."
		}
	}
	var hint string
	for _, container := range containers {
		if dbType, _ := dockerImage(container.Image); dbType == "" {
			continue
		}
		var details dockerInspect
		found, err := getDocker(ctx, client, dockerapi.InspectPath(container.Id), &details)
		if err != nil {
			hint = "Some Docker containers could not be inspected."
			continue
		}
		if found {
			if candidate, ok := dockerConnection(container.Id, details, self.NetworkSettings.Networks, d.selfHostname != ""); ok {
				candidates = append(candidates, candidate)
			}
		}
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].Name < candidates[j].Name })
	return candidates, hint
}

func (c dockerCandidate) alreadyAdded(connections map[string]map[dockerEndpoint]bool) bool {
	for _, endpoint := range c.endpoints {
		if connections[c.Type][normalizeDockerEndpoint(endpoint.Host, endpoint.Port)] {
			return true
		}
	}
	return false
}

func normalizeDockerEndpoint(host string, port int) dockerEndpoint {
	return dockerapi.NormalizeEndpoint(host, port)
}
