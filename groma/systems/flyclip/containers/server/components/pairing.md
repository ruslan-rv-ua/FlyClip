---
type: C4 Component
title: Pairing
status: stable
groma:
  id: pairing
  parent: server
  code:
    - scanner: go
      file: server/pairing.go
    - scanner: go
      file: server/qr_svg.go
---

## Relationships

| Source | Target | Description | Technology |
| --- | --- | --- | --- |
| [server/pairing.go](../../../../../../server/pairing.go) | [server/page.go](../../../../../../server/page.go) | Shows phone pages | Go (page.write) |
