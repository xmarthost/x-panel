// SPDX-License-Identifier: Apache-2.0

package main

import (
	"net/url"
	"strings"
	"testing"
)

func TestJSONArgs(t *testing.T) {
	v := url.Values{}
	if err := jsonArgs(strings.NewReader(`{"user":"a b","n":12,"on":true,"off":false,"x":null,"l":["1","2"],"o":{"k":1}}`), v); err != nil {
		t.Fatal(err)
	}
	if got := v.Encode(); got != "l=1&l=2&n=12&o=%7B%22k%22%3A1%7D&off=0&on=1&user=a+b" {
		t.Error(got)
	}
	if err := jsonArgs(strings.NewReader(""), v); err != nil {
		t.Error("no input", err)
	}
	if jsonArgs(strings.NewReader("[1]"), v) == nil {
		t.Error("a list was accepted")
	}
}
