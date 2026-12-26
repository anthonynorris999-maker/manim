package bills

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"lawbot/internal/ingest"
)

// Load reads bills written by Save. A missing file gives an error that matches
// fs.ErrNotExist.
func Load(path string) ([]ingest.Bill, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var list []ingest.Bill
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("the saved bills in %s cannot be read: %w", filepath.Base(path), err)
	}
	return list, nil
}

// Save writes bills as a JSON list, one bill to a line. The old file stays in
// place until the new one is complete, and an empty list is refused, so a failed
// download can never wipe out good data.
func Save(path string, bills []ingest.Bill) (err error) {
	if len(bills) == 0 {
		return errors.New("there are no bills to save")
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	sep := "[\n"
	for _, b := range bills {
		buf.WriteString(sep)
		if err := enc.Encode(b); err != nil {
			return err
		}
		sep = ","
	}
	buf.WriteString("]\n")

	f, err := os.CreateTemp(filepath.Dir(path), ".bills-*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			f.Close()
			os.Remove(f.Name())
		}
	}()
	if _, err = f.Write(buf.Bytes()); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
