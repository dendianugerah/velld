package dockerapi

const (
	ManagedLabel      = "velld.managed"
	RestoreCheckLabel = "velld.restore-check"
)

type Container struct {
	Id      string
	Image   string
	Names   []string
	Created int64
	Labels  map[string]string
}

type PortBinding struct {
	HostIP   string `json:"HostIp"`
	HostPort string
}

type Network struct {
	NetworkID string
	IPAddress string
	Aliases   []string
}

type MountSpec struct {
	Type     string
	Source   string
	Target   string
	ReadOnly bool `json:"ReadOnly,omitempty"`
}

type MountInfo struct {
	Type        string
	Name        string
	Source      string
	Destination string
	RW          bool
}

type Inspect struct {
	ID    string `json:"Id"`
	Name  string
	Image string
	State struct {
		Running   bool
		Status    string
		ExitCode  int
		OOMKilled bool
		Error     string
	}
	Config struct {
		Image        string
		Env          []string
		Cmd          []string
		Entrypoint   []string
		Labels       map[string]string
		User         string
		WorkingDir   string
		ExposedPorts map[string]struct{}
	}
	HostConfig struct {
		Binds         []string
		NetworkMode   string
		PortBindings  map[string][]PortBinding
		RestartPolicy struct {
			Name              string
			MaximumRetryCount int
		}
		ExtraHosts []string
		ShmSize    int64
		Mounts     []MountSpec
	}
	Mounts          []MountInfo
	NetworkSettings struct {
		Networks map[string]Network
		Ports    map[string][]PortBinding
	}
}
