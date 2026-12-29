package main

import (
	"github.com/lux-society/society-laws/laws"
	"github.com/lux-society/society/pkg/core"
)

// PROTECTED ENTRYPOINT — Owned by genesisd/platform operators.
// Citizens enact executable Go laws exclusively inside the `laws/` package.
func main() {
	core.RunMain(laws.Register)
}
