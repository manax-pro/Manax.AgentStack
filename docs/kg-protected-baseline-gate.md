# KG protected baseline GitHub Actions workflow and artifact policy

Layer 75 wires the `kg-baseline-gate` CLI into GitHub Actions without making the default public repository workflow fail on machines that do not have a private people-memory workspace, graph workspace, and protected baseline.

## Activation

The workflow is defined at `.github/workflows/kg-protected-baseline-gate.yml` and is disabled by default. Enable it by setting the repository variable:

```text
MANAX_KG_BASELINE_GATE_ENABLED=1
```

The workflow can also be run manually with `workflow_dispatch` and `enabled=1`.

## Required repository variables

```text
MANAX_KG_BASELINE_CONFIG=config/manax-agent-stack-private.json
MANAX_KG_BASELINE_ID=<protected baseline id, optional>
MANAX_KG_BASELINE_OVERRIDE_FILE=.github/manax/kg-baseline-gate.override.json
MANAX_KG_BASELINE_FAIL_CHANGED_EVIDENCE=0
MANAX_KG_BASELINE_ARTIFACT_RETENTION_DAYS=30
```

The config must point to CI-readable people-memory and graph workspace files. The graph workspace must contain at least one protected replay baseline, unless `MANAX_KG_BASELINE_ID` selects a specific protected baseline.

## Artifacts

The workflow uploads a single immutable artifact bundle named `kg-baseline-gate-<run_id>-<run_attempt>` containing:

```text
kg-baseline-gate.json
kg-baseline-gate.jsonl
kg-baseline-gate.csv
kg-baseline-gate.summary.md
kg-baseline-gate.override.json, if present
```

The retention period is controlled by `MANAX_KG_BASELINE_ARTIFACT_RETENTION_DAYS`.

## Override policy

Accepted drift must be explicit. The override file must list `task_id`, `reason`, and optionally `outcome`, `row_hash`, and `field`. Broad wildcard overrides are not supported. Entries without `reason` are ignored by the CI gate.

Copy `.github/manax/kg-baseline-gate.override.example.json` to `.github/manax/kg-baseline-gate.override.json` only when a drift has been manually reviewed and accepted.

## Local parity

Run the same gate locally:

```bash
MANAX_KG_BASELINE_CONFIG=config/manax-agent-stack-private.json \
MANAX_KG_BASELINE_ID=protected-baseline-id \
MANAX_KG_BASELINE_OVERRIDE_FILE=.github/manax/kg-baseline-gate.override.json \
Scripts/kg_baseline_gate_ci.sh
```

Windows PowerShell:

```powershell
$env:MANAX_KG_BASELINE_CONFIG = "config/manax-agent-stack-private.json"
$env:MANAX_KG_BASELINE_ID = "protected-baseline-id"
$env:MANAX_KG_BASELINE_OVERRIDE_FILE = ".github/manax/kg-baseline-gate.override.json"
Scripts/kg_baseline_gate_ci.ps1
```

## Layer 76: SARIF and GitHub check annotations

Layer 76 extends the protected-baseline gate with PR-visible diagnostics. The `kg-baseline-gate` command can now emit two additional report formats:

```bash
manax-agent-stack kg-baseline-gate \
  --config config/manax-agent-stack-private.json \
  --baseline-id protected-baseline-id \
  --format sarif \
  --out artifacts/kg-baseline-gate/kg-baseline-gate.sarif

manax-agent-stack kg-baseline-gate \
  --config config/manax-agent-stack-private.json \
  --baseline-id protected-baseline-id \
  --format github-annotations \
  --out artifacts/kg-baseline-gate/kg-baseline-gate.github-annotations.txt
```

The SARIF report is intended for GitHub code scanning. The GitHub annotations report is plain text containing workflow command annotations. The CI wrapper prints the annotation file during the job so blockers are visible directly in the check log and PR Checks UI, while still retaining JSON, JSONL, CSV, SARIF, and Markdown artifacts for offline review.

