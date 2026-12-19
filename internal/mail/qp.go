package mail

import (
	"bytes"
	"mime/quotedprintable"
	"strings"
)

// quotedPrintable encodes a plain text body with CRLF line ends.
func quotedPrintable(body string) string {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	var b bytes.Buffer
	w := quotedprintable.NewWriter(&b)
	_, _ = w.Write([]byte(strings.ReplaceAll(body, "\n", "\r\n")))
	_ = w.Close()
	return b.String()
}
