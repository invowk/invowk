---
name: d2-diagrams
description: D2 diagram generation and maintenance for Invowk architecture documentation. Use when creating or editing `.d2` files (`docs/diagrams/`), C4 diagrams, sequence diagrams, flowcharts, diagram renders (`make render-diagrams`), or when a user explicitly requests a repository diagram. D2 is the default for new Invowk diagrams.
---

# D2 Diagrams

Use D2 for new repository diagrams. Keep this file focused on the Invowk
workflow; load only the reference for the requested diagram type.

## Reference Router

| Need | Read |
|---|---|
| Validation, repair loop, CI integration | [references/agent-workflow.md](references/agent-workflow.md) |
| C4 context/container/component views | [references/c4-diagrams.md](references/c4-diagrams.md) |
| Sequence diagrams | [references/sequence-diagrams.md](references/sequence-diagrams.md) |
| Flowcharts and readability | [references/flowcharts.md](references/flowcharts.md) |
| Dagre, ELK, or TALA selection | [references/layout-engines.md](references/layout-engines.md) |
| Docusaurus/GitHub rendering | [references/docusaurus-github.md](references/docusaurus-github.md) |

## Repository Workflow

1. Identify the existing diagram and every source/render consumer. For new
   diagrams, place the `.d2` source with the repository's current diagram
   sources and follow the adjacent naming convention.
2. Choose the smallest diagram type that communicates the relationship:
   flowchart for branching flow, sequence for interactions over time, and C4
   for system/package boundaries.
3. Edit the D2 source. Set an explicit direction for ordinary graphs and use
   semantic shapes.
4. Format and validate the edited source:

   ```bash
   d2 fmt path/to/diagram.d2
   d2 fmt path/to/diagram.d2 --check
   d2 validate path/to/diagram.d2
   ```

   **Gotcha:** `d2 validate` (v0.10.1) catches syntax errors, many compile-time
   errors (unknown shapes, invalid `direction`, invalid `style.*` keywords,
   unresolved `${var}`), and source warnings (`[deprecated-sequence-diagram]`,
   `[markdown-in-hover-tooltip]`), while layout-engine constraints (such as TALA
   `near` targets) are checked only when compiling. Both CI (`validate-diagrams.yml`)
   and the local loop run a temporary `--layout=tala` compile step alongside
   `d2 validate`, so verify step 5 renders cleanly before trusting an edit.

5. Render and run repository guardrails:

   ```bash
   make render-diagrams
   make check-diagram-renders
   make check-diagram-readability
   ```

6. Review the source and SVG diffs together. Commit both when the render
   changes.

The repository render script owns layout-engine probing and deterministic
render flags. Prefer it over reconstructing a direct D2 render command.

## Required Readability Invariants

For flowcharts:

- define an explicit oval Start node and a visible edge from it;
- set `direction: down` or `direction: right`;
- label every outgoing decision edge;
- keep one clear primary entry path; and
- run `make check-diagram-readability`.

`scripts/check-diagram-readability.sh` is literal about the Start node: name it
`Start`, open its `{` on the `Start:` line, and put `shape: oval` on its own line
inside the block. The one-line form `Start: "Begin" { shape: oval }` fails the
check. The edge target after `Start ->` must be an unquoted identifier.

```d2
Start: "Begin" {
  shape: oval
}
Start -> Check
```

For person shapes, set consistent explicit dimensions because label width can
distort the shape. Existing diagrams use `width: 70` and `height: 100`.

Quote edge labels containing D2 syntax characters such as `\n`, brackets,
braces, or colons. Avoid literal `$` in labels unless intentionally using D2
substitution syntax.

## Annotations (v0.10.1+)

D2 `v0.10.1` supports non-layout-altering `annotation` overlays on shapes and
connections (`shape: highlight`, `box`, `circle`, `underline`, `brace`, `cross`,
`arrow`, `trace`, or `lasso`, with optional Markdown notes, `near`,
`style.stroke`, and `style.font-color`). Use annotations sparingly on C4
diagrams to call out critical architectural invariants without disturbing the
underlying layout.

```d2
runtime_virtual: Virtual-Sh Runtime {
  annotation: |md
    **Not a sandbox:** allowed host binaries run natively.
  | {
    shape: highlight
    style: {
      stroke: "#D97706"
      font-color: "#92400E"
    }
  }
}
```

**Reserved keyword:** `annotation` is a reserved keyword in D2 `v0.10.1+`.
Never name a shape `annotation` unquoted; quote it (`"annotation": ...`) if a
diagram ever needs a node with that label.

## Layout and Determinism

Repository diagrams normally declare TALA in the D2 config (TALA is open source
and bundled directly with D2 `v0.9.0+`, including `v0.10.1`):

```d2
vars: {
  d2-config: {
    layout-engine: tala
  }
}
```

Keep `vars.d2-config` layout-only and pass `--tala-seeds` on the CLI rather
than setting `vars.d2-config.data.tala-seeds` (which overrides CLI flags in
`v0.9.0+`). Do not hard-code assumptions about seed flags;
`scripts/render-diagrams.sh` probes the installed D2 binary (`d2 layout tala`)
and applies `--tala-seeds=100` when supported. Use
`./scripts/render-diagrams.sh --allow-elk` only for the documented local preview
fallback, not as the committed production-render contract.

## Synchronization Triggers

Evaluate and update diagrams when code changes alter package boundaries,
component relationships, runtime/discovery selection, execution sequences, or
external integrations. A code change is not complete until affected diagrams
have been checked even when no diagram edit is ultimately necessary.

Before completion, confirm:

- edited `.d2` files format and validate;
- repository render and readability gates pass;
- generated SVGs match their source hashes;
- source and render diffs communicate the same architecture; and
- documentation links still target the generated assets.
