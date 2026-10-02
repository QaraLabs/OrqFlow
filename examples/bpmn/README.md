# Synthetic BPMN importer fixtures

These fixtures are large synthetic stress tests for the BPMN importer. Element IDs, node labels, topics, message names, mapping names, variable names, and strings use deterministic placeholder names. Repeated references and duplicate topic values stay consistent.

Each `.orq.json` file is the imported graph. Each `.import.json` file is the full importer report generated from its paired BPMN file. Reports contain only the placeholder IDs and import counts.

| Fixture | Executable elements | Sequence flows | Exclusive | Inclusive | Parallel | Service tasks | Receive tasks | Boundary events | Embedded subprocesses |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| `process_a` | 264 | 347 | 63 | 19 | 28 | 90 | 11 | 9 | 8 |
| `process_b` | 113 | 134 | 29 | 2 | 16 | 30 | 4 | 4 | 3 |

Both include default routes and EL-style conditions. The process_a fixture has 63 explicit conditions; the process_b fixture has 23. The importer represents unconditional nondefault branches as `true` conditions, except a sole unconditional exclusive-gateway route that is the implicit fallback. Imported graph condition totals are 100 and 34 respectively. Both use external service-task topics and message-backed receive tasks. Each has timer, error, and conditional event behavior; process_b also covers escalation boundaries. Neither uses forms, scripts, or BPMN loop/multi-instance characteristics; graph back-edges are retained.

The process_a fixture contains eight literal I/O mappings: three inputs on service tasks and five outputs across service tasks and plain tasks. Three values are boolean text and five are arbitrary strings. The process_b fixture has no I/O mappings. Both retain node diagram positions. Their imported graphs have zero diagnostics and pass `orqgraph.Validate`.
