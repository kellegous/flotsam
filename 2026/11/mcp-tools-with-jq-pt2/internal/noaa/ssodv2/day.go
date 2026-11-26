package ssodv2

import (
	"encoding/json"
	"reflect"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/kellegous/poop"
)

// DaySchema is the JSON schema for a Day, which marshals as a YYYY-MM-DD
// string. jsonschema inference ignores MarshalJSON, so it must be supplied
// explicitly (see SchemaOptions).
var DaySchema = &jsonschema.Schema{
	Type:        "string",
	Format:      "date",
	Description: "A calendar day in YYYY-MM-DD format",
}

// SchemaOptions returns jsonschema.ForOptions that teach schema inference
// about the types in this package whose JSON form differs from their Go
// structure.
func SchemaOptions() *jsonschema.ForOptions {
	return &jsonschema.ForOptions{
		TypeSchemas: map[reflect.Type]*jsonschema.Schema{
			reflect.TypeFor[Day](): DaySchema,
		},
	}
}

type Day struct {
	t time.Time
}

func (d Day) Year() int {
	return d.t.Year()
}

func (d Day) Month() time.Month {
	return d.t.Month()
}

func (d Day) Day() int {
	return d.t.Day()
}

func (d Day) String() string {
	return d.t.Format(time.DateOnly)
}

func (d Day) Equal(other Day) bool {
	return d.t.Equal(other.t)
}

// Compare returns -1, 0 or +1 depending on whether d is before, equal to
// or after other.
func (d Day) Compare(other Day) int {
	return d.t.Compare(other.t)
}

func (d Day) Before(other Day) bool {
	return d.Compare(other) < 0
}

func (d Day) After(other Day) bool {
	return d.Compare(other) > 0
}

func (d Day) MarshalJSON() ([]byte, error) {
	return json.Marshal(d.String())
}

func (d *Day) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return poop.Chain(err)
	}

	var err error
	*d, err = ParseDay(s)
	if err != nil {
		return poop.Chain(err)
	}

	return nil
}

func NewDay(year int, month time.Month, day int) Day {
	return DayFromTime(time.Date(year, month, day, 0, 0, 0, 0, time.UTC))
}

func DayFromTime(t time.Time) Day {
	return Day{t: time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)}
}

func ParseDay(s string) (Day, error) {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return Day{}, poop.Chain(err)
	}
	return DayFromTime(t), nil
}
