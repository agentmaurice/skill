# Reliability

An Agent can declare reliability commitments (what it promises), probes
(Workflows that read the evidence) and test cases. The server measures; you
read, report and explain. Never state a business result from an inventory.

## Check that the server offers it

Run `inception_agent_doctor` and read its `reliability` block (summary:
`capabilities.reliability`; full JSON: `observed_state.reliability`).

- No `reliability` block: the server does not offer the reliability tools.
  Say so before anything else and attempt neither a reading nor a report.
- `qualification: "inventory_only"` and `permissions_checked: false`: the block
  lists registered tools. It does not prove that your credential may call them.
- `maurice doctor` prints a local `reliability` block that is never checked
  against the server (`checked: false`): it names the tools and permissions
  only.

## Read before you conclude

| Tool | Use | Permission |
|---|---|---|
| `inception_reliability_read` | commitments, last reading and freshness | `read` |
| `inception_reliability_incidents_list` | incidents of the Agent, newest first (supports `include_application_incidents`) | `read` |
| `inception_reliability_incident_get` | one incident and its history | `read` |
| `inception_reliability_repairs_list` | recorded repair records for the Agent | `read` |
| `inception_reliability_repair_get` | one repair record and its details | `read` |
| `inception_reliability_improvements_list` | improvement proposals for the Agent | `read` |
| `inception_reliability_improvement_get` | one improvement proposal and its status | `read` |
| `inception_reliability_incident_report` | report an incident | `runtime_tool_call`, guided mode only |

The CLI mirrors these read-only surfaces:

```bash
maurice reliability status
maurice reliability incidents
maurice reliability repairs
maurice reliability improvements
```

Improvement lifecycle mutations (`try` and `revert`) are human-only actions in
Home or Studio. Agents and CLI automation may inspect improvement proposals but
must never trigger `try` or `revert` on a human's behalf.

Four separate facts, never merged:

1. **Inventory**: a tool or reader is listed. It proves nothing.
2. **Permission**: your credential may call it. Only a call proves it.
3. **Reader**: the probe read the evidence. Only a reading proves it
   (`last_status` `complete` or `partial`).
4. **Freshness**: the reading is recent enough (`freshness: "fresh"`).

In the Doctor block, each commitment carries `verification` (`done` only after
a reading), `reader_catalog` (an inventory), `to_request` and `next_action`.
Follow `next_action`; when `to_request.kind` is `capability` or `permission`,
ask the user for exactly that reader and stop: do not work around it.

`verification: "not_done"` means "not verified", never "broken" and never
"fine". Say "not verified" to the user, with the reason.

## Report an incident

`inception_reliability_incident_report` records the incident as coming from
your credential (an Agent identity, not a person). It changes no configuration
and starts nothing. Always pass a stable `idempotency_key`: repeating the call
returns the same incident. Pass `execution_id` only for an execution of this
Agent. You see the incidents that belong to no Application; reports made by
people inside an Application are not visible to you. `reported_by_me` and
`mine` describe a person: they are always `false` for you, even on your own
report; `actor_kind: "agent"` on the event marks it.

## Write commitments

Commitments, probes and their test cases are authored through the Agent Spec
rail (see [Agent Spec V2 authoring](agent-spec-v2.md)). A commitment with a
probe needs a test case that cites it, runs the probe Workflow and checks its
output with a `result_jsonpath` assertion; otherwise `check` refuses the
project (`commitment_case_missing`). A Module can carry commitments: prefer
installing the Module over rewriting its commitment.

## Compatibility

Before any mutation, compare what you observe with what you expect: the
contract headers accepted by the server, the `reliability` block of Doctor and
its `schema_version`. An older server or an out-of-date Skill is reported to
the user first; nothing is written until the versions agree.
