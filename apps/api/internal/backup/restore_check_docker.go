package backup

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"syscall"

	"github.com/dendianugerah/velld/internal/dockerapi"
)

const (
	restoreCheckLabel        = dockerapi.RestoreCheckLabel
	velldManagedLabel        = dockerapi.ManagedLabel
	velldInstallIDLabel      = "velld.install-id"
	velldBranchIDLabel       = "velld.branch-id"
	defaultComposeProject    = "velld"
	composeProjectLabel      = "com.docker.compose.project"
	composeServiceLabel      = "com.docker.compose.service"
	composeOneOffLabel       = "com.docker.compose.oneoff"
	composeContainerNumLabel = "com.docker.compose.container-number"
	composeConfigHashLabel   = "com.docker.compose.config-hash"
	composeConfigFilesLabel  = "com.docker.compose.project.config_files"
	composeWorkingDirLabel   = "com.docker.compose.project.working_dir"
)

type selfComposeInfo struct {
	network     string
	project     string
	configFiles string
	workingDir  string
}

type containerPurpose struct {
	service   string
	prefix    string
	dbName    string
	engine    string
	label     string
	installID string
	branchID  string
}

type dockerEngine struct {
	client *http.Client
}

func newDockerEngine() *dockerEngine {
	socket := dockerapi.DefaultSocket
	if path, ok := strings.CutPrefix(os.Getenv("DOCKER_HOST"), "unix://"); ok {
		socket = path
	}
	return &dockerEngine{client: dockerapi.NewClient(socket, 0)}
}

func (d *dockerEngine) do(ctx context.Context, method, path string, body, dest any) (int, error) {
	var reader io.Reader
	var contentType string
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		reader = bytes.NewReader(encoded)
		contentType = "application/json"
	}
	resp, err := dockerapi.Request(ctx, d.client, method, path, contentType, reader)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		var failure struct{ Message string }
		_ = json.NewDecoder(resp.Body).Decode(&failure)
		if resp.StatusCode == http.StatusNotFound {
			return resp.StatusCode, nil
		}
		return resp.StatusCode, fmt.Errorf("Docker API %s %s returned %d: %s", method, path, resp.StatusCode, failure.Message)
	}
	if dest != nil {
		return resp.StatusCode, json.NewDecoder(resp.Body).Decode(dest)
	}
	_, err = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode, err
}

func (d *dockerEngine) ping(ctx context.Context) error {
	_, err := d.do(ctx, http.MethodGet, "/_ping", nil, nil)
	return err
}

func (d *dockerEngine) ensureImage(ctx context.Context, image string) error {
	status, err := d.do(ctx, http.MethodGet, "/images/"+image+"/json", nil, nil)
	if err != nil || status != http.StatusNotFound {
		return err
	}
	return d.pullImage(ctx, image)
}

func (d *dockerEngine) pullImage(ctx context.Context, image string) error {
	name, tag, _ := strings.Cut(image, ":")
	if tag == "" {
		tag = "latest"
	}
	resp, err := dockerapi.Request(ctx, d.client, http.MethodPost,
		"/images/create?fromImage="+url.QueryEscape(name)+"&tag="+url.QueryEscape(tag), "", nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var failure struct{ Message string }
		_ = json.NewDecoder(resp.Body).Decode(&failure)
		return fmt.Errorf("pull %s: Docker API returned %d: %s", image, resp.StatusCode, failure.Message)
	}
	decoder := json.NewDecoder(resp.Body)
	for {
		var progress struct{ Error string }
		if err := decoder.Decode(&progress); err == io.EOF {
			return nil
		} else if err != nil {
			return fmt.Errorf("pull %s: %w", image, err)
		}
		if progress.Error != "" {
			return fmt.Errorf("pull %s: %s", image, progress.Error)
		}
	}
}

type throwawayContainer struct {
	id            string
	name          string
	host          string
	port          int
	publishedPort int
}

// selfContainerInfo returns a Docker network shared with this process and its Compose project
// metadata when running in a container. Outside Docker (or without a project label), project
// defaults to "velld".
func (d *dockerEngine) selfContainerInfo(ctx context.Context) selfComposeInfo {
	info := selfComposeInfo{project: defaultComposeProject}
	hostname, err := os.Hostname()
	if err != nil || hostname == "" {
		return info
	}
	var self dockerapi.Inspect
	if status, err := d.do(ctx, http.MethodGet, dockerapi.InspectPath(hostname), nil, &self); err != nil || status != http.StatusOK {
		return info
	}
	if project := strings.TrimSpace(self.Config.Labels[composeProjectLabel]); project != "" {
		info.project = project
	}
	info.configFiles = strings.TrimSpace(self.Config.Labels[composeConfigFilesLabel])
	info.workingDir = strings.TrimSpace(self.Config.Labels[composeWorkingDirLabel])
	if self.HostConfig.NetworkMode == "host" {
		return info
	}
	for name := range self.NetworkSettings.Networks {
		info.network = name
		return info
	}
	return info
}

