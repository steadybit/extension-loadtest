# Steadybit extension-loadtest

Internal extension used to load test agent & platform.

## Configuration

| Environment Variable                             | Helm value                     | Meaning                                                                                                                                   | Required | Default |
|--------------------------------------------------|--------------------------------|---------------------------------------------------------------------------------------------------------------------------------------------|----------|---------|
| `STEADYBIT_EXTENSION_FAKE_TARGET_TYPE_COUNT`     | `loadtest.fakeTargetTypeCount` | Number of pseudo target types to register. Set to `0` to register none at all.                                                                 | no       | `5`     |
| `STEADYBIT_EXTENSION_FAKE_TARGETS_PER_TYPE`      | `loadtest.fakeTargetsPerType`  | Number of targets discovered per pseudo target type.                                                                                          | no       | `10`    |
| `STEADYBIT_EXTENSION_KUBERNETES_DAEMON_SET_COUNT` | `loadtest.kubernetesDaemonSetCount` | Number of DaemonSets discovered per service. Each lists many EC2 hosts in `host.hostname`, so enriching it from the hosts makes the platform look its sources up by many values. Needs `kubernetesDaemonSetNodes` too; none are discovered with the host discovery disabled. `attributeUpdates` and `targetReplacements` do not apply to them. With services enabled, run a single replica or set a fixed `podUid`, since the hosts of the other services are named with this pod's UID. | no | `0` |
| `STEADYBIT_EXTENSION_KUBERNETES_DAEMON_SET_NODES` | `loadtest.kubernetesDaemonSetNodes` | Number of hosts the largest DaemonSet runs on; the i-th of n DaemonSets runs on i/n of them. With services enabled, the hosts of the following services are included. Capped at the simulated EC2 hosts there are. | no | `0` |
| `STEADYBIT_EXTENSION_SERVICE_PORT_FROM` / `_TO`  | `loadtest.servicePortFrom` / `servicePortTo` | Port range of the simulated services, used to name the hosts of the other services in a DaemonSet. The chart sets them only with `loadtest.servicesEnabled`, from its defaults `9000` / `9002`. | no | `0` |
| `STEADYBIT_EXTENSION_ENRICHMENT_HOST_TO_DAEMON_SET_ENABLED` | `loadtest.enrichmentHostToDaemonSetEnabled` | Enrich DaemonSets with the `host.os.*` attributes of the hosts they run on. | no | `false` |

Beyond the settings above, this extension supports the configuration common to all Steadybit
extensions:

