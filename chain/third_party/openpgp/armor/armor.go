// Package armor gives the Cosmos SDK the text armor of the maintained
// ProtonMail/go-crypto under the import path of the unmaintained original.
//
// It holds no parser and no cryptography of its own. The maintained package no
// longer compares the checksum of a block. The SDK relied on that to notice a
// damaged public key file, so Decode compares it here and asks for an end line.
package armor

import (
	"bytes"
	"io"

	"github.com/ProtonMail/go-crypto/openpgp/armor"
)

// Block is one armored block.
type Block = armor.Block

// ArmorCorrupt is returned for a damaged block.
var ArmorCorrupt = armor.ArmorCorrupt

// maxSize bounds the memory that one input can use. An exported key has less than 1 KiB.
const maxSize = 1 << 20

// Encode returns a writer that armors what is written to it.
func Encode(out io.Writer, blockType string, headers map[string]string) (io.WriteCloser, error) {
	return armor.Encode(out, blockType, headers)
}

// Decode reads the first armored block and compares its checksum if it has one.
func Decode(in io.Reader) (*Block, error) {
	text, err := io.ReadAll(io.LimitReader(in, maxSize+1))
	if err != nil {
		return nil, err
	}
	if len(text) > maxSize {
		return nil, ArmorCorrupt
	}
	block, err := armor.Decode(bytes.NewReader(text))
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(block.Body)
	if err != nil {
		return nil, err
	}

	if !bytes.Contains(text, []byte("\n-----END "+block.Type+"-----")) {
		return nil, ArmorCorrupt // cut off
	}
	want, err := checksumLine(data)
	if err != nil {
		return nil, err
	}
	for line := range bytes.Lines(text) {
		if line = bytes.TrimSpace(line); len(line) == len(want) && line[0] == '=' && !bytes.Equal(line, want) {
			return nil, ArmorCorrupt
		}
	}
	block.Body = bytes.NewReader(data)
	return block, nil
}

// checksumLine lets the maintained encoder compute the checksum line of data.
func checksumLine(data []byte) ([]byte, error) {
	var out bytes.Buffer
	w, err := armor.Encode(&out, "X", nil)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(data); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	lines := bytes.Split(bytes.TrimSpace(out.Bytes()), []byte("\n"))
	return lines[len(lines)-2], nil
}