func sanitizeContainerSegment(value string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(value)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
		if b.Len() >= 24 {
			break
		}
	}
	return strings.TrimRight(b.String(), "-")
}

func managedContainerName(prefix, dbName string) string {
	if prefix == "" {
		prefix = defaultComposeProject
	}
	suffix := randomPassword()[:6]
	if seg := sanitizeContainerSegment(dbName); seg != "" {
		return prefix + "-" + seg + "-" + suffix
	}
	return prefix + "-" + suffix
}

func managedContainerLabels(self selfComposeInfo, purpose containerPurpose, branch bool) map[string]string {
	project := self.project
	if project == "" {
		project = defaultComposeProject
	}
	label := purpose.label
	if label == "" {
		if branch {
			label = backupBranchLabel
		} else {
			label = restoreCheckLabel
		}
	}
	service := purpose.service
	if service == "" {
		if branch {
			service = "test-db"
		} else {
			service = "restore-check"
		}
	}
	labels := map[string]string{
		velldManagedLabel:        "true",
		label:                    "true",
		composeProjectLabel:      project,
		composeServiceLabel:      service,
		composeOneOffLabel:       "False",
		composeContainerNumLabel: "1",
		composeConfigHashLabel:   defaultComposeProject,
		composeConfigFilesLabel:  self.configFiles,
	}
	if self.workingDir != "" {
		labels[composeWorkingDirLabel] = self.workingDir
	}
	if purpose.installID != "" {
		labels[velldInstallIDLabel] = purpose.installID
	}
	if purpose.branchID != "" {
		labels[velldBranchIDLabel] = purpose.branchID
	}
	return labels
}

func defaultMemoryLimitMB(engine string) int64 {
	switch engine {
	case "mysql", "mariadb", "mongodb":
		return 768
	default:
		return 512
	}
}

func disposableContainerLimits(engine string) (memoryBytes int64, nanoCPUs int64, pidsLimit int64) {
	memMB := defaultMemoryLimitMB(engine)
	if raw := strings.TrimSpace(os.Getenv("VELLD_TEST_DB_MEMORY_MB")); raw != "" {
		if parsed, err := strconv.ParseInt(raw, 10, 64); err == nil && parsed > 0 {
			memMB = parsed
		}
	}
	memoryBytes = memMB * 1024 * 1024

	nanoCPUs = 1_000_000_000
	if raw := strings.TrimSpace(os.Getenv("VELLD_TEST_DB_CPUS")); raw != "" {
		if parsed, err := strconv.ParseFloat(raw, 64); err == nil && parsed > 0 {
			nanoCPUs = int64(parsed * 1_000_000_000)
		}
	}

	pidsLimit = 256
	if raw := strings.TrimSpace(os.Getenv("VELLD_TEST_DB_PIDS")); raw != "" {
		if parsed, err := strconv.ParseInt(raw, 10, 64); err == nil && parsed > 0 {
			pidsLimit = parsed
		}
	}
	return memoryBytes, nanoCPUs, pidsLimit
}

func minFreeDiskBytes() uint64 {
	const defaultMinMB uint64 = 512
	raw := strings.TrimSpace(os.Getenv("VELLD_TEST_DB_MIN_FREE_MB"))
	if raw == "" {
		return defaultMinMB * 1024 * 1024
	}
	parsed, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		return defaultMinMB * 1024 * 1024
	}
	return parsed * 1024 * 1024
}

func checkDiskBudget(path string) error {
	minBytes := minFreeDiskBytes()
	if minBytes == 0 {
		return nil
	}
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return nil
	}
	free := stat.Bavail * uint64(stat.Bsize)
	if free < minBytes {
		return fmt.Errorf("insufficient free disk space (%d MB available, need at least %d MB) to start a test database", free/(1024*1024), minBytes/(1024*1024))
	}
	return nil
}

func (d *dockerEngine) start(ctx context.Context, image string, containerPort int, env []string, branch bool, purpose containerPurpose) (*throwawayContainer, error) {
	return d.startConfigured(ctx, image, containerPort, env, branch, purpose, nil)
}

