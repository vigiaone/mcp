# Changelog

## 0.2.0 (2026-12-30)

- `inspeciona` answers two more questions: `groups` (what to solve, one group per image or rule, worst first) and
  `problems` (the open findings by CVE or rule). The other modules' contracts are up to date.

## 0.1.0 (2026-12-27)

- The first version: an MCP server over stdio that reads the central panel and the eight modules.
  `vigia_attention` asks all of them at once, `vigia_status` says which are connected, and there is one
  tool per module. It only reads.
