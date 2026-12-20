package search

import (
	"net/url"
	"reflect"
	"testing"
)

func TestDeveloperRolesOnlyFilter(t *testing.T) {
	for _, raw := range []string{"", "false", "1", "invalid"} {
		if got := FilterFromValues(url.Values{DeveloperRolesOnlyParam: {raw}}); got != nil {
			t.Fatalf("%q unexpectedly filters: %v", raw, got)
		}
	}
	got := normalizeGroups(t, FilterFromValues(url.Values{DeveloperRolesOnlyParam: {"true"}, "countries": {"bd"}}))
	want := normalizeGroups(t, Filter([]string{"developer_priority = 0"}, []string{`countries = "bd"`}))
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("filter=%v want=%v", got, want)
	}
	if got := UnknownParams(url.Values{DeveloperRolesOnlyParam: {"true"}}, nil); len(got) != 0 {
		t.Fatalf("ignored role filter: %v", got)
	}
	if !contains(facetSettings().FilterableAttributes, "developer_priority") {
		t.Fatal("role rank is not filterable")
	}
}
