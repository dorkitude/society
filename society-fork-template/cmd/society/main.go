package main

import (
	"github.com/self-governing-society/society-laws/laws"
	"github.com/self-governing-society/society/pkg/core"
)

// PROTECTED ENTRYPOINT — Owned by genesisd/platform operators.
// Citizens enact executable Go laws exclusively inside the `laws/` package.
func main() {
	core.RunMain(laws.Register)
}
