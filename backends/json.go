package backends

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/schachmat/wego/iface"
)

type jsonConfig struct {
}

func (c *jsonConfig) Setup() {
}

// Fetch will try to open the file specified in the location string argument and
// read it as json content to fill the data. The numdays argument will only work
// to further limit the amount of days in the output. It obviously cannot
// produce more data than is available in the file.
func (c *jsonConfig) Fetch(ctx context.Context, loc string, numdays int) (iface.Data, error) {
	if err := ctx.Err(); err != nil {
		return iface.Data{}, fmt.Errorf("json: %w", err)
	}
	var ret iface.Data
	b, err := os.ReadFile(loc)
	if err != nil {
		return iface.Data{}, fmt.Errorf("json: read file %s: %w", loc, err)
	}

	if err = json.Unmarshal(b, &ret); err != nil {
		return iface.Data{}, fmt.Errorf("json: parse file %s: %w", loc, err)
	}

	if numdays <= 0 {
		ret.Forecast = nil
	} else if len(ret.Forecast) > numdays {
		ret.Forecast = ret.Forecast[:numdays]
	}
	return ret, nil
}

func init() {
	iface.AllBackends["json"] = &jsonConfig{}
}
