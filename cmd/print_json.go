package cmd

import (
	"encoding/json"
	"io"
)

// printJSON writes one document to out, which every --json read prints through.
func printJSON(out io.Writer, document any) error {
	encoder := json.NewEncoder(out)
	// Help text is full of <placeholders>, and the encoder would otherwise write
	// each angle bracket as an HTML-safe unicode escape.
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	return encoder.Encode(document)
}
