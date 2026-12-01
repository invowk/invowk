# Layout Engines

D2 supports multiple layout engines, each with different strengths. Choosing the right engine significantly impacts diagram quality and rendering performance.

## Engine Comparison

| Engine | Availability | Routing | Speed | Best For |
|--------|--------------|---------|-------|----------|
| **dagre** | Bundled | Basic | Fast | Simple diagrams, quick drafts |
| **ELK** | Bundled | Orthogonal | Medium | Complex graphs and dense relationships |
| **TALA** | Bundled (open source, v0.9.0+) | Constraint-aware | Medium | Layouts needing relative positioning (`near` to other objects) |

## Configuration

Set the layout engine in your D2 file:

```d2
vars: {
  d2-config: {
    layout-engine: tala  # or: dagre, elk
  }
}
```

Or via command line:

```bash
d2 --layout=tala diagram.d2 output.svg
d2 --layout=elk diagram.d2 output.svg
d2 --layout=dagre diagram.d2 output.svg
```

An explicit `--layout` flag overrides the file's `d2-config` engine (`d2 --debug` prints which
layout plugin was used).

## Dagre (Default)

**Dagre** is D2's default layout engine. It's free, fast, and produces good results for most diagrams.

### Strengths

- Fast rendering
- Good for hierarchical layouts
- No cost, bundled with D2
- Predictable output

### Weaknesses

- Limited control over positioning
- May produce suboptimal layouts for complex graphs
- Less sophisticated edge routing

### When to Use

- Quick drafts and prototypes
- Simple flowcharts
- When render speed matters

### Example

```d2
vars: {
  d2-config: {
    layout-engine: dagre
  }
}

a -> b -> c
a -> d -> c
```

## ELK (Eclipse Layout Kernel)

**ELK** provides more sophisticated algorithms than dagre, with better edge routing and crossing minimization.

### Strengths

- Orthogonal edge routing
- Better crossing minimization
- Good for complex graphs
- Free and open source

### Weaknesses

- Slower than dagre
- Less intuitive manual positioning
- May struggle with very large diagrams

### When to Use

- Complex dependency graphs
- When edge crossings are a problem
- Architectural diagrams with many connections
- Local preview when comparing against TALA (`--allow-elk`)

### Configuration Options

ELK options can be passed as CLI flags or set in `vars.d2-config.data` (in v0.10.0+; an `elk: {...}`
block directly inside `d2-config` fails to compile with `"elk" needs a value`). `d2 layout elk`
lists them; in v0.10.1:

```bash
d2 --layout=elk \
  --elk-algorithm layered \
  --elk-nodeNodeBetweenLayers 70 \
  --elk-edgeNodeBetweenLayers 40 \
  --elk-nodeSelfLoop 50 \
  --elk-padding "[top=50,left=50,bottom=50,right=50]" \
  diagram.d2 output.svg
```

The values shown are the defaults. ELK is a local preview engine in this repository, so these
flags never belong in committed render commands.

## TALA (Terrastruct Auto Layout Algorithm)

**TALA** is D2's native, constraint-oriented layout and edge-routing engine. Starting in
D2 `v0.9.0` (Invowk pins `v0.10.1`), TALA is open source and bundled directly with D2—no
separate plugin installation, `--tala` installer flag, or API token is required.

### Strengths

- `near` keyword for relative positioning
- Container-aware algorithms
- Deterministic with seeds
- Useful when the diagram needs explicit relative-layout constraints

### Weaknesses

- Slightly slower than dagre
- Default `[1,2,3]` seed selection can vary across versions if not pinned via `--tala-seeds`

### Unique Features

#### Grid Layouts

Grids are not TALA-only: D2 lays out `grid-*` containers itself, and dagre and ELK render the
same grid (checked with D2 v0.10.1). TALA is still the repository engine for the rest of the diagram.

```d2
vars: {
  d2-config: {
    layout-engine: tala
  }
}

services: {
  grid-columns: 3

  auth: Auth
  users: Users
  orders: Orders
  products: Products
  payments: Payments
  notifications: Notifications
}
```

#### `near` Positioning

```d2
vars: {
  d2-config: {
    layout-engine: tala
  }
}

server: Web Server

# Position database near the server
db: Database {
  near: server
}

# Position at specific locations
title: System Architecture {
  near: top-center
}

legend: Legend {
  near: bottom-right
}
```

**Valid `near` values:**

- Relative to element: `near: element-name`
- Absolute positions:
  - `top-left`, `top-center`, `top-right`
  - `center-left`, `center`, `center-right`
  - `bottom-left`, `bottom-center`, `bottom-right`

#### Deterministic Seeds

