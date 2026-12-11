// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 Steadybit GmbH

package extloadtest

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/steadybit/discovery-kit/go/discovery_kit_api"
	"github.com/steadybit/discovery-kit/go/discovery_kit_sdk"
	"github.com/steadybit/extension-loadtest/config"
)

const daemonSetTargetType = "com.steadybit.extension_kubernetes.kubernetes-daemonset"

func getDiscoveryKubernetesDaemonSet() discovery_kit_api.DiscoveryDescription {
	return discovery_kit_api.DiscoveryDescription{
		Id: daemonSetTargetType,
		Discover: discovery_kit_api.DescribingEndpointReferenceWithCallInterval{
			CallInterval: new("1m"),
		},
	}
}

// ltDaemonSetDiscovery builds its targets per request: with ServicesEnabled a DaemonSet names the hosts of
// other services, and those carry the other services' host prefixes, which the shared per-service
// projection in copyTargetWithHost cannot produce (it prefixes the first value of an attribute only).
type ltDaemonSetDiscovery struct{}

func (ltDaemonSetDiscovery) Describe() discovery_kit_api.DiscoveryDescription {
	return getDiscoveryKubernetesDaemonSet()
}

func (ltDaemonSetDiscovery) DiscoverTargets(ctx context.Context) ([]discovery_kit_api.Target, error) {
	if config.Config.DiscoveryDelayInMs > 0 {
		time.Sleep(time.Duration(config.Config.DiscoveryDelayInMs) * time.Millisecond)
	}
	if isExtensionDown(config.Config.FindSimulateExtensionRestartSpecification(daemonSetTargetType), time.Now()) {
		return []discovery_kit_api.Target{}, nil
	}
	host := ""
	if config.Config.ServicesEnabled {
		var key discovery_kit_sdk.HttpRequestContextKey = "httpRequest"
		if httpRequest, ok := ctx.Value(key).(*http.Request); ok && httpRequest != nil {
			host = httpRequest.Host
		}
	}
	return createKubernetesDaemonSetTargets(host), nil
}

func createKubernetesDaemonSetTargets(host string) []discovery_kit_api.Target {
	count := config.Config.KubernetesDaemonSetCount
	hostnames := daemonSetHostnames(host, config.Config.KubernetesDaemonSetNodes)
	if count <= 0 || len(hostnames) == 0 {
		return []discovery_kit_api.Target{}
	}

	namespace := "loadtest-namespace"
	result := make([]discovery_kit_api.Target, 0, count)
	for i := 1; i <= count; i++ {
		// ceil(i * n / count): the spread grows from about n/count to n, like DaemonSets restricted
		// to node pools of different sizes
		spread := max(1, (i*len(hostnames)+count-1)/count)
		name := fmt.Sprintf("ds-%d", i)
		id := fmt.Sprintf("%s/%s/%s/%s", config.Config.PodUID, config.Config.ClusterName, namespace, name)
		label := fmt.Sprintf("%s-loadtest-daemonset-%d", config.Config.PodUID, i)
		if host != "" {
			id = fmt.Sprintf("%s#%s", host, id)
			label = fmt.Sprintf("%s#%s", host, label)
		}
		result = append(result, discovery_kit_api.Target{
			Id:         id,
			TargetType: daemonSetTargetType,
			Label:      label,
			Attributes: map[string][]string{
				"host.hostname":      append([]string(nil), hostnames[:spread]...),
				"k8s.cluster-name":   {config.Config.ClusterName},
				"k8s.daemonset":      {name},
				"k8s.namespace":      {namespace},
				"steadybit.loadtest": {"true"},
			},
		})
	}
	return result
}

// daemonSetHostnames returns up to limit host names as the host discovery serves them: this service's hosts
// first, then those of the following services, wrapping around within ServicePortFrom..ServicePortTo.
func daemonSetHostnames(host string, limit int) []string {
	perService := config.Config.Ec2NodeCount
	if limit <= 0 || perService <= 0 {
		return nil
	}
	hosts := []string{host}
	if host != "" {
		hosts = peerServiceHosts(host)
	}

	result := make([]string, 0, limit)
	for _, h := range hosts {
		for i := 1; i <= perService && len(result) < limit; i++ {
			name := getHostname(i, "ec2")
			if h != "" {
				name = fmt.Sprintf("%s#%s", h, name)
			}
			result = append(result, name)
		}
	}
	return result
}

// peerServiceHosts derives the request hosts of all services from this one's, starting with it. The agent
// addresses each service by its DNS name, steadybit-extension-loadtest-<port>.<namespace>.svc.cluster.local:<port>,
// so the port is the only part that differs. Without a port range, or a port in the host, only this host
// is known.
func peerServiceHosts(host string) []string {
	from, to := config.Config.ServicePortFrom, config.Config.ServicePortTo
	colon := strings.LastIndex(host, ":")
	if colon < 0 || from <= 0 || to < from {
		return []string{host}
	}
	own, err := strconv.Atoi(host[colon+1:])
	if err != nil || own < from || own > to {
		return []string{host}
	}

	ownPort := strconv.Itoa(own)
	services := to - from + 1
	result := make([]string, 0, services)
	for k := 0; k < services; k++ {
		port := from + (own-from+k)%services
		result = append(result, strings.ReplaceAll(host, ownPort, strconv.Itoa(port)))
	}
	return result
}
