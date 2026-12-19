package dockerapi

import (
	"maps"
	"net"
	"slices"
	"strconv"
	"strings"
)

type Endpoint struct {
	Host string
	Port int
}

type EndpointUse uint8

const (
	Discovery EndpointUse = iota
	Upgrade
)

func (c *Inspect) Endpoints(port int, ownNetworks map[string]Network, inContainer bool, use EndpointUse) []Endpoint {
	var endpoints []Endpoint
	name := strings.TrimPrefix(c.Name, "/")
	for _, networkName := range slices.Sorted(maps.Keys(c.NetworkSettings.Networks)) {
		network := c.NetworkSettings.Networks[networkName]
		own, ok := ownNetworks[networkName]
		shared := ok && own.NetworkID == network.NetworkID
		if shared && networkName != "bridge" && name != "" {
			endpoints = append(endpoints, Endpoint{name, port})
			for _, alias := range network.Aliases {
				endpoints = append(endpoints, Endpoint{alias, port})
			}
		}
		if network.IPAddress != "" && (shared || (use == Upgrade && !inContainer)) {
			endpoints = append(endpoints, Endpoint{network.IPAddress, port})
		}
	}
	host := "127.0.0.1"
	if inContainer {
		host = "host.docker.internal"
	}
	if c.HostConfig.NetworkMode == "host" {
		endpoints = append(endpoints, Endpoint{host, port})
	}
	for _, binding := range c.NetworkSettings.Ports[TCPPortKey(port)] {
		published, err := strconv.Atoi(binding.HostPort)
		if err != nil || published <= 0 || published > 65535 {
			continue
		}
		ip := net.ParseIP(binding.HostIP)
		switch {
		case ip != nil && ip.IsLoopback():
			if !inContainer {
				endpoints = append(endpoints, Endpoint{binding.HostIP, published})
			}
		case binding.HostIP == "" || binding.HostIP == "0.0.0.0" || (use == Upgrade && binding.HostIP == "::"):
			endpoints = append(endpoints, Endpoint{host, published})
			if use == Upgrade {
				endpoints = append(endpoints, Endpoint{"127.0.0.1", published})
			}
		case ip != nil && ip.To4() != nil:
			endpoints = append(endpoints, Endpoint{binding.HostIP, published})
		}
	}
	return endpoints
}

func NormalizeEndpoint(host string, port int) Endpoint {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if host == "localhost" {
		host = "127.0.0.1"
	}
	return Endpoint{host, port}
}

func TCPPortKey(port int) string { return strconv.Itoa(port) + "/tcp" }

func (c *Inspect) PublishedPort(port int) int {
	bindings := c.NetworkSettings.Ports[TCPPortKey(port)]
	if len(bindings) == 0 {
		return 0
	}
	published, _ := strconv.Atoi(bindings[0].HostPort)
	return published
}

func ImageName(image string) string {
	image, _, _ = strings.Cut(image, "@")
	image = image[strings.LastIndex(image, "/")+1:]
	image, _, _ = strings.Cut(image, ":")
	return image
}

func DatabaseImage(name string) (dbType string, port int) {
	switch name {
	case "postgres", "postgis", "timescaledb", "pgvector":
		return "postgresql", 5432
	case "mysql", "percona":
		return "mysql", 3306
	case "mariadb":
		return "mariadb", 3306
	case "mongo", "mongodb":
		return "mongodb", 27017
	default:
		return "", 0
	}
}
