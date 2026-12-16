package mlflow

import (
	"bytes"
	"strconv"
)

// Int64 decodes from either a JSON number or a quoted string, since protobuf
// JSON encodes int64 as strings while MLflow usually emits numbers.
type Int64 int64

// UnmarshalJSON implements json.Unmarshaler.
func (i *Int64) UnmarshalJSON(b []byte) error {
	b = bytes.Trim(b, `"`)
	if len(b) == 0 || string(b) == "null" {
		*i = 0
		return nil
	}
	v, err := strconv.ParseInt(string(b), 10, 64)
	if err != nil {
		return err
	}
	*i = Int64(v)
	return nil
}
