---
type: C4 Component
title: LAN Network Info
status: stable
groma:
  id: network-info
  parent: server
  code:
    - scanner: go
      file: server/netinfo.go
  technology: Go (net)
description: Primary and secondary local IPv4 address detector
---

Probes the OS default outbound IPv4 route and enumerates active non-loopback, non-link-local IPv4 adapters with RFC1918 fallback so the localhost Web UI can present the PC's primary LAN address and any secondary interfaces for client configuration.

## Relationships

| Source | Target | Description | Technology |
| --- | --- | --- | --- |
| [LAN Network Info](network-info.md "network-info") | [Windows OS](../../../../../externals/windows-os.md "windows-os") | Inspects network interfaces | OS network stack / routing table |
