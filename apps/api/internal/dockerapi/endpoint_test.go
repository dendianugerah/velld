package dockerapi

import (
	"slices"
	"testing"
)

func TestEndpoints(t *testing.T) {
	c := Inspect{Name: "/Database"}
	c.NetworkSettings.Networks = map[string]Network{
		"bridge": {NetworkID: "default", IPAddress: "172.17.0.2", Aliases: []string{"ignored"}},
		"shared": {NetworkID: "common", IPAddress: "172.18.0.2", Aliases: []string{"db"}},
		"other":  {NetworkID: "unshared", IPAddress: "172.19.0.2"},
	}
	own := map[string]Network{
		"bridge": {NetworkID: "default"},
		"shared": {NetworkID: "common"},
		"other":  {NetworkID: "a different network with the same name"},
	}
	c.NetworkSettings.Ports = map[string][]PortBinding{
		"5432/tcp": {
			{HostIP: "127.0.0.1", HostPort: "15432"},
			{HostIP: "0.0.0.0", HostPort: "25432"},
			{HostIP: "::", HostPort: "35432"},
			{HostIP: "192.0.2.2", HostPort: "45432"},
			{HostIP: "0.0.0.0", HostPort: "65536"},
		},
	}
	shared := []Endpoint{{"172.17.0.2", 5432}, {"Database", 5432}, {"db", 5432}, {"172.18.0.2", 5432}}
	if got, want := c.Endpoints(5432, own, true, Discovery),
		slices.Concat(shared, []Endpoint{{"host.docker.internal", 25432}, {"192.0.2.2", 45432}}); !slices.Equal(got, want) {
		t.Errorf("discovery endpoints: got %v, want %v", got, want)
	}
	if got, want := c.Endpoints(5432, own, true, Upgrade),
		slices.Concat(shared, []Endpoint{
			{"host.docker.internal", 25432}, {"127.0.0.1", 25432},
			{"host.docker.internal", 35432}, {"127.0.0.1", 35432},
			{"192.0.2.2", 45432},
		}); !slices.Equal(got, want) {
		t.Errorf("containerized upgrade endpoints: got %v, want %v", got, want)
	}
	if slices.Contains(c.Endpoints(5432, own, false, Discovery), Endpoint{"172.19.0.2", 5432}) ||
		!slices.Contains(c.Endpoints(5432, own, false, Upgrade), Endpoint{"172.19.0.2", 5432}) {
		t.Error("only a host-side upgrade may match an unshared network IP")
	}
}
