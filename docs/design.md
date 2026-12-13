# Bloom Filter Architecture

This document describes the filter package only. It does not cover the CLI, HTTP server, browser UI, or application-level storage of inserted values.

## 1. Construction and sizing

The constructor accepts an expected item count `n` and target false-positive probability `p`. It validates the inputs, derives the bit/counter count `m` and hash count `k`, then allocates the selected storage.

```mermaid
flowchart LR
    A["Expected items n<br/>Target FPR p"] --> B["Validate n & p"]
    B --> C["Calculate dimensions<br/>m = ceil(-n ln(p) / (ln 2)^2)<br/>k = round((m / n) ln 2)"]
    C --> D{"Filter type"}
    D --> E["Bloom Filter<br/>allocate ceil(m / 64) uint64 words"]
    D --> F["Counting Filter<br/>allocate ceil(m / 2) bytes<br/>two 4-bit counters per byte"]
```

`m` is the number of logical positions. In a regular filter each position is a bit; in a counting filter each position is a 4-bit counter with a maximum value of 15.

## 2. Shared key-to-position pipeline

Both filter types use the same sizing and hash-index logic. The original key is not retained by either filter.

```mermaid
flowchart LR
    A["Input key bytes"] --> B["FNV-1a 64-bit<br/>compute h1 and h2"]
    B --> C["Double hashing<br/>gᵢ(key) = (h1 + i × h2) mod m"]
    C --> D["k logical positions"]
    D --> E{"Filter storage"}
    E --> F["Bloom bitset"]
    E --> G["Counting counters"]
```

Double hashing derives the `k` positions from two base hashes instead of hashing the key independently `k` times. Hashing and index calculation happen before taking the storage lock; `m` and `k` are immutable after construction.

## 3. Regular Bloom Filter operations

```mermaid
flowchart TD
    A["Insert or Contains(key)"] --> B["Compute k positions"]
    B --> C{"Operation"}
    C -->|Insert| D["Acquire exclusive lock"]
    D --> E["Set every selected bit to 1"]
    E --> F["Increment insertion-operation count"]
    C -->|Contains| G["Acquire shared lock"]
    G --> H{"Are all selected bits 1?"}
    H -->|No| I["Definitely absent"]
    H -->|Yes| J["Possibly present"]
    C -->|Statistics| K["Acquire shared lock"]
    K --> L["Read count and estimate FPR"]
```

The insertion count measures successful insert operations, not unique keys. A zero bit proves absence; all-one positions indicate possible membership and can be a false positive. This filter has no deletion operation.

## 4. Counting Bloom Filter operations

### Insert

Repeated hash positions must be counted more than once for a single key. The filter aggregates those increments and checks every affected counter before changing any storage.

```mermaid
flowchart TD
    A["Insert(key)"] --> B["Compute k positions"]
    B --> C["Aggregate duplicate positions"]
    C --> D["Acquire exclusive lock"]
    D --> E{"Would any counter exceed 15?"}
    E -->|Yes| F["Return ErrCounterOverflow<br/>leave filter unchanged"]
    E -->|No| G["Apply all increments"]
    G --> H["Increment insertion-operation count"]
```

### Contains and Remove

```mermaid
flowchart TD
    A["Contains or Remove(key)"] --> B["Compute k positions"]
    B --> C{"Operation"}
    C -->|Contains| D["Acquire shared lock"]
    D --> E{"Are all selected counters > 0?"}
    E -->|No| F["Definitely absent"]
    E -->|Yes| G["Possibly present"]
    C -->|Remove| H["Acquire exclusive lock"]
    H --> I["Check membership and aggregate<br/>repeated positions"]
    I --> J{"Can every counter be<br/>decremented safely?"}
    J -->|No| K["Return false<br/>leave filter unchanged"]
    J -->|Yes| L["Decrement all counters"]
    L --> M["Decrement insertion-operation count"]
```

Removal is approximate: a false-positive membership result does not prove that the key was inserted. Callers should remove only values they know were inserted. Removal holds the exclusive lock for verification and all decrements so no other operation can observe or create a partial update.

## 5. Concurrency and package boundaries

```text
internal/bloom/
├── bloom.go       # Filter, shared dimension calculation, FNV-1a and index calculation
├── counting.go    # CountingFilter and packed-counter operations
├── bloom_test.go
└── counting_test.go
```

Each filter owns its storage and an `RWMutex`:

| Operation | Lock | State affected |
| --- | --- | --- |
| Bloom `Insert` | Exclusive | Bits and insertion count |
| Bloom `Contains` | Shared | Reads bits |
| Counting `Insert` | Exclusive | Counters and insertion count; overflow is all-or-nothing |
| Counting `Contains` | Shared | Reads counters |
| Counting `Remove` | Exclusive | Membership verification, counter decrements, and insertion count as one operation |
| Statistics | Shared | Reads insertion count and derives the estimated FPR |

Mutable storage is private. All concurrent callers must use the filter methods so locking and invariants remain centralized.
