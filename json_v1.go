//go:build !goexperiment.jsonv2

package gofastcore

// jsonInvalid is what encoding/json writes for a byte that is not UTF-8.
// Its first implementation, which a build without the jsonv2 experiment
// has (Go 1.25), escapes U+FFFD.
const jsonInvalid = `\ufffd`

// jsonDepthAlways says whether encoding/json bounds the nesting of what it
// writes on one line too. Its first implementation bounds it only where
// it indents, which it does after the fact with a scanner that stops past
// jsonMaxDepth.
const jsonDepthAlways = false
