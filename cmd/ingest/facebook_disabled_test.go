package main

import (
	"context"
	"testing"
)

func TestFacebookScraperDoesNotOpenDatabaseOrStartPaidWork(t *testing.T) {
	t.Setenv("APIFY_TOKEN", "present-for-linkedin")
	t.Setenv("FACEBOOK_APIFY_ENABLED", "true")
	if got := collectFacebookGroups(context.Background(), nil, nil); got != 0 {
		t.Fatal(got)
	}
}
