package server

import (
	"strings"
	"testing"
	"time"

	"github.com/gorilla/feeds"
)

func TestRenderFeedIncludesFavicon(t *testing.T) {
	faviconURL := "https://releases.one/favicon.png"
	feed := &feeds.Feed{
		Title:       "GitHub Releases",
		Link:        &feeds.Link{Href: "https://releases.one"},
		Description: "A list of all the releases for all of your starred GitHub repositories",
		Updated:     time.Unix(0, 0).UTC(),
		Image: &feeds.Image{
			Url:   faviconURL,
			Title: "GitHub Releases",
			Link:  "https://releases.one",
		},
	}

	rssXML, err := renderFeed(feed, RssFeedType)
	if err != nil {
		t.Fatalf("renderFeed RSS failed: %v", err)
	}
	if !strings.Contains(rssXML, "<url>"+faviconURL+"</url>") {
		t.Fatalf("expected RSS feed to contain favicon image URL, got:\n%s", rssXML)
	}

	atomXML, err := renderFeed(feed, AtomFeedType)
	if err != nil {
		t.Fatalf("renderFeed Atom failed: %v", err)
	}
	if !strings.Contains(atomXML, "<icon>"+faviconURL+"</icon>") {
		t.Fatalf("expected Atom feed to contain favicon icon URL, got:\n%s", atomXML)
	}
}

func TestEmbeddedFaviconsExist(t *testing.T) {
	if len(faviconSVG) == 0 || !strings.Contains(string(faviconSVG), "<svg") {
		t.Fatalf("expected embedded favicon.svg to contain SVG markup")
	}
	if len(faviconPNG) == 0 {
		t.Fatalf("expected embedded favicon.png to be non-empty")
	}
	if len(faviconICO) == 0 {
		t.Fatalf("expected embedded favicon.ico to be non-empty")
	}
}
