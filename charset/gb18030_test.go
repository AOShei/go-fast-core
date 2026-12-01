package charset

import "testing"

// The two-byte pairs where the Encoding Standard's index-gb18030 (as of
// 2024, after GB18030-2022) differs from Python's gb18030 codec, from
// which the table was made before: the standard's code points, not the
// Private Use Area. The four-byte forms of the same characters decode to
// them too, by the standard's ranges.
func TestGB18030StandardIndex(t *testing.T) {
	for _, c := range []struct {
		in   string
		want rune
	}{
		{"\xa3\xa0", 0x3000},
		{"\xa1\xa1", 0x3000},
		{"\xa6\xd9", 0xFE10}, {"\xa6\xda", 0xFE12}, {"\xa6\xdb", 0xFE11}, {"\xa6\xdc", 0xFE13},
		{"\xa6\xdd", 0xFE14}, {"\xa6\xde", 0xFE15}, {"\xa6\xdf", 0xFE16}, {"\xa6\xec", 0xFE17},
		{"\xa6\xed", 0xFE18}, {"\xa6\xf3", 0xFE19},
		{"\xa8\xbc", 0x1E3F},
		{"\xfe\x59", 0x9FB4}, {"\xfe\x61", 0x9FB5}, {"\xfe\x66", 0x9FB6}, {"\xfe\x67", 0x9FB7},
		{"\xfe\x6d", 0x9FB8}, {"\xfe\x7e", 0x9FB9}, {"\xfe\x90", 0x9FBA}, {"\xfe\xa0", 0x9FBB},
		{"\x84\x31\x82\x36", 0xFE10},
		{"\x82\x35\x90\x37", 0x9FB4},
		{"\x81\x35\xf4\x37", 0xE7C7}, // pointer 7457, which the standard names
	} {
		got, invalid := decodeAll(t, []byte(c.in), GB18030)
		if got != string(c.want) || invalid != 0 {
			t.Errorf("% X: %q (%d invalid), want %U", c.in, got, invalid, c.want)
		}
	}
	// The table has every pointer of the index, 0 to 23939: 126 lead
	// bytes by 190 trail bytes.
	tab := tableGB18030.get()
	n := 0
	for lead := 0x81; lead <= 0xFE; lead++ {
		for trail := 0x40; trail <= 0xFE; trail++ {
			if trail != 0x7F && tab.pair(byte(lead), byte(trail)) != 0 {
				n++
			}
		}
	}
	if n != 23940 {
		t.Errorf("%d pairs, want 23940", n)
	}
}
