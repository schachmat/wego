package backends

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/schachmat/wego/iface"
)

type jsnConfig struct {
}

func (c *jsnConfig) Setup() {
}

// Fetch will try to open the file specified in the location string argument and
// read it as json content to fill the data. The numdays argument will only work
// to further limit the amount of days in the output. It obviously cannot
// produce more data than is available in the file.
func (c *jsnConfig) Fetch(loc string, numdays int) (iface.Data, error) {
	var ret iface.Data
	b, err := os.ReadFile(loc)
	if err != nil {
		return iface.Data{}, fmt.Errorf("failed to read json file %s: %w", loc, err)
	}

	err = json.Unmarshal(b, &ret)
	if err != nil {
		return iface.Data{}, fmt.Errorf("failed to parse json file %s: %w", loc, err)
	}

	if numdays < 0 {
		numdays = 0
	}
	if len(ret.Forecast) > numdays {
		ret.Forecast = ret.Forecast[:numdays]
	}
	return ret, nil
}

func init() {
	iface.AllBackends["json"] = &jsnConfig{}
}
