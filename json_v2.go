//go:build goexperiment.jsonv2

package gofastcore

// jsonInvalid is what encoding/json writes for a byte that is not UTF-8.
// Built on encoding/json/v2, as it is where the jsonv2 experiment is on
// (by default from Go 1.27), it writes U+FFFD as it is, in UTF-8.
const jsonInvalid = "\xef\xbf\xbd"

// jsonDepthAlways says whether encoding/json bounds the nesting of what it
// writes on one line too: built on encoding/json/v2, it always does.
const jsonDepthAlways = true