The workflow uses `github/codeql-action/upload-sarif` only when the protected-baseline gate is enabled and SARIF upload is enabled. The upload step is `continue-on-error` because some fork, private-repository, and GitHub Enterprise configurations restrict code-scanning uploads even when the underlying KG gate result is valid. The build still fails on unapproved KG drift through the CLI exit code.

Repository variables:

| Variable | Purpose |
| --- | --- |
| `MANAX_KG_BASELINE_GATE_ENABLED` | Set to `1` to run the gate. |
| `MANAX_KG_BASELINE_SARIF_UPLOAD_ENABLED` | Set to `0` to keep SARIF only as an artifact and skip code-scanning upload. |
| `MANAX_KG_BASELINE_ARTIFACT_RETENTION_DAYS` | Retention period for JSON/JSONL/CSV/SARIF/annotation/Markdown artifacts. |


## Layer 77: PR summary and blocker deep links

Layer 77 adds PR-oriented review surfaces on top of the Layer 76 SARIF and annotation outputs.

Additional CLI formats:

```bash
./artifacts/kg-baseline-gate/manax-agent-stack kg-baseline-gate \
  --config config/manax-agent-stack-private.json \
  --format github-step-summary \
  --webui-base-url https://agent.example \
  --out artifacts/kg-baseline-gate/kg-baseline-gate.summary.md

./artifacts/kg-baseline-gate/manax-agent-stack kg-baseline-gate \
  --config config/manax-agent-stack-private.json \
  --format override-template \
  --out artifacts/kg-baseline-gate/kg-baseline-gate.override-template.json
```

The GitHub step summary groups blockers by replay outcome and severity, includes direct Knowledge Graph evidence-drilldown links when `MANAX_KG_BASELINE_WEBUI_URL` or `--webui-base-url` is configured, and embeds copy-paste accepted-drift override entries for manual review. The override template is still a draft artifact: each entry contains a `TODO` reason and must be edited before it is accepted as governance evidence.

The CI wrappers now append `kg-baseline-gate.summary.md` to `GITHUB_STEP_SUMMARY` and upload `kg-baseline-gate.override-template.json` beside the JSON, JSONL, CSV, SARIF, annotation, and Markdown artifacts. The Knowledge Graph WebUI accepts deep-link query parameters such as `kg_drill_task`, `kg_drill_record`, and `kg_drill_path` to prefill the evidence drilldown panel.

## Layer 78: Accepted-drift override review workflow

Layer 78 adds an explicit validation stage for accepted-drift override files. The generated `kg-baseline-gate.override-template.json` is intentionally not CI-ready because it contains placeholder reasons. Before an override can be used by the gate, it should be reviewed with:

```bash
./artifacts/kg-baseline-gate/manax-agent-stack kg-baseline-override-review \
  --config config/manax-agent-stack-private.json \
  --baseline-id protected-baseline-id \
  --override-file .github/manax/kg-baseline-gate.override.json \
  --format reviewed-override \
  --out artifacts/kg-baseline-gate/kg-baseline-gate.reviewed-override.json
```

The review rejects:

- file-level or entry-level reasons containing `TODO`, `TBD`, `FIXME`, or template text;
- missing `baseline_id` or a `baseline_id` that does not match the selected protected baseline;
- entries without exact `task_id`, `outcome`, and `row_hash`;
- entries that no longer match current blocking replay items;
- expired entries or expired override files;
- duplicate entries.

The CI wrapper scripts run this review automatically when `MANAX_KG_BASELINE_OVERRIDE_FILE` points to an existing file. The gate then receives the generated `kg-baseline-gate.reviewed-override.json` instead of the operator-authored draft. This makes stale or overbroad override files fail before they can mask a real KG regression.

Additional retained artifacts when an override is present:

```text
kg-baseline-gate.override-review.json
kg-baseline-gate.reviewed-override.json
```
