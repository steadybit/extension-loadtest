// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 Steadybit GmbH

package extloadtest

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/steadybit/discovery-kit/go/discovery_kit_api"
	"github.com/steadybit/extension-loadtest/config"
)

const (
	daemonSetTargetType = "com.steadybit.extension_kubernetes.kubernetes-daemonset"
	loadtestNamespace   = "loadtest-namespace"
)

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
	if simulateDiscoveryUnavailable(daemonSetTargetType) {
		return []discovery_kit_api.Target{}, nil
	}
	return createKubernetesDaemonSetTargets(requestHost(ctx)), nil
}

func createKubernetesDaemonSetTargets(host string) []discovery_kit_api.Target {
	if !config.DaemonSetsDiscoverable() {
		return []discovery_kit_api.Target{}
	}
	count := config.Config.KubernetesDaemonSetCount
	hostnames := daemonSetHostnames(host, config.Config.KubernetesDaemonSetNodes)
	if len(hostnames) == 0 {
		return []discovery_kit_api.Target{}
	}

	result := make([]discovery_kit_api.Target, 0, count)
	for i := 1; i <= count; i++ {
		// ceil(i * n / count): the spread grows from about n/count to n, like DaemonSets restricted
		// to node pools of different sizes
		spread := (i*len(hostnames) + count - 1) / count
		name := fmt.Sprintf("ds-%d", i)
		result = append(result, discovery_kit_api.Target{
			Id:         withHost(host, fmt.Sprintf("%s/%s/%s/%s", config.Config.PodUID, config.Config.ClusterName, loadtestNamespace, name)),
			TargetType: daemonSetTargetType,
			Label:      withHost(host, fmt.Sprintf("%s-loadtest-daemonset-%d", config.Config.PodUID, i)),
			Attributes: map[string][]string{
				"host.hostname":      hostnames[:spread:spread],
				"k8s.cluster-name":   {config.Config.ClusterName},
				"k8s.daemonset":      {name},
				"k8s.namespace":      {loadtestNamespace},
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
	result := make([]string, 0, limit)
	for _, h := range peerServiceHosts(host) {
		for i := 1; i <= perService && len(result) < limit; i++ {
			result = append(result, withHost(h, getHostname(i, "ec2")))
		}
	}
	return result
}

// peerServiceHosts derives the request hosts of all services from this one's, starting with it. The agent
// addresses each service by its DNS name, steadybit-extension-loadtest-<port>.<namespace>.svc.cluster.local:<port>,
// so the port, in the name and after the colon, is the only part that differs. Without a port range, or a
// port in the host, or a host that is not such a DNS name (an IP, say), only this host is known.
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

	name, ownPort := host[:colon], host[colon+1:]
	if !strings.Contains(name, "-"+ownPort+".") {
		return []string{host}
	}
	services := to - from + 1
	result := make([]string, 0, services)
	for k := 0; k < services; k++ {
		port := strconv.Itoa(from + (own-from+k)%services)
		result = append(result, strings.Replace(name, "-"+ownPort+".", "-"+port+".", 1)+":"+port)
	}
	return result
}
