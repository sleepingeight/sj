package ondemand_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sleepingeight/sj/ondemand"
)

// This file mirrors tests/ondemand/ondemand_twitter_tests.cpp. The C++
// exception-flavored duplicates collapse into the same (value, error) calls
// in Go, so each behavior runs once. It reads testdata/twitter.json, the
// same fixture the C++ test loads.

func twitterJSON(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "testdata", "twitter.json"))
	if err != nil {
		t.Fatalf("read twitter.json: %v", err)
	}
	return data
}

func twitterDoc(t *testing.T) *ondemand.Document {
	t.Helper()
	doc, err := new(ondemand.Parser).Iterate(twitterJSON(t))
	if err != nil {
		t.Fatalf("iterate twitter.json: %v", err)
	}
	return doc
}

func TestOnDemandTwitterCountParity(t *testing.T) {
	doc := twitterDoc(t)
	metadata, err := doc.FindFieldUnordered("search_metadata")
	if err != nil {
		t.Fatal(err)
	}
	countValue, err := metadata.FindFieldUnordered("count")
	if err != nil {
		t.Fatal(err)
	}
	count, err := countValue.Uint64()
	if err != nil {
		t.Fatal(err)
	}
	if count != 100 {
		t.Fatalf("count = %d, want 100", count)
	}
}

func TestOnDemandTwitterExampleParity(t *testing.T) {
	doc := twitterDoc(t)
	statusesValue, err := doc.FindFieldUnordered("statuses")
	if err != nil {
		t.Fatal(err)
	}
	statuses, err := statusesValue.Array()
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for {
		statusValue, ok, err := statuses.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		tweet, err := statusValue.Object()
		if err != nil {
			t.Fatal(err)
		}
		idValue, err := tweet.FindFieldUnordered("id")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := idValue.Uint64(); err != nil {
			t.Fatal(err)
		}
		textValue, err := tweet.FindFieldUnordered("text")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := textValue.String(); err != nil {
			t.Fatal(err)
		}
		userValue, err := tweet.FindFieldUnordered("user")
		if err != nil {
			t.Fatal(err)
		}
		user, err := userValue.Object()
		if err != nil {
			t.Fatal(err)
		}
		screenNameValue, err := user.FindFieldUnordered("screen_name")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := screenNameValue.String(); err != nil {
			t.Fatal(err)
		}
		retweetsValue, err := tweet.FindFieldUnordered("retweet_count")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := retweetsValue.Uint64(); err != nil {
			t.Fatal(err)
		}
		favoritesValue, err := tweet.FindFieldUnordered("favorite_count")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := favoritesValue.Uint64(); err != nil {
			t.Fatal(err)
		}
		seen++
	}
	if seen == 0 {
		t.Fatal("no statuses read")
	}
}

func TestOnDemandTwitterDefaultProfileParity(t *testing.T) {
	doc := twitterDoc(t)
	statusesValue, err := doc.FindFieldUnordered("statuses")
	if err != nil {
		t.Fatal(err)
	}
	statuses, err := statusesValue.Array()
	if err != nil {
		t.Fatal(err)
	}
	defaultUsers := map[string]bool{}
	for {
		statusValue, ok, err := statuses.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		tweet, err := statusValue.Object()
		if err != nil {
			t.Fatal(err)
		}
		userValue, err := tweet.FindFieldUnordered("user")
		if err != nil {
			t.Fatal(err)
		}
		user, err := userValue.Object()
		if err != nil {
			t.Fatal(err)
		}
		// screen_name appears before default_profile, so read it first.
		screenNameValue, err := user.FindFieldUnordered("screen_name")
		if err != nil {
			t.Fatal(err)
		}
		screenName, err := screenNameValue.String()
		if err != nil {
			t.Fatal(err)
		}
		defaultProfileValue, err := user.FindFieldUnordered("default_profile")
		if err != nil {
			t.Fatal(err)
		}
		defaultProfile, err := defaultProfileValue.Bool()
		if err != nil {
			t.Fatal(err)
		}
		if defaultProfile {
			defaultUsers[screenName] = true
		}
	}
	if len(defaultUsers) != 86 {
		t.Fatalf("default profile users = %d, want 86", len(defaultUsers))
	}
}

func TestOnDemandTwitterImageSizesParity(t *testing.T) {
	doc := twitterDoc(t)
	statusesValue, err := doc.FindFieldUnordered("statuses")
	if err != nil {
		t.Fatal(err)
	}
	statuses, err := statusesValue.Array()
	if err != nil {
		t.Fatal(err)
	}
	type size struct{ w, h uint64 }
	imageSizes := map[size]bool{}
	for {
		statusValue, ok, err := statuses.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		tweet, err := statusValue.Object()
		if err != nil {
			t.Fatal(err)
		}
		entitiesValue, err := tweet.FindFieldUnordered("entities")
		if err != nil {
			t.Fatal(err)
		}
		mediaValue, err := entitiesValue.FindFieldUnordered("media")
		if err != nil {
			continue
		}
		media, err := mediaValue.Array()
		if err != nil {
			t.Fatal(err)
		}
		for {
			imageValue, ok, err := media.Next()
			if err != nil {
				t.Fatal(err)
			}
			if !ok {
				break
			}
			image, err := imageValue.Object()
			if err != nil {
				t.Fatal(err)
			}
			idValue, err := image.FindFieldUnordered("id")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := idValue.Uint64(); err != nil {
				t.Fatal(err)
			}
			idStrValue, err := image.FindFieldUnordered("id_str")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := idStrValue.String(); err != nil {
				t.Fatal(err)
			}
			sizesValue, err := image.FindFieldUnordered("sizes")
			if err != nil {
				t.Fatal(err)
			}
			sizes, err := sizesValue.Object()
			if err != nil {
				t.Fatal(err)
			}
			for {
				sizeField, ok, err := sizes.Next()
				if err != nil {
					t.Fatal(err)
				}
				if !ok {
					break
				}
				if _, err := sizeField.UnescapedKey(); err != nil {
					t.Fatal(err)
				}
				wValue, err := sizeField.Val.FindFieldUnordered("w")
				if err != nil {
					t.Fatal(err)
				}
				w, err := wValue.Uint64()
				if err != nil {
					t.Fatal(err)
				}
				hValue, err := sizeField.Val.FindFieldUnordered("h")
				if err != nil {
					t.Fatal(err)
				}
				h, err := hValue.Uint64()
				if err != nil {
					t.Fatal(err)
				}
				imageSizes[size{w, h}] = true
			}
		}
	}
	if len(imageSizes) != 15 {
		t.Fatalf("image sizes = %d, want 15", len(imageSizes))
	}
}
