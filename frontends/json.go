package frontends

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"

	"github.com/schachmat/wego/iface"
)

type jsonConfig struct {
	noIndent bool
}

func (c *jsonConfig) Setup() {
	flag.BoolVar(&c.noIndent, "json-no-indent", false, "json frontend: do not indent the output")
}

func (c *jsonConfig) Render(w io.Writer, r iface.Data, unitSystem iface.UnitSystem) error {
	var b []byte
	var err error
	if c.noIndent {
		b, err = json.Marshal(r)
	} else {
		b, err = json.MarshalIndent(r, "", "\t")
	}
	if err != nil {
		return fmt.Errorf("json-frontend: marshal data: %w", err)
	}
	b = append(b, '\n')
	if _, err := w.Write(b); err != nil {
		return fmt.Errorf("json-frontend: write output: %w", err)
	}
	return nil
}

func init() {
	iface.AllFrontends["json"] = &jsonConfig{}
}
