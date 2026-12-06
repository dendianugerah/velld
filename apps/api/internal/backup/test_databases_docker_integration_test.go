//go:build integration

package backup

import (
	"context"
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestDockerTestDatabaseLimitsAndVolumeReclamation(t *testing.T) {
	t.Setenv("VELLD_TEST_DB_MIN_FREE_MB", "0")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	docker := newDockerEngine()
	if err := docker.ping(ctx); err != nil {
		t.Skipf("docker not reachable: %v", err)
	}

	svc := newTestDatabaseService(t, docker, time.Now)
	userID := uuid.New()
	lease, err := svc.reserveTestDatabaseLease(userID, "backup", "bk-real", "shop", "postgresql")
	if err != nil {
		t.Fatalf("reserve lease: %v", err)
	}

	container, err := docker.start(ctx, "postgres:16-alpine", 5432, []string{"POSTGRES_PASSWORD=test"}, true, containerPurpose{
		service:   "test-db",
		prefix:    "velld-test",
		dbName:    "shop",
		engine:    "postgresql",
		installID: lease.InstallID,
		branchID:  lease.ID,
	})
	if err != nil {
		t.Fatalf("start container: %v", err)
	}
	t.Cleanup(func() { _ = docker.removeChecked(context.Background(), container.id) })
	_ = svc.attachTestDatabaseContainer(lease.ID, container.id, container.name)
	_ = svc.markTestDatabaseRunning(lease.ID)

	// Inspect real container for resource limits, Compose labels, and anonymous volume.
	out, err := exec.CommandContext(ctx, "docker", "inspect", container.id).Output()
	if err != nil {
		t.Fatalf("docker inspect: %v", err)
	}
	var inspected []struct {
		HostConfig struct {
			Memory    int64 `json:"Memory"`
			NanoCpus  int64 `json:"NanoCpus"`
			PidsLimit int64 `json:"PidsLimit"`
			LogConfig struct {
				Type   string            `json:"Type"`
				Config map[string]string `json:"Config"`
			} `json:"LogConfig"`
		} `json:"HostConfig"`
		Config struct {
			Labels map[string]string `json:"Labels"`
		} `json:"Config"`
		Mounts []struct {
			Type        string `json:"Type"`
			Name        string `json:"Name"`
			Destination string `json:"Destination"`
		} `json:"Mounts"`
	}
	if err := json.Unmarshal(out, &inspected); err != nil || len(inspected) != 1 {
		t.Fatalf("parse docker inspect: %v", err)
	}
	hc := inspected[0].HostConfig
	if hc.Memory != 512*1024*1024 || hc.NanoCpus != 1_000_000_000 || hc.PidsLimit != 256 {
		t.Fatalf("unexpected HostConfig limits: %+v", hc)
	}
	if hc.LogConfig.Type != "json-file" || hc.LogConfig.Config["max-size"] != "10m" {
		t.Fatalf("unexpected LogConfig: %+v", hc.LogConfig)
	}
	labels := inspected[0].Config.Labels
	if labels["com.docker.compose.project"] != "velld" || labels["com.docker.compose.service"] != "test-db" || labels[velldManagedLabel] != "true" {
		t.Fatalf("unexpected labels: %+v", labels)
	}

	var anonVolumes []string
	for _, m := range inspected[0].Mounts {
		if m.Type == "volume" && m.Name != "" {
			anonVolumes = append(anonVolumes, m.Name)
		}
	}
	if len(anonVolumes) == 0 {
		t.Fatalf("expected postgres container to create an anonymous volume")
	}

	// Delete through BackupService -> removes container + anonymous volumes.
	if _, err := svc.DeleteTestDatabase(ctx, userID, lease.ID); err != nil {
		t.Fatalf("DeleteTestDatabase: %v", err)
	}

	for _, vol := range anonVolumes {
		if err := exec.CommandContext(ctx, "docker", "volume", "inspect", vol).Run(); err == nil {
			t.Errorf("anonymous volume %s still exists after DeleteTestDatabase", vol)
		}
	}

	// Confirm container is gone too.
	psOut, _ := exec.CommandContext(ctx, "docker", "ps", "-a", "--filter", "id="+container.id, "--format", "{{.ID}}").Output()
	if strings.TrimSpace(string(psOut)) != "" {
		t.Errorf("container %s still exists after DeleteTestDatabase", container.id)
	}
}
