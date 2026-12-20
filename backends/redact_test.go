package backends

import (
	"flag"
	"testing"
)

func TestCaiyunDebugDefaultsFalse(t *testing.T) {
	orig := flag.CommandLine
	flag.CommandLine = flag.NewFlagSet("test-caiyun", flag.ContinueOnError)
	defer func() { flag.CommandLine = orig }()

	c := &CaiyunConfig{}
	c.Setup()

	f := flag.Lookup("caiyun-debug")
	if f == nil {
		t.Fatal("expected caiyun-debug flag to be registered")
	}
	if f.DefValue != "false" {
		t.Errorf("caiyun-debug default: got %q, want %q", f.DefValue, "false")
	}
}