- [extension-kit](https://github.com/steadybit/extension-kit#environment-variables) — HTTP and
  health ports, TLS and mutual TLS, unix domain socket, logging, and pprof.
- [Target Filtering](https://github.com/steadybit/discovery-kit/blob/main/docs/target-filtering.md) —
  stop the extension reporting targets you do not want.
- [Group Matching](https://github.com/steadybit/discovery-kit/blob/main/docs/target-enrichment.md#group-matching) —
  tag discovered targets with a group, so enrichment rules only match within it.

## Pseudo target types

Every regular discovery of this extension borrows the target type id of a real extension
(`com.steadybit.extension_host.host`, `com.steadybit.extension_kubernetes.kubernetes-deployment`, ...)
and therefore inherits its description and icon. The pseudo target types are the exception: they are
owned by this extension and carry deliberately made-up names (`com.steadybit.extension_loadtest.flux-capacitor`,
`...hoverboard`, `...rubber-duck`, ...) so they cannot be mistaken for anything real.

They exist to exercise the platform and the UI with target type icons that are missing or unrenderable.
The registered types rotate through the three cases, so a count of `3` or more always covers all of them:

| Index | Icon                                              | `loadtest.icon` |
|-------|---------------------------------------------------|-----------------|
| 0     | none - the `icon` field is omitted entirely       | `none`          |
| 1     | broken - a data URI whose payload is not an image | `broken`        |
| 2     | valid - a plain star SVG                          | `valid`         |
| 3     | none again, and so on                             | `none`          |

To tell a rendered fallback apart from a working icon without having to guess, the icon case is visible
in two places:

- every target carries the `loadtest.icon` attribute. It is shared by all pseudo target types (the
  `loadtest.<type>.name` and `loadtest.<type>.serial` attributes are per type), so the explorer can group
  by it and put the three cases side by side. It is also the second column of every type's target table.
- the target type label names it, e.g. *Flux capacitor (none icon)*, *Hoverboard (broken icon)*. A target
  type carries no attributes of its own, so the label is the only place this can show where the type
  itself is rendered.

### Using them in an experiment

Each pseudo target type gets its own **no-op action**, so the type can be put into an experiment - which is
where its icon, or the fallback the UI renders in its place, shows up next to the selected targets. The
actions do nothing at all beyond logging that they ran:

| Action id                                                 | Label                         | Target type                                      |
|-----------------------------------------------------------|-------------------------------|--------------------------------------------------|
| `com.steadybit.extension_loadtest.nothing.flux-capacitor` | `Do nothing (Flux capacitor)` | `com.steadybit.extension_loadtest.flux-capacitor` |
| `com.steadybit.extension_loadtest.nothing.hoverboard`     | `Do nothing (Hoverboard)`     | `com.steadybit.extension_loadtest.hoverboard`     |
| ...                                                       | ...                           | ...                                              |

Every action of this extension is registered under the `Debug` **technology**; the **category** separates
these from the rest, the way `extension-aws` uses the `AWS` technology with `EC2`, `ECS`, ... categories:

| Technology | Category                 | Actions                                                        |
|------------|--------------------------|----------------------------------------------------------------|
| `Debug`    | `Loadtest`               | the long-standing loadtest actions (log, recreate, widgets, ...) |
| `Debug`    | `Loadtest broken target` | the no-op action of each pseudo target type                    |

Their labels name the type - the action picker shows the label and nothing else, so a shared *Do nothing*
across all of them would be unusable. Targets are selected `By name` via `loadtest.<type>.name`.

```bash
STEADYBIT_EXTENSION_FAKE_TARGET_TYPE_COUNT=5 \
STEADYBIT_EXTENSION_FAKE_TARGETS_PER_TYPE=10 \
./extension-loadtest
```

## Installation

### Kubernetes

Detailed information about agent and extension installation in kubernetes can also be found in
our [documentation](https://docs.steadybit.com/install-and-configure/install-agent/install-on-kubernetes).

#### Recommended (via agent helm chart)

All extensions provide a helm chart that is also integrated in the
[helm-chart](https://github.com/steadybit/helm-charts/tree/main/charts/steadybit-agent) of the agent.

You must provide additional values to activate this extension.

```
--set extension-loadtest.enabled=true \
```

Additional configuration options can be found in
the [helm-chart](https://github.com/steadybit/extension-loadtest/blob/main/charts/steadybit-extension-loadtest/values.yaml) of the
extension.

#### Alternative (via own helm chart)

If you need more control, you can install the extension via its
dedicated [helm-chart](https://github.com/steadybit/extension-loadtest/blob/main/charts/steadybit-extension-loadtest).

```bash
helm repo add steadybit-extension-loadtest https://steadybit.github.io/extension-loadtest
helm repo update
helm upgrade steadybit-extension-loadtest \
    --install \
    --wait \
    --timeout 5m0s \
    --create-namespace \
    --namespace steadybit-agent \
    steadybit-extension-loadtest/steadybit-extension-loadtest
```

#### Restricting access to the extension

The extension executes every request it receives on its port. To only admit the Steadybit agent, enable the
NetworkPolicy of the Helm chart with `--set networkPolicy.create=true` (requires a network plugin that enforces
network policies), or configure mutual TLS. See
[Extension Network Policy](https://github.com/steadybit/helm-charts/blob/main/docs/extension/network-policy.md).

### Linux package

This extension is currently not available as a Linux package.

## Extension registration

Make sure that the extension is registered with the agent. In most cases this is done automatically. See
the [documentation](https://docs.steadybit.com/install-and-configure/install-agent/extension-registration) for more
information about extension registration and how to verify.

## Version and revision

The version and revision of the extension:
- are printed during the startup of the extension
- are added as a Docker label to the image
- are available via the `version.txt`/`revision.txt` files in the root of the image
