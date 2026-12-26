package media

import (
	"bytes"
	"compress/zlib"
	"io"
	"regexp"
	"strconv"
)

// The number of pages of a PDF is read from its page tree: the document's
// catalog names the root of the tree, whose /Count is the total. That takes a
// look at the file's objects, not a PDF library.

// maxInflated bounds what is unpacked from the compressed objects of one PDF.
const maxInflated = 16 << 20

// minUnpackCost is what the smallest compressed object counts for in that, so
// their number is bounded too.
const minUnpackCost = 4 << 10

// maxObjects is how many objects are looked at. The number of pages of a file
// with more is not known, so that no file can make the server list millions.
const maxObjects = 200_000

// maxObjectHead bounds the list of numbers and offsets at the start of one
// compressed object; writers put a few hundred objects in each.
const maxObjectHead = 256 << 10

// maxPages is more pages than a file within the upload limit has.
const maxPages = 1_000_000

var (
	pdfObject  = regexp.MustCompile(`(?:^|[^0-9])(\d{1,10})\s+\d{1,5}\s+obj\b`)
	pdfRoot    = regexp.MustCompile(`^/Root\s+(\d{1,10})\s+\d{1,5}\s+R\b`)
	pdfPages   = regexp.MustCompile(`/Pages\s+(\d{1,10})\s+\d{1,5}\s+R\b`)
	pdfCount   = regexp.MustCompile(`/Count\s+(\d{1,10})\b`)
	pdfObjStm  = regexp.MustCompile(`/Type\s*/ObjStm\b`)
	pdfFirst   = regexp.MustCompile(`/First\s+(\d{1,10})\b`)
	pdfStream  = regexp.MustCompile(`^stream\r?\n`)
	pdfEndings = [][]byte{[]byte("endobj"), []byte("stream")}
)

// pageCount is how many pages the PDF has, or nil when it cannot be read.
func pageCount(data []byte) *int {
	root := lastRoot(data)
	if root == nil {
		return nil
	}
	objects := pdfObjects(data)
	catalog := objects[string(root)]
	tree := pdfPages.FindSubmatch(catalog)
	if tree == nil {
		return nil
	}
	count := pdfCount.FindSubmatch(objects[string(tree[1])])
	if count == nil {
		return nil
	}
	n, err := strconv.Atoi(string(count[1]))
	if err != nil || n < 1 || n > maxPages {
		return nil
	}
	return &n
}

// lastRoot is the object number of the catalog the last trailer names, which is
// the one in use, or nil.
func lastRoot(data []byte) []byte {
	for at := bytes.LastIndex(data, []byte("/Root")); at >= 0; at = bytes.LastIndex(data[:at], []byte("/Root")) {
		if m := pdfRoot.FindSubmatch(data[at:]); m != nil {
			return m[1]
		}
	}
	return nil
}

// pdfObjects maps object numbers to the start of each object: its dictionary.
// An object written again later in the file, as an edit does, replaces the
// earlier one. There are none when the file has more than maxObjects.
func pdfObjects(data []byte) map[string][]byte {
	out := map[string][]byte{}
	left := int64(maxInflated)
	found := pdfObject.FindAllSubmatchIndex(data, maxObjects+1)
	if len(found) > maxObjects {
		return nil
	}
	for i, m := range found {
		// No further than the next object, so the file is read once however
		// many objects lack an ending.
		end := len(data)
		if i+1 < len(found) {
			end = found[i+1][2]
		}
		dict := data[m[1]:end]
		for _, ending := range pdfEndings {
			if at := bytes.Index(dict, ending); at >= 0 {
				dict = dict[:at]
			}
		}
		out[string(data[m[2]:m[3]])] = dict
		if pdfObjStm.Match(dict) {
			left -= max(minUnpackCost, unpackObjects(data[m[1]+len(dict):], dict, left, out))
		}
	}
	return out
}

// unpackObjects adds the objects of one object stream, whose text starts with
// pairs of object number and offset, and reports how many bytes it unpacked.
func unpackObjects(rest, dict []byte, limit int64, out map[string][]byte) int64 {
	first, start := pdfFirst.FindSubmatch(dict), pdfStream.FindIndex(rest)
	if first == nil || start == nil || limit <= 0 {
		return 0
	}
	z, err := zlib.NewReader(bytes.NewReader(rest[start[1]:]))
	if err != nil {
		return 0
	}
	// A damaged end still leaves the objects before it.
	text, _ := io.ReadAll(io.LimitReader(z, limit))
	at, err := strconv.Atoi(string(first[1]))
	if err != nil || at > min(len(text), maxObjectHead) {
		return int64(len(text))
	}
	head := bytes.Fields(text[:at])
	for i := 0; i+1 < len(head); i += 2 {
		from, err := strconv.Atoi(string(head[i+1]))
		if err != nil || from < 0 || from > len(text)-at {
			break
		}
		to := len(text) - at
		if i+3 < len(head) {
			if next, err := strconv.Atoi(string(head[i+3])); err == nil && next >= from && next < to {
				to = next
			}
		}
		out[string(head[i])] = text[at+from : at+to]
	}
	return int64(len(text))
}
