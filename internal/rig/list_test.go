package rig

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestParseRigctldListFixedWidth(t *testing.T) {
	models := ParseRigctldList(sampleRigctldList)
	if len(models) != 5 {
		t.Fatalf("got %d models, want 5: %+v", len(models), models)
	}
	if models[0].ID != 1 || models[0].Manufacturer != "Hamlib" || models[0].Name != "Dummy" {
		t.Fatalf("dummy = %+v", models[0])
	}
	if models[1].Name != "NET rigctl" {
		t.Fatalf("NET rigctl name = %q", models[1].Name)
	}
	if models[3].ID != 3073 || models[3].Manufacturer != "Icom" || models[3].Name != "IC-7300" {
		t.Fatalf("IC-7300 = %+v", models[3])
	}
	if models[4].Manufacturer != "ADAT www.adat.ch" || models[4].Name != "ADT-200A" {
		t.Fatalf("spaced manufacturer = %+v", models[4])
	}
	if models[3].Label() != "3073  Icom IC-7300" {
		t.Fatalf("label = %q", models[3].Label())
	}
}

func TestParseRigctldListOlderFormatAndJunk(t *testing.T) {
	output := `
initrigs4_dummy: _init called
 Rig #  Mfg              Model         Version    Status
     1  Hamlib           Dummy         0.5        Beta
  1001  Yaesu            FT-847        0.5        Beta
  1004  Yaesu            MARK-V FT-1000MP 0.5     Stable
not a model
`
	models := ParseRigctldList(output)
	if len(models) != 3 {
		t.Fatalf("got %d models: %+v", len(models), models)
	}
	if models[2].Name != "MARK-V FT-1000MP" {
		t.Fatalf("model with spaces = %+v", models[2])
	}
}

func TestFilterModels(t *testing.T) {
	models := ParseRigctldList(sampleRigctldList)
	got := FilterModels(models, "icom 7300")
	if len(got) != 1 || got[0].ID != 3073 {
		t.Fatalf("filter = %+v", got)
	}
	got = FilterModels(models, "3073")
	if len(got) != 1 || got[0].Name != "IC-7300" {
		t.Fatalf("id filter = %+v", got)
	}
	if len(FilterModels(models, "")) != len(models) {
		t.Fatal("empty filter should keep all models")
	}
}

func TestListModelsMissingBinary(t *testing.T) {
	_, err := ListModels(context.Background(), "hammail-missing-rigctld-binary")
	if err == nil {
		t.Fatal("expected missing binary error")
	}
	if !strings.Contains(err.Error(), "rigctld was not found") {
		t.Fatalf("error = %v", err)
	}
}

func TestListModelsWithHelper(t *testing.T) {
	t.Setenv("HAMMAIL_RIGCTLD_HELPER", "1")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	models, err := ListModels(ctx, os.Args[0])
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}
	if len(models) != 5 {
		t.Fatalf("got %d models", len(models))
	}
}

func TestListModelsAgainstInstalledRigctld(t *testing.T) {
	if _, err := LookPath("rigctld"); err != nil {
		t.Skip("rigctld is not installed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	models, err := ListModels(ctx, "rigctld")
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}
	foundDummy := false
	found7300 := false
	for _, m := range models {
		if m.ID == 1 && strings.Contains(strings.ToLower(m.Name), "dummy") {
			foundDummy = true
		}
		if m.ID == 3073 {
			found7300 = true
		}
	}
	if !foundDummy {
		t.Fatal("expected Hamlib Dummy model 1")
	}
	if !found7300 {
		t.Log("IC-7300 model 3073 not present in this Hamlib build")
	}
}
