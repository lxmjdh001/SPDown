package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func fakeAPI(handle roundTrip) api                                    { return api{client: &http.Client{Transport: handle}} }
func ok(body string) *http.Response {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}
}

const testID = "0123456789abcdef0123456789abcdef0123"
const response = `{"id":"` + testID + `","status":"done","status_url":"` + jobs + `/` + testID + `","lines":[{"start":1,"end":2,"text":"字幕"}]}`

func TestRoundTrip(t *testing.T) {
	ctx := context.Background()
	in := submitInput{"https://www.bilibili.com/video/BV1234567890", "ocr"}
	a := fakeAPI(func(r *http.Request) (*http.Response, error) {
		switch r.Method {
		case "POST":
			var got submitInput
			if r.URL.String() != jobs || json.NewDecoder(r.Body).Decode(&got) != nil || got != in {
				t.Error("bad submit")
			}
		case "GET":
			if r.URL.String() != jobs+"/"+testID+"?offset=50" {
				t.Error("bad pagination")
			}
		default:
			t.Error(r.Method)
		}
		return ok(response), nil
	})
	j, err := a.submit(ctx, in)
	if err != nil || j.ID != testID {
		t.Fatal(err)
	}
	j, err = a.lookup(ctx, queryInput{j.ID, 50})
	if err != nil || len(j.Lines) != 1 || j.Lines[0].Text != "字幕" {
		t.Fatal(err)
	}
}
func TestInputValidation(t *testing.T) {
	ctx := context.Background()
	a := fakeAPI(func(*http.Request) (*http.Response, error) { t.Fatal("unexpected request"); return nil, nil })
	for _, in := range []submitInput{{"http://example.org/video", "info"}, {"https://name@example.org/video", "info"}, {"https://example.org/video", "bad"}} {
		if _, err := a.submit(ctx, in); err == nil {
			t.Fatal(in)
		}
	}
	for _, q := range []queryInput{{"../invalid", 0}, {testID, -1}} {
		if _, err := a.lookup(ctx, q); err == nil {
			t.Fatal(q)
		}
	}
}
func TestUntrustedResponses(t *testing.T) {
	for _, status := range []int{200, 404, 429, 500} {
		a := fakeAPI(func(*http.Request) (*http.Response, error) {
			r := ok(strings.Replace(response, `"lines":`, `"download_url":"https://example.org/video.mp4","lines":`, 1))
			r.StatusCode = status
			return r, nil
		})
		if _, err := a.lookup(context.Background(), queryInput{ID: testID}); err == nil {
			t.Fatal(status)
		}
	}
}
func TestPublishedManifest(t *testing.T) {
	var cfg struct {
		Version string
		Remotes []struct{ URL, Type string }
	}
	data, err := os.ReadFile("server.json")
	if err != nil || json.Unmarshal(data, &cfg) != nil || cfg.Version != version || len(cfg.Remotes) != 1 || cfg.Remotes[0].URL != "https://spdown.com/api/mcp" || cfg.Remotes[0].Type != "streamable-http" {
		t.Fatal("check server.json")
	}
	spec, err := os.ReadFile("openapi.json")
	if err != nil || !json.Valid(spec) {
		t.Fatal("check openapi.json")
	}
}
