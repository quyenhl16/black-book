# hrw

Weighted rendezvous hashing (HRW) for deterministic key-to-node routing.

## Features

- Deterministic node pick by key
- Configurable node weight
- Validation for empty node list and invalid node config

## Scoring formula

```text
score = weight / -ln(u)
u in (0,1), derived from sha256(key + "\0" + nodeID)
```

## Quick usage

```go
package main

import (
	"fmt"

	"black-book/pkg/hrw"
)

func main() {
	nodes := []hrw.Node{
		{ID: "node-a", Weight: 1},
		{ID: "node-b", Weight: 2},
	}

	picker, err := hrw.NewPicker(nodes)
	if err != nil {
		panic(err)
	}

	selected := picker.Pick("user:1001")
	fmt.Println(selected.ID)
}
```

## Tests

- Distribution test for equal weights with 3, 5, 10 nodes
- Distribution test for weighted nodes (1:2:3)
- Validation test for invalid input

Run:

```bash
go test ./pkg/hrw -v
```
