// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 Steadybit GmbH

package extloadtest

import (
	"context"
	"net/http"
	"testing"

	"github.com/steadybit/extension-loadtest/config"
	"github.com/stretchr/testify/require"
)

const serviceHost = "steadybit-extension-loadtest-9001.steadybit-agent.svc.cluster.local:9001"

func withDaemonSets(t *testing.T, count, nodes int) {
	t.Helper()
	previous := config.Config
	t.Cleanup(func() { config.Config = previous })
	config.Config.PodUID = "uid"
	config.Config.ClusterName = "cluster"
	config.Config.Ec2NodeCount = 10
	config.Config.ServicesEnabled = true
	config.Config.ServicePortFrom = 9000
	config.Config.ServicePortTo = 9019
	config.Config.KubernetesDaemonSetCount = count
	config.Config.KubernetesDaemonSetNodes = nodes
}

// servedHostnames is what the host discovery serves as host.hostname through every service.
func servedHostnames() map[string]bool {
	served := map[string]bool{}
	for _, host := range peerServiceHosts(serviceHost) {
		for _, base := range createHostTargets(config.Config.Ec2NodeCount, "ec2") {
			served[copyTargetWithHost(&base, host).Attributes["host.hostname"][0]] = true
		}
	}
	return served
}

func TestDaemonSetsNameHostsTheHostDiscoveryServes(t *testing.T) {
	withDaemonSets(t, 4, 110)

	targets := createKubernetesDaemonSetTargets(serviceHost)

	require.Len(t, targets, 4)
	served := servedHostnames()
	for _, target := range targets {
		for _, hostname := range target.Attributes["host.hostname"] {
			require.Truef(t, served[hostname], "%s is not served by any host discovery", hostname)
		}
	}
}

func TestDaemonSetsSpreadOverMoreHostsThanOneServiceHas(t *testing.T) {
	withDaemonSets(t, 4, 110)

	targets := createKubernetesDaemonSetTargets(serviceHost)

	spreads := make([]int, 0, len(targets))
	for _, target := range targets {
		spreads = append(spreads, len(target.Attributes["host.hostname"]))
	}
	require.Equal(t, []int{28, 55, 83, 110}, spreads)
	require.Equal(t, serviceHost+"#Host-uid-1-ec2", targets[0].Attributes["host.hostname"][0])
	require.Equal(t, "steadybit-extension-loadtest-9002.steadybit-agent.svc.cluster.local:9002#Host-uid-1-ec2", targets[3].Attributes["host.hostname"][10])
	require.Equal(t, serviceHost+"#uid/cluster/loadtest-namespace/ds-1", targets[0].Id)
}

func TestPeerServiceHostsWrapAroundThePortRange(t *testing.T) {
	withDaemonSets(t, 1, 1)
	config.Config.ServicePortTo = 9002

	require.Equal(t, []string{
		"steadybit-extension-loadtest-9001.steadybit-agent.svc.cluster.local:9001",
		"steadybit-extension-loadtest-9002.steadybit-agent.svc.cluster.local:9002",
		"steadybit-extension-loadtest-9000.steadybit-agent.svc.cluster.local:9000",
	}, peerServiceHosts(serviceHost))
}

func TestDaemonSetsAreCappedAtTheHostsThatExist(t *testing.T) {
	withDaemonSets(t, 2, 1000)
	config.Config.ServicePortTo = 9001

	targets := createKubernetesDaemonSetTargets(serviceHost)

	require.Len(t, targets[1].Attributes["host.hostname"], 20)
}

func TestDaemonSetsUseOwnHostsWithoutServices(t *testing.T) {
	withDaemonSets(t, 1, 50)
	config.Config.ServicesEnabled = false

	targets, err := ltDaemonSetDiscovery{}.DiscoverTargets(requestContext(serviceHost))

	require.NoError(t, err)
	require.Len(t, targets[0].Attributes["host.hostname"], 10)
	require.Equal(t, "Host-uid-1-ec2", targets[0].Attributes["host.hostname"][0])
	require.Equal(t, "uid/cluster/loadtest-namespace/ds-1", targets[0].Id)
}

func TestNoDaemonSetsWithoutHosts(t *testing.T) {
	withDaemonSets(t, 5, 110)
	require.True(t, config.DaemonSetsDiscoverable())

	config.Config.DisableHostDiscovery = true
	require.False(t, config.DaemonSetsDiscoverable())
	require.Empty(t, createKubernetesDaemonSetTargets(serviceHost))
}

func TestPeerServiceHostsNeedTheServiceDnsName(t *testing.T) {
	withDaemonSets(t, 1, 1)

	require.Equal(t, []string{"10.0.0.5:9001"}, peerServiceHosts("10.0.0.5:9001"))
}

func TestNoDaemonSetsByDefault(t *testing.T) {
	withDaemonSets(t, 0, 110)

	require.Empty(t, createKubernetesDaemonSetTargets(serviceHost))
}

func requestContext(host string) context.Context {
	return context.WithValue(context.Background(), httpRequestKey, &http.Request{Host: host})
}
