# 0002. One tool per module, over a fixed catalog of reads

- Status: Accepted
- Date: 2026-12-27

## Context

The central panel and the eight modules have some 60 read operations. One MCP tool for each would fill
the agent's context before it asked anything. One tool that takes any path would be small, but a text
written by a stranger could make the agent ask for a path nobody foresaw, with the person's token. And the
agent that reads Vigia usually also holds SSH keys and access to clusters.

## Decision

- One tool per connected module, whose `what` chooses the question, plus `vigia_attention` (all of them at
  once) and `vigia_status`.
- Every question is a GET written in `catalog.go`. There is no free-form path or query, and what writes is
  not there: it will come later, in tools of its own, so the person can allow one and not the other.
- The catalog is checked against the modules' OpenAPI contracts, kept in `testdata/contracts`.
- It runs beside the agent, over stdio, with the person's tokens. A server on the network would have to
  keep everyone's tokens.
- Each result says it is data. That lowers the risk of an agent obeying a stranger's text and does not end
  it: what protects the machines is the person approving the plan.

## Consequences

A new GET in a module is not here until someone adds it: `contracts.sh` brings the contracts and the
test points at what is missing.
