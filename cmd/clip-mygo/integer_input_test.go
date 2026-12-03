package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestIntegerFieldValidatesDraftAndStepsAtBounds(t *testing.T) {
	value, valid := float64(60), false
	tt := ui.NewTester(func(c *ui.Context) { valid = shellIntegerInput(c, &value, 100, "Amount") }, 400, 80)
	if err := tt.Click("Amount"); err != nil {
		t.Fatal(err)
	}
	for _, draft := range []string{"-1", "101", "1.5", "NaN", "", "9999999999999999999999999999"} {
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Type(draft)
		if draft == "" {
			tt.Key(0, ui.KeyBackspace)
		}
		if valid || value != 60 {
			t.Fatalf("invalid draft %q changed value=%g valid=%t", draft, value, valid)
		}
	}
	for _, test := range []struct {
		text            string
		start, up, down float64
	}{{"0", 0, 1, 0}, {"100", 100, 100, 99}} {
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Type(test.text)
		if !valid || value != test.start {
			t.Fatal("valid integer not applied")
		}
		tt.Key(0, ui.KeyUp)
		if value != test.up {
			t.Fatal("up step crossed bound or failed")
		}
		tt.Key(0, ui.KeyDown)
		if value != test.down {
			t.Fatal("down step crossed bound or failed")
		}
	}
	field, ok := tt.Find("Amount")
	if !ok || field.W < 399 {
		t.Fatalf("numeric field no longer fills its column: %+v", field)
	}
}

func TestEditFeedInvalidNumericDraftCannotSubmit(t *testing.T) {
	v, _ := actionFixture(t)
	v.editTree("editFeed", v.feeds[0].ID, 0)
	tt := ui.NewTester(v.treeEditorDialog, 800, 600)
	for step := 0; step < 10 && !tt.Focused(v.text("feed.edit.interval")); step++ {
		tt.Key(0, ui.KeyTab)
	}
	if !tt.Focused(v.text("feed.edit.interval")) {
		t.Fatal("numeric field is not keyboard reachable")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("-1")
	if !v.treeEdit.invalidNumbers {
		t.Fatal("invalid numeric draft did not reach form validation")
	}
	if err := tt.Click(v.text("native.confirm")); err != nil {
		t.Fatal(err)
	}
	v.commitTreeEdit()
	if !v.treeEdit.open {
		t.Fatal("invalid numeric draft was submitted")
	}
}