**Use `--tala-seeds` CLI flag for reproducible layouts:**

```bash
# Seed 100 provides optimal compactness for flowcharts while maintaining C4 quality
d2 --layout=tala --tala-seeds=100 diagram.d2 diagram.svg
```

> **⚠️ Note:** Putting `tala-seeds` directly inside `vars.d2-config` fails to compile (`"tala-seeds" is not a valid config`). While D2 `v0.9.0+` supports `vars.d2-config.data.tala-seeds` (which takes precedence over `--tala-seeds`), Invowk keeps `d2-config` layout-only and passes `--tala-seeds=100` from `scripts/render-diagrams.sh`.

### When to Use

- Production documentation
- When layout quality matters
- Grid-based architectures
- When you need `near` positioning
- Committed repository renders (`make render-diagrams` applies the deterministic seed)

### Verification and Availability

TALA is bundled as `tala (built-in)` in D2 `v0.9.0+` (`v0.10.1` pinned in this repository):

```bash
# Check bundled layout engines and TALA flags
d2 layout
d2 layout tala
```

Do not pass `--tala` to `d2lang.com/install.sh` (removed in `v0.9.0+`) and do not configure `TSTRUCT_TOKEN` or separate TALA plugins for CI or local renders.

## Engine Selection Guide

### Decision Tree

```
Is this a quick draft?
├─ Yes → Use dagre
└─ No → Is this a committed Invowk diagram?
         ├─ Yes → Use TALA (bundled in v0.10.1)
         └─ No → Is the graph complex?
                  ├─ Yes → Use ELK or TALA
                  └─ No → Use dagre
```

### By Diagram Type

| Diagram Type | Recommended Engine |
|--------------|-------------------|
| C4 Architecture | TALA (or ELK) |
| Sequence Diagram | dagre |
| Simple Flowchart | dagre |
| Complex Flowchart | TALA |
| Grid Layout | Any engine (grids are laid out by D2 itself) |
| Dependency Graph | ELK or TALA |
| State Machine | dagre or ELK |
| Network Topology | TALA |

## Performance Considerations

### Rendering Speed

```
dagre < ELK < TALA
(fastest)    (slowest)
```

### Diagram Size Limits

| Engine | Recommended Max Nodes |
|--------|----------------------|
| dagre | 200 |
| ELK | 150 |
| TALA | 100 |

For larger diagrams, consider splitting into multiple files.

## Comparison Examples

### Simple Graph

All engines produce similar results:

```d2
a -> b -> c -> d
```

### Complex Graph

Differences become apparent:

```d2
vars: {
  d2-config: {
    layout-engine: tala  # Try switching to dagre or elk
  }
}

# For deterministic output, use CLI flag: d2 --layout=tala --tala-seeds=100

# Complex interconnections
a -> b
a -> c
a -> d
b -> e
b -> f
c -> e
c -> g
d -> f
d -> g
e -> h
f -> h
g -> h
```

### Grid Layout (All Engines)

```d2
vars: {
  d2-config: {
    layout-engine: tala
  }
}

dashboard: Dashboard Components {
  grid-columns: 3
  grid-gap: 16

  header: Header
  sidebar: Sidebar
  main: Main Content
  footer: Footer
  nav: Navigation
  widgets: Widgets
}
```

## No Fallback for Committed Renders

This repository has no engine fallback. Committed renders require TALA and go through
`make render-diagrams` (`scripts/render-diagrams.sh` probes TALA and exits with an error when it
is missing). `./scripts/render-diagrams.sh --allow-elk` (or `INVOWK_ALLOW_ELK_DIAGRAMS=1`) renders
with ELK for local preview only; never commit those SVGs. In CI, `.github/workflows/validate-diagrams.yml`
validates syntax, runs a temporary-output `--layout=tala` smoke compile across all 23 production
`.d2` files (using D2 `v0.10.1`'s bundled TALA with no token required), checks flowchart
readability, and verifies committed SVG render manifests without cross-OS SVG byte diffs.

If a diagram must also render elsewhere without TALA, avoid TALA-only features (`near`
pointing at another object) so it stays portable:

```d2
# Works with any engine
vars: {
  d2-config: {
    layout-engine: tala
  }
}

a -> b -> c
```

## Best Practices

1. **Default to TALA for production** - Best quality
2. **Use dagre for quick iterations** - Fastest feedback
3. **Always set seeds with TALA** - Reproducible builds
4. **Avoid TALA-only features for portability** - If sharing files
5. **Test with target engine** - Layouts differ between engines
6. **Document engine requirements** - In project README
7. **No ELK fallback for committed renders** - ELK is a local preview (`--allow-elk`) only
