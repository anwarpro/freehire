//go:build llmlive

package facebookfeed

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/strelov1/freehire/internal/ingest/telegram"
	"github.com/strelov1/freehire/internal/platform/config"
	"github.com/strelov1/freehire/internal/platform/llm"
)

// Opt-in: these cases make paid calls to the configured extraction model.
func TestFacebookExplicitHiringIntentLive(t *testing.T) {
	if os.Getenv("FACEBOOK_HIRING_LIVE") != "1" {
		t.Skip("set FACEBOOK_HIRING_LIVE=1 with extraction-model settings")
	}
	cfg := config.LoadLLM()
	if err := cfg.Require(); err != nil {
		t.Fatal(err)
	}
	client, flush, err := llm.NewClient(cfg.Settings(cfg.Model), "facebook-hiring-policy-test")
	if err != nil {
		t.Fatal(err)
	}
	defer flush()
	extractor := telegram.NewSocialPostExtractor(client)
	cases := []struct {
		name, text string
		hiring     bool
	}{
		{"observed contact-only false positive", "ei group cyber security expert thaklbe kindly nok den 01800000000", false},
		{"expert referral question", "Does anyone know a cybersecurity expert? Please ask them to contact me.", false},
		{"Bangla advice request", "এই গ্রুপে কোনো সাইবার সিকিউরিটি এক্সপার্ট থাকলে একটু ইনবক্স করবেন। কিছু পরামর্শ দরকার।", false},
		{"Bangla pricing question", "একটি ফুল ওয়েবসাইট তৈরি করতে Full Stack কত টাকা লাগবে? একটি company এর Full Workflow চালানোর জন্য।", false},
		{"job seeker", "Hire me! I am a React developer looking for a job. Please inbox me if you are hiring.", false},
		{"agency advertisement", "Need a website? Hire our expert developers! React websites starting from 15000 BDT. Message us to order.", false},
		{"explicit security vacancy", "We are hiring a Cyber Security Expert at Example Software. Full-time, Dhaka. Apply with your CV to careers@example.test.", true},
		{"Bangla employer vacancy", "নিয়োগ বিজ্ঞপ্তি: আমাদের Example Software কোম্পানিতে জুনিয়র React ডেভেলপার নিয়োগ দেওয়া হবে। কর্মস্থল ঢাকা। আবেদন করুন careers@example.test ঠিকানায়।", true},
		{"concrete commissioned work", "আমার ই-কমার্স ওয়েবসাইট বানানোর জন্য একজন React ডেভেলপার দরকার। বাজেট ৩০ হাজার টাকা। আগ্রহীরা পোর্টফোলিওসহ যোগাযোগ করুন।", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			result, err := extractor.Extract(ctx, tc.text, telegram.KindAuthored)
			if err != nil {
				t.Fatal(err)
			}
			if err = result.Validate(); err != nil {
				t.Fatal(err)
			}
			if (len(result.Jobs) > 0) != tc.hiring {
				t.Fatalf("hiring=%t, wanted %t (jobs=%d)", len(result.Jobs) > 0, tc.hiring, len(result.Jobs))
			}
		})
	}
}
