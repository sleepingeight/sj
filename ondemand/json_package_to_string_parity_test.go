//nolint:lll // Verbatim C++ JSON inputs.
package ondemand_test

import (
	"testing"

	"github.com/sleepingeight/sj/ondemand"
)

// This file mirrors tests/ondemand/ondemand_to_string.cpp (namespace
// json_package_tests). Despite the file name, it exercises object field
// iteration and raw_json() of nested containers, which maps to Object.Next
// and RawJSON in Go.

func TestOnDemandToStringPackageBabyParity(t *testing.T) {
	const json = `{
  "name": "Daniel",
  "age": 42
}`
	doc, _ := numberDoc(t, json)
	mainObject, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	nameValue, err := mainObject.FindFieldUnordered("name")
	if err != nil {
		t.Fatal(err)
	}
	if name, err := nameValue.String(); err != nil || name != "Daniel" {
		t.Fatalf("name = %q, %v", name, err)
	}
	ageValue, err := mainObject.FindFieldUnordered("age")
	if err != nil {
		t.Fatal(err)
	}
	if age, err := ageValue.Uint64(); err != nil || age != 42 {
		t.Fatalf("age = %d, %v", age, err)
	}
}

func TestOnDemandToStringPackageThirtySecondsParity(t *testing.T) {
	const json = `{
  "name": "30-seconds-of-code",
  "private": true,
  "version": "10.0.0",
  "description": "30 seconds of code website.",
  "exports": "./index.js",
  "author": "chalarangelo",
  "type": "module",
  "devDependencies": {
    "@jsiqle/core": "^3.0.0",
    "astro": "^3.2.0",
    "chalk": "^5.3.0",
    "eslint": "^8.50.0",
    "eslint-config-prettier": "^9.0.0",
    "front-matter": "^4.0.2",
    "fs-extra": "^11.1.1",
    "glob": "^10.3.10",
    "hast-util-to-html": "^9.0.0",
    "js-yaml": "^4.1.0",
    "mdast-util-to-hast": "^13.0.2",
    "prettier": "^3.0.3",
    "prettier-plugin-astro": "^0.12.0",
    "prismjs": "^1.29.0",
    "remark": "^15.0.1",
    "remark-gfm": "^4.0.0",
    "sass": "^1.68.0",
    "sharp": "^0.32.6",
    "unist-util-select": "^5.0.0",
    "unist-util-visit": "^5.0.0",
    "unist-util-visit-parents": "^6.0.1",
    "webfonts-generator": "^0.4.0"
  },
  "imports": {
    "#blocks/*": "./src/blocks/*.js",
    "#components/*": "./src/components/*.astro",
    "#layouts/*": "./src/layouts/*.astro",
    "#settings/*": "./src/settings/*.js",
    "#prefabs": "./src/prefabs/index.js",
    "#utils": "./src/utils/index.js",
    "#utils/search": "./src/utils/search.js"
  },
  "scripts": {
    "predev": "NODE_ENV=development node ./src/scripts/develop.js",
    "dev": "astro dev --port 8000",
    "start": "astro dev --port 8000",
    "prebuild": "NODE_ENV=production node ./src/scripts/build.js",
    "build": "astro build",
    "preview": "astro preview --port 9000",
    "watch": "NODE_ENV=development node ./src/scripts/watch.js",
    "console": "NODE_ENV=production node ./src/scripts/console.js",
    "create": "NODE_ENV=production node ./src/scripts/create.js",
    "icons": "NODE_ENV=production node ./src/scripts/icons.js",
    "manifest": "NODE_ENV=production node ./src/scripts/manifest.js"
  },
  "license": "MIT",
  "repository": {
    "type": "git",
    "url": "https://github.com/30-seconds/30-seconds-of-code"
  },
  "bugs": {
    "url": "https://github.com/30-seconds/30-seconds-of-code/issues"
  },
  "browserslist": [
    "> 0.5% and last 4 versions and not dead and not ie>0 and not op_mini all and not and_uc>0 and not edge<79"
  ],
  "engines": {
    "node": ">=18.14.2"
  }
}`

	doc, _ := numberDoc(t, json)
	mainObject, err := doc.Root().Object()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for {
		field, ok, err := mainObject.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		key, err := field.UnescapedKey()
		if err != nil {
			t.Fatal(err)
		}
		seen[key] = true
		value := field.Val

		switch key {
		case "name":
			if name, err := value.String(); err != nil || name != "30-seconds-of-code" {
				t.Fatalf("name = %q, %v", name, err)
			}
		case "exports":
			typ, err := value.Type()
			if err != nil {
				t.Fatal(err)
			}
			switch typ {
			case ondemand.TypeObject:
				obj, err := value.Object()
				if err != nil {
					t.Fatal(err)
				}
				if _, err := obj.RawJSON(); err != nil {
					t.Fatal(err)
				}
			case ondemand.TypeArray:
				arr, err := value.Array()
				if err != nil {
					t.Fatal(err)
				}
				if _, err := arr.RawJSON(); err != nil {
					t.Fatal(err)
				}
			case ondemand.TypeString:
				if exports, err := value.String(); err != nil || exports != "./index.js" {
					t.Fatalf("exports = %q, %v", exports, err)
				}
			}
		case "imports":
			typ, err := value.Type()
			if err != nil {
				t.Fatal(err)
			}
			switch typ {
			case ondemand.TypeObject:
				obj, err := value.Object()
				if err != nil {
					t.Fatal(err)
				}
				raw, err := obj.RawJSON()
				if err != nil {
					t.Fatal(err)
				}
				const want = `{
    "#blocks/*": "./src/blocks/*.js",
    "#components/*": "./src/components/*.astro",
    "#layouts/*": "./src/layouts/*.astro",
    "#settings/*": "./src/settings/*.js",
    "#prefabs": "./src/prefabs/index.js",
    "#utils": "./src/utils/index.js",
    "#utils/search": "./src/utils/search.js"
  }`
				if string(raw) != want {
					t.Fatalf("imports raw = %q, want %q", raw, want)
				}
			case ondemand.TypeArray:
				arr, err := value.Array()
				if err != nil {
					t.Fatal(err)
				}
				if _, err := arr.RawJSON(); err != nil {
					t.Fatal(err)
				}
			case ondemand.TypeString:
				if _, err := value.String(); err != nil {
					t.Fatal(err)
				}
			}
		case "type":
			typ, err := value.String()
			if err != nil {
				t.Fatal(err)
			}
			if typ == "commonjs" || typ == "module" {
				if typ != "module" {
					t.Fatalf("type = %q, want module", typ)
				}
			}
		}
	}
	for _, key := range []string{"name", "exports", "imports", "type"} {
		if !seen[key] {
			t.Fatalf("key %q not visited", key)
		}
	}
}
