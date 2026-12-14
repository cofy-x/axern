# bpfnet Regression Baseline

These measurements compare eBPF and iptables on Linux Kubernetes nodes. They apply to the workloads and configuration below. Recheck behavior on the target kernel and cluster before rollout.

Use [Production Regression Runbook](production-regression-runbook.md) for the repeatable Kubernetes command matrix and [Production Alerting](production-alerting.md) for the runtime alert policy.

## Tested Configuration

The eBPF runs used these Helm values.

- `node.network.natBackend = ebpf`
- `node.network.ebpf.snatGcInterval = 1s`
- `node.network.ebpf.snatTcpClosingTimeout = 2s`
- `node.network.ebpf.snatDatagramIdleTimeout = 10s`

The equivalent `axnoded` settings follow.

- `nat_backend = "ebpf"`
- `snat_gc_interval = "1s"`
- `snat_tcp_closing_timeout = "2s"`
- `snat_datagram_idle_timeout = "10s"`

`iptables` remains a complete, explicitly selected egress backend. The eBPF backend is accepted only when both TC directions and all current pinned objects are ready; attach or reconciliation failure is fail-closed and never switches a running node to iptables.

## Validation Envelope

The baseline applies to:

- real Linux Kubernetes nodes running the `axnoded` `node-all-in-one` DaemonSet;
- `runsc` workloads launched by the axnoded Kubernetes benchmark harness;
- sandbox TCP/UDP/ICMP egress, SNAT close-path cleanup, and DaemonSet rollout recovery;
- benchmark Jobs that use the `axnoded-verify` image, not the production `node-all-in-one` image.

## Acceptance Gates

Check the following conditions on each eBPF validation run.

| Gate                                 | Required result                                                                                 |
| ------------------------------------ | ----------------------------------------------------------------------------------------------- |
| eBPF benchmark failures              | `0`                                                                                             |
| `snatAllocExhausted`                 | `0`                                                                                             |
| `snatTcpReverseMissSynAcks`          | `0`                                                                                             |
| `snatTcpNonSynMissFwdHostMismatches` | `0`                                                                                             |
| Post-GC TCP SNAT maps                | forward/reverse maps drain to `0`                                                               |
| UDP short-message post-GC state      | UDP reverse entries and translated ports drain to `0` after datagram idle timeout plus GC grace |
| Node readiness                       | every `node-all-in-one` pod returns `bpfnetctl check --json` with `.ok=true`                    |
| Dataplane mode                       | TC ingress/egress ready                                                                          |

Late TCP non-SYN misses can be healthy close-path tail traffic when failures are zero and the marker-gated risk counters above stay zero. Treat them as a bug only when they correlate with failures, host mismatches, reverse SYN-ACK misses, allocator exhaustion, or persistent post-GC map retention.

## Performance Baseline

Compare throughput and latency with runs at the same load, concurrency, and connection lifetime. Check failures and post-GC state alongside the performance numbers.

### TCP Short-Connection Churn

Short connections stress SNAT allocation, reverse lookups, close-path cleanup, and client ephemeral ports.

| Path                            | Backend    | Requests | Concurrency | Client namespaces |      RPS |       P95 | Failures |
| ------------------------------- | ---------- | -------: | ----------: | ----------------: | -------: | --------: | -------: |
| `egress_tcp_short_multi_client` | `iptables` |    90000 |          64 |                 2 | 2336.246 | 46.768 ms |        2 |
| `egress_tcp_short_multi_client` | `ebpf`     |    90000 |          64 |                 2 | 3096.424 | 48.717 ms |        0 |

Reference delta for eBPF:

- throughput: `+32.538%`
- P95 latency: `+4.169%`
- failures in 90,000 requests: 0 with eBPF and 2 with iptables

Required eBPF risk counters:

| Metric                               | Required result |
| ------------------------------------ | --------------: |
| `snatAllocExhausted`                 |               0 |
| `snatTcpReverseMissSynAcks`          |               0 |
| `snatTcpNonSynMissFwdHostMismatches` |               0 |
| `snatMapPostGc.fwdEntries`           |               0 |
| `snatMapPostGc.revEntries`           |               0 |

### TCP Steady-State Reuse And Pool

Connection reuse and pooling model steady traffic from SDK and HTTP clients.

| Path               | iptables RPS |  eBPF RPS | RPS Delta | iptables P95 |  eBPF P95 | P95 Delta | Failures |
| ------------------ | -----------: | --------: | --------: | -----------: | --------: | --------: | -------: |
| `egress_tcp_reuse` |    21085.744 | 20594.147 |   -2.331% |    12.460 ms | 13.948 ms |  +11.943% |    0 / 0 |
| `egress_tcp_pool`  |    19693.196 | 19495.942 |   -1.002% |    13.609 ms | 14.768 ms |   +8.516% |    0 / 0 |

