package v8math

import (
	"bufio"
	"compress/gzip"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
)

// powReadHexRows reads whitespace-separated 16-digit hex columns.
func powReadHexRows(t *testing.T, path string) [][]uint64 {
	t.Helper()
	var rows [][]uint64
	sc := bufio.NewScanner(openData(t, path))
	for sc.Scan() {
		var row []uint64
		for _, w := range strings.Fields(sc.Text()) {
			v, err := strconv.ParseUint(w, 16, 64)
			if err != nil {
				t.Fatalf("bad line %q: %v", sc.Text(), err)
			}
			row = append(row, v)
		}
		rows = append(rows, row)
	}
	return rows
}

func powSameBits(a, b uint64) bool {
	fa, fb := math.Float64frombits(a), math.Float64frombits(b)
	return a == b || (fa != fa && fb != fb)
}

// TestPowNode compares Pow with Node.js 24 Math.pow (testdata/node_pow.txt,
// columns: x, y, Math.pow(x, y)).
func TestPowNode(t *testing.T) {
	rows := powReadHexRows(t, "testdata/node_pow.txt.gz")
	bad, exactNaN := 0, 0
	for _, r := range rows {
		x, y := math.Float64frombits(r[0]), math.Float64frombits(r[1])
		got := math.Float64bits(Pow(x, y))
		if got == r[2] {
			exactNaN++
		}
		if !powSameBits(got, r[2]) {
			bad++
			if bad <= 20 {
				t.Errorf("Pow(%v [%016x], %v [%016x]) = %016x, node %016x", x, r[0], y, r[1], got, r[2])
			}
		}
	}
	t.Logf("node: %d pairs, %d mismatches (%d bit-identical including NaN payloads)", len(rows), bad, exactNaN)
}

// openData opens a gzipped reference file of testdata.
func openData(t *testing.T, path string) io.Reader {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	return z
}