func (d *dockerEngine) startConfigured(ctx context.Context, image string, containerPort int, env []string, branch bool, purpose containerPurpose, extra map[string]any) (*throwawayContainer, error) {
	if err := d.ensureImage(ctx, image); err != nil {
		return nil, err
	}
	self := d.selfContainerInfo(ctx)
	network := self.network
	port := dockerapi.TCPPortKey(containerPort)
	memoryBytes, nanoCPUs, pidsLimit := disposableContainerLimits(purpose.engine)
	hostConfig := map[string]any{
		"AutoRemove": false,
		"Memory":     memoryBytes,
		"NanoCpus":   nanoCPUs,
		"PidsLimit":  pidsLimit,
		"LogConfig": map[string]any{
			"Type":   "json-file",
			"Config": map[string]string{"max-size": "10m", "max-file": "2"},
		},
	}
	if network != "" {
		hostConfig["NetworkMode"] = network
	}
	if network == "" || branch {
		hostConfig["PortBindings"] = map[string]any{port: []map[string]string{{"HostIp": "127.0.0.1", "HostPort": ""}}}
	}
	labels := managedContainerLabels(self, purpose, branch)
	spec := map[string]any{
		"Image": image, "Env": env, "Labels": labels,
		"ExposedPorts": map[string]any{port: map[string]any{}}, "HostConfig": hostConfig,
	}
	for key, value := range extra {
		if key == "Labels" {
			if extraLabels, ok := value.(map[string]string); ok {
				for k, v := range extraLabels {
					labels[k] = v
				}
				continue
			}
		}
		spec[key] = value
	}
	name := managedContainerName(purpose.prefix, purpose.dbName)
	id, err := d.createContainer(ctx, name, spec)
	if err != nil {
		return nil, err
	}
	container := &throwawayContainer{id: id, name: name}
	if _, err := d.do(ctx, http.MethodPost, "/containers/"+id+"/start", nil, nil); err != nil {
		d.remove(id)
		return nil, err
	}
	var details dockerapi.Inspect
	if _, err := d.do(ctx, http.MethodGet, dockerapi.InspectPath(id), nil, &details); err != nil {
		d.remove(id)
		return nil, err
	}
	container.publishedPort = details.PublishedPort(containerPort)
	if network != "" {
		container.host, container.port = details.NetworkSettings.Networks[network].IPAddress, containerPort
	} else {
		container.host, container.port = "127.0.0.1", container.publishedPort
	}
	if container.host == "" || container.port == 0 || (branch && container.publishedPort == 0) {
		d.remove(id)
		return nil, fmt.Errorf("could not find an address for the throwaway database container")
	}
	return container, nil
}

func (d *dockerEngine) createContainer(ctx context.Context, name string, spec map[string]any) (string, error) {
	path := "/containers/create"
	if name != "" {
		path += "?name=" + url.QueryEscape(name)
	}
	var created struct{ Id string }
	_, err := d.do(ctx, http.MethodPost, path, spec, &created)
	return created.Id, err
}

func (d *dockerEngine) remove(id string) {
	ctx, cancel := context.WithTimeout(context.Background(), restoreCheckCleanupTimeout)
	defer cancel()
	if err := d.removeChecked(ctx, id); err != nil {
		fmt.Printf("Warning: failed to remove throwaway database container %s: %v\n", id, err)
	}
}

func (d *dockerEngine) removeChecked(ctx context.Context, id string) error {
	if id == "" {
		return nil
	}
	_, err := d.do(ctx, http.MethodDelete, "/containers/"+url.PathEscape(id)+"?force=true&v=true", nil, nil)
	return err
}

type listedDockerContainer = dockerapi.Container

func (d *dockerEngine) listContainersByLabels(ctx context.Context, labels ...string) ([]listedDockerContainer, error) {
	filters, _ := json.Marshal(map[string][]string{"label": labels})
	var containers []listedDockerContainer
	if _, err := d.do(ctx, http.MethodGet, dockerapi.ContainersPath+"?all=true&filters="+url.QueryEscape(string(filters)), nil, &containers); err != nil {
		return nil, err
	}
	return containers, nil
}

func (d *dockerEngine) removeOwnedLeftovers(ctx context.Context, label, installID string) error {
	containers, err := d.listContainersByLabels(ctx, label)
	if err != nil {
		return err
	}
	var firstErr error
	for _, container := range containers {
		owner := container.Labels[velldInstallIDLabel]
		if owner != "" && owner != installID {
			continue
		}
		if err := d.removeChecked(ctx, container.Id); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