Both paths must keep `snatAllocExhausted=0`, `snatTcpReverseMissSynAcks=0`, and post-GC forward/reverse maps at `0`.

### TCP eBPF Soak

Each eBPF workload ran six times. The table reports aggregate request counts and per-run latency statistics.

| Path                            | Runs | Requests | Failures |   Avg RPS |   Avg P95 |   Max P95 |
| ------------------------------- | ---: | -------: | -------: | --------: | --------: | --------: |
| `egress_tcp_short_multi_client` |    6 |   540000 |        0 |  3005.731 | 46.606 ms | 47.130 ms |
| `egress_tcp_reuse`              |    6 |   540000 |        0 | 23043.692 |  5.445 ms |  5.494 ms |
| `egress_tcp_pool`               |    6 |   540000 |        0 | 21665.267 |  5.932 ms |  6.102 ms |

Risk counters must stay quiet across soak:

| Path                            | `snatAllocExhausted` | `snatTcpNonSynMissFwdHostMismatches` | `snatTcpReverseMissSynAcks` |
| ------------------------------- | -------------------: | -----------------------------------: | --------------------------: |
| `egress_tcp_short_multi_client` |                    0 |                                    0 |                           0 |
| `egress_tcp_reuse`              |                    0 |                                    0 |                           0 |
| `egress_tcp_pool`               |                    0 |                                    0 |                           0 |

### UDP Coverage

The two UDP workloads use unconnected and connected sockets. Both require zero failures.

| Path                   | iptables RPS |  eBPF RPS | RPS Delta | iptables P95 |  eBPF P95 | P95 Delta | Failures |
| ---------------------- | -----------: | --------: | --------: | -----------: | --------: | --------: | -------: |
| `egress_udp`           |     9270.642 |  9093.947 |   -1.906% |    14.283 ms | 14.391 ms |   +0.761% |    0 / 0 |
| `egress_udp_connected` |    16005.389 | 16318.341 |   +1.955% |     6.888 ms |  6.671 ms |   -3.160% |    0 / 0 |

## UDP Retention Baseline

The default UDP/ICMP retention policy is optimized for short-message burst traffic:

- `snat_datagram_idle_timeout = 10s`
- `snat_gc_interval = 1s`
- benchmark post-GC grace: `BENCHMARK_SNAT_POST_GC_WAIT = 12s`
- required observability:
  - `snatMap*.fwdUdpEntries`
  - `snatMap*.revUdpEntries`
  - `snatMap*.udpTranslatedPortsUsed`

Reference unconnected UDP burst:

| Path         | Requests | Concurrency |      RPS |       P95 | Failures | `snatMappingsProgrammed` | `snatAllocExhausted` |
| ------------ | -------: | ----------: | -------: | --------: | -------: | -----------------------: | -------------------: |
| `egress_udp` |    10000 |          64 | 8531.318 | 16.565 ms |        0 |                     9103 |                    0 |

Required map behavior:

| Snapshot        |                fwd entries |                rev entries |              fwd UDP |                       rev UDP |          UDP translated ports |
| --------------- | -------------------------: | -------------------------: | -------------------: | ----------------------------: | ----------------------------: |
| `snatMapAfter`  | bounded by the idle window | bounded by the idle window | no unexpected growth | may retain until idle timeout | may retain until idle timeout |
| `snatMapPostGc` |                          0 |                          0 |                    0 |                             0 |                             0 |

Long-idle UDP sessions can outlive the tested `snat_datagram_idle_timeout`. Validate those workloads with an appropriate timeout.

## Rollout And Recovery Baseline

Check readiness and traffic after a rolling restart.

- rolling restart of `node-all-in-one` returns every DaemonSet pod to ready;
- `bpfnetctl check --json` returns `.ok=true` on every node after rollout;
- `bpfnetctl status --json` shows TC ingress/egress attached on every node;
- pinned maps and pinned programs are ready on every node;
- SNAT forward/reverse maps are `0` after post-GC smoke;
- eBPF-only post-rollout smoke across `egress_tcp_reuse`, `egress_tcp_pool`, and `egress_udp` has zero failures.

The reference post-rollout smoke result:

| Path               | Requests | Failures |       RPS |       P95 | Post-GC fwd | Post-GC rev |
| ------------------ | -------: | -------: | --------: | --------: | ----------: | ----------: |
| `egress_tcp_reuse` |    10000 |        0 | 13452.519 |  8.213 ms |           0 |           0 |
| `egress_tcp_pool`  |    10000 |        0 | 14221.048 |  7.897 ms |           0 |           0 |
| `egress_udp`       |    10000 |        0 |  9446.183 | 13.961 ms |           0 |           0 |
