package update

import (
	"context"
	"errors"

	"lawbot/internal/ingest"
)

// TODO: use ingest.MergeBills as soon as the importer has it.
var mergeBills = func(ctx context.Context, db string, list []ingest.Bill, progress func(string, float64, string)) error {
	return errors.New("bills cannot be merged yet")
}
