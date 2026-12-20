package frontends

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"

	"github.com/schachmat/wego/iface"
)

type jsnConfig struct {
	noIndent bool
}

func (c *jsnConfig) Setup() {
	flag.BoolVar(&c.noIndent, "jsn-no-indent", false, "json frontend: do not indent the output")
}

func (c *jsnConfig) Render(w io.Writer, r iface.Data, unitSystem iface.UnitSystem) error {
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
	iface.AllFrontends["json"] = &jsnConfig{}
}
