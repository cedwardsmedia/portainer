# Feature shortlist for standalone Docker

Checked against `release/2.45` at `8c2f71647` on 2026-12-30. Sizes are rough: S, M, L.

## Adapt from Kubernetes features in 2.45

The source for these is public, so the design and shared components can be reused.

| #   | Feature for Docker                                                                                 | Based on                                                         | What exists today                                                                                                                                              | Size |
| --- | -------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---- |
| 1   | **Preview stack changes before deploying**: show which services, networks and volumes would change | Manifest dry-run API (`7a3973008`)                               | `pkg/libstack` has `Validate` and `Config`, but nothing compares the result with what is running                                                               | M    |
| 2   | **Stack version history and rollback**                                                             | Application rollback (`RollbackApplicationButton.tsx`)           | The stack editor already has a version picker and the file service can store versions. The regular stack API neither records versions nor accepts `rollbackTo` | M    |
| 3   | **CPU and memory columns** in the container list                                                   | Node, namespace and pod metrics (`app/react/kubernetes/metrics`) | Stats are only shown one container at a time                                                                                                                   | M    |
| 4   | **Events on container and stack pages**                                                            | `ResourceEventsDatatable`                                        | One global event list, fixed to the last 24 hours                                                                                                              | S    |
| 5   | **Host maintenance mode**: stop workloads in order, then restore them                              | Node drain options (`5d4dbb5a6`)                                 | Nothing                                                                                                                                                        | M    |
| 6   | **Volume sizes and what uses each volume**                                                         | Volumes page rework (`5b9976433`)                                | Used/unused filter only. Host storage totals exist, but come from the agent                                                                                    | S-M  |
| 7   | **View a container as YAML / export it as Compose**                                                | Resource YAML view (`218b5d590`)                                 | Inspect shows JSON as a tree or text                                                                                                                           | M    |

## Finish what is already in the Docker code

| #   | Feature                    | What exists today                                                                                                                            | Size |
| --- | -------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------- | ---- |
| 8   | **Image update indicator** | Built, for containers and Compose stacks on standalone Docker. Turn it on per environment under Host > Setup. Swarm services are not covered | Done |

## Ideas from 3.x release notes

No public source, so these need our own implementation.

| #   | Feature                                                                               | Announced in | Size |
| --- | ------------------------------------------------------------------------------------- | ------------ | ---- |
| 9   | **"Drop all capabilities" switch** on the container form                              | 3.1.0        | S    |
| 10  | **Download selected stacks as a zip** (Kubernetes only in 3.x)                        | 3.1.0        | S    |
| 11  | **Stack drift detection**: flag a stack whose services later fail (Swarm only in 3.x) | 3.0.0        | M    |
| 12  | **Image vulnerability view** (Kubernetes only in 3.x)                                 | 3.0.0        | L    |

## Not planned

Helm, ingress and Gateway API, namespaces, Kubernetes RBAC, pod security policies, KubeSolo, Talos and D2K have no useful equivalent on standalone Docker.

## Suggested order

**8** is built. Next is **4**: small and visible. Then **2** and **1**, which make changing a stack much safer.
